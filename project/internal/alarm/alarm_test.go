package alarm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"lookout/internal/analytics"
	"lookout/internal/detect"
	"lookout/internal/errs"
	"lookout/internal/pipeline"
	"lookout/internal/store"
	"lookout/internal/track"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func hook(t *testing.T, url string) *Webhook {
	t.Helper()
	w, err := NewWebhook(url, []analytics.EventType{analytics.ZoneEnter}, quiet)
	if err != nil {
		t.Fatal(err)
	}
	w.backoff = time.Millisecond
	return w
}

func TestParseTypes(t *testing.T) {
	got, err := ParseTypes([]string{"zone_enter", "zone_enter", "line_cross"})
	if err != nil || len(got) != 2 {
		t.Fatal(got, err)
	}
	if _, err := ParseTypes([]string{"smoking"}); !errors.Is(err, errs.ErrInvalidConfig) {
		t.Fatal(err)
	}
}

func TestBadURL(t *testing.T) {
	for _, u := range []string{"", "ftp://x", "http://", "example.com"} {
		if _, err := NewWebhook(u, nil, quiet); !errors.Is(err, errs.ErrInvalidConfig) {
			t.Fatalf("%q: %v", u, err)
		}
	}
}

func TestDeliversOnlyAlarmTypes(t *testing.T) {
	got := make(chan analytics.Event, 4)
	ts := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var e analytics.Event
		if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
			t.Error(err)
		}
		got <- e
	}))
	defer ts.Close()
	w := hook(t, ts.URL)
	w.Write(context.Background(), analytics.Event{ID: 1, Type: analytics.LineCross})
	w.Write(context.Background(), analytics.Event{ID: 2, Type: analytics.ZoneEnter})
	w.Close()
	if len(got) != 1 || (<-got).ID != 2 || w.WriteErrors() != 0 {
		t.Fatalf("доставлено %d, помилок %d", len(got), w.WriteErrors())
	}
	if err := w.Write(context.Background(), analytics.Event{Type: analytics.ZoneEnter}); err == nil {
		t.Fatal("запис після Close має повертати помилку")
	}
}

func TestRetries(t *testing.T) {
	for _, c := range []struct {
		status, failFirst, wantCalls int
		wantFailed                   int64
	}{{500, 2, 3, 0}, {500, 99, 3, 1}, {400, 99, 1, 1}} {
		var calls atomic.Int64
		ts := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
			if int(calls.Add(1)) <= c.failFirst {
				rw.WriteHeader(c.status)
			}
		}))
		w := hook(t, ts.URL)
		w.Write(context.Background(), analytics.Event{Type: analytics.ZoneEnter})
		w.Close()
		ts.Close()
		if int(calls.Load()) != c.wantCalls || w.WriteErrors() != c.wantFailed {
			t.Fatalf("%+v: викликів %d, помилок %d", c, calls.Load(), w.WriteErrors())
		}
	}
}

func TestLogHidesURL(t *testing.T) {
	ts := httptest.NewServer(nil)
	ts.Close()
	var buf strings.Builder
	w := hook(t, ts.URL+"/secret-token")
	w.log = slog.New(slog.NewTextHandler(&buf, nil))
	w.Write(context.Background(), analytics.Event{Type: analytics.ZoneEnter})
	w.Close()
	if !strings.Contains(buf.String(), "level=ERROR") || strings.Contains(buf.String(), "secret-token") {
		t.Fatal(buf.String())
	}
}

func TestPipelineSurvivesHangingWebhook(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	}))
	defer ts.Close()
	w := hook(t, ts.URL)
	w.types = analytics.EventTypes
	mem := store.NewMemorySink(1000)
	rules := analytics.NewRuleSet(&analytics.Rules{Lines: []analytics.Line{{ID: "mid", A: analytics.Point{320, 0}, B: analytics.Point{320, 480}}}})
	m, err := pipeline.NewManager(context.Background(), pipeline.Config{Workers: 2, Log: quiet, Rules: rules,
		QueueSize: 1000, Sinks: []store.EventSink{mem, w},
		NewDetector: func() (detect.Detector, error) { return &detect.MockDetector{}, nil },
		NewTracker:  func() track.Tracker { return track.MustNewTracker(track.DefaultConfig()) }})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Add("s", "synthetic:fps=0,frames=600"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for m.Stats().Sources[0].Status != "ended" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	st := m.Stats()
	if st.Sources[0].Status != "ended" || st.Total.Events == 0 || st.LostEvents != 0 {
		t.Fatalf("пайплайн зупинився: %+v", st)
	}
	start := time.Now()
	m.Close()
	if d := time.Since(start); d > 4*time.Second {
		t.Fatalf("Close тривав %v", d)
	}
	n := int64(0)
	mem.Query(context.Background(), store.Filter{}, func(analytics.Event) error { n++; return nil })
	if n != st.Total.Events || w.WriteErrors() == 0 {
		t.Fatalf("подій у пам'яті %d з %d, помилок webhook %d", n, st.Total.Events, w.WriteErrors())
	}
}
