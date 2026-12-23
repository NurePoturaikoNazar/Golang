package store

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"lookout/internal/analytics"
)

type EventSink interface {
	Write(ctx context.Context, e analytics.Event) error
	Close() error
}

type Filter struct {
	ID     int64
	Since  time.Time
	Class  string
	Type   string
	Source string
	Limit  int
}

func (f Filter) Match(e analytics.Event) bool {
	return (f.ID == 0 || f.ID == e.ID) &&
		(f.Since.IsZero() || !e.Time.Before(f.Since)) &&
		(f.Class == "" || strings.EqualFold(f.Class, e.Class)) &&
		(f.Type == "" || f.Type == string(e.Type)) &&
		(f.Source == "" || f.Source == e.SourceID)
}

type Queryer interface {
	Query(ctx context.Context, f Filter, fn func(analytics.Event) error) error
}

type MemorySink struct{ ring *Ring[analytics.Event] }

func NewMemorySink(n int) *MemorySink { return &MemorySink{ring: NewRing[analytics.Event](n)} }

func (m *MemorySink) Write(_ context.Context, e analytics.Event) error { m.ring.Push(e); return nil }

func (m *MemorySink) Close() error { return nil }

func (m *MemorySink) Query(ctx context.Context, f Filter, fn func(analytics.Event) error) error {
	var sel []analytics.Event
	for _, e := range m.ring.Snapshot() {
		if f.Match(e) {
			sel = append(sel, e)
		}
	}
	if f.Limit > 0 && len(sel) > f.Limit {
		sel = sel[len(sel)-f.Limit:]
	}
	for _, e := range sel {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := fn(e); err != nil {
			return err
		}
	}
	return nil
}

type LogSink struct{ Log *slog.Logger }

func (l LogSink) Write(_ context.Context, e analytics.Event) error {
	lg := l.Log
	if lg == nil {
		lg = slog.Default()
	}
	lg.Info("подія", "id", e.ID, "type", e.Type, "source", e.SourceID, "track", e.TrackID,
		"class", e.Class, "rule", e.RuleID, "dir", e.Direction)
	return nil
}

func (LogSink) Close() error { return nil }
