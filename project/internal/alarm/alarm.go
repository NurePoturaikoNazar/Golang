package alarm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"lookout/internal/analytics"
	"lookout/internal/errs"
)

const (
	attempts   = 3
	queueSize  = 256
	closeGrace = 2 * time.Second
)

var known = []analytics.EventType{analytics.LineCross, analytics.ZoneEnter, analytics.ZoneExit, analytics.DwellExceeded}

func ParseTypes(names []string) ([]analytics.EventType, error) {
	out := []analytics.EventType{}
	for _, n := range names {
		t := analytics.EventType(n)
		if !slices.Contains(known, t) {
			return nil, fmt.Errorf("alarm-on: невідомий тип події %q, допустимі: %v: %w", n, known, errs.ErrInvalidConfig)
		}
		if !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out, nil
}

type Webhook struct {
	url     string
	types   []analytics.EventType
	client  *http.Client
	backoff time.Duration
	log     *slog.Logger

	in     chan analytics.Event
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
	failed atomic.Int64

	mu     sync.RWMutex
	closed bool
}

func NewWebhook(rawURL string, types []analytics.EventType, log *slog.Logger) (*Webhook, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("webhook: очікується адреса http:// або https://: %w", errs.ErrInvalidConfig)
	}
	if log == nil {
		log = slog.Default()
	}
	ctx, cancel := context.WithCancel(context.Background())
	w := &Webhook{url: rawURL, types: types, client: &http.Client{Timeout: 3 * time.Second}, backoff: 500 * time.Millisecond,
		log: log, in: make(chan analytics.Event, queueSize), ctx: ctx, cancel: cancel, done: make(chan struct{})}
	go w.loop()
	return w, nil
}

func (w *Webhook) Write(_ context.Context, e analytics.Event) error {
	if !slices.Contains(w.types, e.Type) {
		return nil
	}
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.closed {
		return errors.New("webhook: закрито")
	}
	select {
	case w.in <- e:
		return nil
	default:
		return errors.New("webhook: черга переповнена, сповіщення втрачено")
	}
}

func (w *Webhook) WriteErrors() int64 { return w.failed.Load() }

func (w *Webhook) Close() error {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return nil
	}
	w.closed = true
	close(w.in)
	w.mu.Unlock()
	t := time.NewTimer(closeGrace)
	defer t.Stop()
	select {
	case <-w.done:
	case <-t.C:
	}
	w.cancel()
	<-w.done
	return nil
}

func (w *Webhook) loop() {
	defer close(w.done)
	for e := range w.in {
		if w.ctx.Err() != nil {
			w.failed.Add(1)
			continue
		}
		if err := w.deliver(e); err != nil {
			w.failed.Add(1)
			w.log.Error("webhook: сповіщення не доставлено", "id", e.ID, "type", e.Type, "err", err)
		}
	}
}

func (w *Webhook) deliver(e analytics.Event) error {
	body, err := json.Marshal(e)
	if err != nil {
		return err
	}
	for i := range attempts {
		if i > 0 {
			t := time.NewTimer(w.backoff * time.Duration(i))
			select {
			case <-t.C:
			case <-w.ctx.Done():
				t.Stop()
				return w.ctx.Err()
			}
		}
		var retry bool
		if retry, err = w.post(body); err == nil || !retry {
			return err
		}
	}
	return err
}

func (w *Webhook) post(body []byte) (retry bool, err error) {
	req, err := http.NewRequestWithContext(w.ctx, http.MethodPost, w.url, bytes.NewReader(body))
	if err != nil {
		return false, errors.New("некоректний запит")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := w.client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return true, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode < 300 {
		return false, nil
	}
	retry = resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusRequestTimeout
	return retry, fmt.Errorf("відповідь %s", strings.TrimSpace(resp.Status))
}
