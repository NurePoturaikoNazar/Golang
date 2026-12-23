package pipeline

import (
	"bytes"
	"context"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
	"time"

	"lookout/internal/analytics"
	"lookout/internal/store"
)

func TestSnapshotRateLimit(t *testing.T) {
	s := newSnapshotter(t.TempDir(), 5*time.Second)
	base := time.Unix(1000, 0)
	for i, c := range []struct {
		track int64
		at    time.Duration
		typ   analytics.EventType
		want  bool
	}{
		{1, 0, analytics.ZoneEnter, true},
		{1, 3 * time.Second, analytics.ZoneEnter, false},
		{1, 3 * time.Second, analytics.DwellExceeded, true},
		{2, 3 * time.Second, analytics.LineCross, true},
		{1, 5 * time.Second, analytics.ZoneEnter, true},
		{3, 5 * time.Second, analytics.ZoneExit, false},
	} {
		e := analytics.Event{ID: int64(i + 1), TrackID: c.track, Type: c.typ, Time: base.Add(c.at)}
		got := s.wants(e)
		if got != c.want {
			t.Fatalf("крок %d: %v", i, got)
		}
		if got {
			if _, err := s.save(e, []byte("x")); err != nil {
				t.Fatal(err)
			}
		}
	}
	if newSnapshotter("", time.Second).wants(analytics.Event{Type: analytics.ZoneEnter}) {
		t.Fatal("без папки знімки мають бути вимкнені")
	}
}

func TestSnapshotsSavedForEvents(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "snapshots")
	mem := newMem()
	m := mgr(t, func(c *Config) { c.QueueSize, c.SnapshotDir = 1000, dir }, mem)
	s, err := m.Add("a", "synthetic:fps=0,frames=300")
	if err != nil {
		t.Fatal(err)
	}
	waitEnded(t, s)
	m.Close()
	n := 0
	mem.Query(context.Background(), store.Filter{}, func(e analytics.Event) error {
		if e.SnapshotPath == "" {
			return nil
		}
		n++
		b, err := os.ReadFile(e.SnapshotPath)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := jpeg.Decode(bytes.NewReader(b)); err != nil {
			t.Fatal(err)
		}
		return nil
	})
	if n == 0 {
		t.Fatal("жодного знімка")
	}
}
