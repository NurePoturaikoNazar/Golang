package pipeline

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math/rand"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"lookout/internal/analytics"
	"lookout/internal/capture"
	"lookout/internal/detect"
	"lookout/internal/errs"
	"lookout/internal/store"
	"lookout/internal/track"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

type countingDet struct {
	detect.MockDetector
	closes *atomic.Int64
}

func (c *countingDet) Close() error { c.closes.Add(1); return c.MockDetector.Close() }

type countingSink struct {
	store.MemorySink
	closed atomic.Bool
}

func (c *countingSink) Close() error { c.closed.Store(true); return nil }

func newMem() *countingSink { return &countingSink{MemorySink: *store.NewMemorySink(1000)} }

func mgr(t *testing.T, mut func(*Config), sinks ...store.EventSink) *Manager {
	cfg := Config{Workers: 2, QueueSize: 256, Sinks: sinks, Log: quiet,
		NewDetector: func() (detect.Detector, error) { return &detect.MockDetector{}, nil },
		NewTracker:  func() track.Tracker { return track.MustNewTracker(track.DefaultConfig()) },
		Rules:       analytics.NewRuleSet(&analytics.Rules{Lines: []analytics.Line{{ID: "mid", A: analytics.Point{320, 0}, B: analytics.Point{320, 480}}}})}
	if mut != nil {
		mut(&cfg)
	}
	m, err := NewManager(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func waitEnded(t *testing.T, s *Source) {
	select {
	case <-s.finished:
	case <-time.After(20 * time.Second):
		t.Fatal("джерело не завершилось")
	}
}

func TestOrderWithRandomDelays(t *testing.T) {
	var mu sync.Mutex
	var seen []int64
	rng := rand.New(rand.NewSource(1))
	delays := map[int64]time.Duration{}
	for i := int64(0); i < 60; i++ {
		delays[i] = time.Duration(rng.Intn(15)) * time.Millisecond
	}
	m := mgr(t, func(c *Config) {
		c.Workers = 4
		c.NewDetector = func() (detect.Detector, error) {
			return &detect.MockDetector{Delay: func(s int64) time.Duration { return delays[s] },
				Fn: func(f capture.Frame) []detect.Detection {
					return []detect.Detection{{Class: "person", Conf: .9, Box: detect.Box{X: float64(f.Seq), W: 10, H: 10}}}
				}}, nil
		}
		c.NewTracker = func() track.Tracker { return recorder{&mu, &seen} }
	})
	s, err := m.Add("a", "synthetic:fps=0,frames=60")
	if err != nil {
		t.Fatal(err)
	}
	waitEnded(t, s)
	m.Close()
	if len(seen) != 60 {
		t.Fatalf("кадрів: %d", len(seen))
	}
	for i, v := range seen {
		if v != int64(i) {
			t.Fatalf("порушено порядок на позиції %d: %v", i, seen[:i+1])
		}
	}
}

type recorder struct {
	mu   *sync.Mutex
	seen *[]int64
}

func (r recorder) Update(d []detect.Detection, _ time.Time) []track.Track {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(d) > 0 {
		*r.seen = append(*r.seen, int64(d[0].Box.X))
	}
	return nil
}

func TestReorderGap(t *testing.T) {
	r := NewReorder[int](50 * time.Millisecond)
	now := time.Now()
	if got := r.Add(1, 11, false, now); len(got) != 0 {
		t.Fatal(got)
	}
	if got := r.Add(2, 12, false, now); len(got) != 0 {
		t.Fatal(got)
	}
	if got := r.Expire(now.Add(10 * time.Millisecond)); len(got) != 0 {
		t.Fatal("рано")
	}
	got := r.Expire(now.Add(60 * time.Millisecond))
	if len(got) != 2 || got[0] != 11 || got[1] != 12 || r.Missed != 1 {
		t.Fatalf("%v missed=%d", got, r.Missed)
	}
	if got := r.Add(0, 10, false, now); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestPanicRecovered(t *testing.T) {
	var closes atomic.Int64
	created := atomic.Int64{}
	m := mgr(t, func(c *Config) {
		c.NewDetector = func() (detect.Detector, error) {
			created.Add(1)
			return &countingDet{MockDetector: detect.MockDetector{PanicOn: map[int64]bool{10: true}}, closes: &closes}, nil
		}
	})
	s, _ := m.Add("a", "synthetic:fps=0,frames=40")
	waitEnded(t, s)
	st := s.Stats()
	m.Close()
	if st.PanicsRecovered != 1 || st.Status == "error" {
		t.Fatalf("%+v", st)
	}
	if st.Frames != 40 {
		t.Fatalf("кадрів %d", st.Frames)
	}
	if created.Load() != 3 {
		t.Fatalf("створено детекторів: %d", created.Load())
	}
	if closes.Load() != created.Load() {
		t.Fatalf("Close викликано %d із %d", closes.Load(), created.Load())
	}
}

func TestPanicLimit(t *testing.T) {
	pan := map[int64]bool{}
	for i := int64(0); i < 30; i++ {
		pan[i] = true
	}
	m := mgr(t, func(c *Config) {
		c.Workers = 1
		c.NewDetector = func() (detect.Detector, error) { return &detect.MockDetector{PanicOn: pan}, nil }
	})
	s, _ := m.Add("a", "synthetic:fps=0,frames=30")
	waitEnded(t, s)
	st := s.Stats()
	m.Close()
	if st.Status != "error" || st.PanicsRecovered < 6 {
		t.Fatalf("%+v", st)
	}
}

func TestSafeDetectError(t *testing.T) {
	d := &detect.MockDetector{ErrOn: map[int64]bool{1: true}}
	_, err := safeDetect(context.Background(), d, capture.Frame{Seq: 1, SourceID: "x"})
	var de *errs.DetectError
	if !errors.As(err, &de) || de.Seq != 1 || de.SourceID != "x" {
		t.Fatalf("%v", err)
	}
}

func TestDropOldestSlowConsumer(t *testing.T) {
	m := mgr(t, func(c *Config) {
		c.Workers, c.QueueSize = 1, 2
		c.NewDetector = func() (detect.Detector, error) {
			return &detect.MockDetector{Delay: func(int64) time.Duration { return 20 * time.Millisecond }}, nil
		}
	})
	s, _ := m.Add("a", "synthetic:fps=0,frames=100")
	waitEnded(t, s)
	st := s.Stats()
	m.Close()
	if st.DroppedFrames == 0 || st.Frames != 100 {
		t.Fatalf("%+v", st)
	}
}

func TestDropQueueKeepsNewest(t *testing.T) {
	q := capture.NewDropQueue(2)
	for i := int64(0); i < 5; i++ {
		q.Push(capture.Frame{Seq: i})
	}
	q.Close()
	var got []int64
	for f := range q.Out() {
		got = append(got, f.Seq)
	}
	if len(got) != 2 || got[0] != 3 || got[1] != 4 || q.Dropped() != 3 {
		t.Fatalf("%v dropped=%d", got, q.Dropped())
	}
}

func TestEndToEndEvents(t *testing.T) {
	mem := newMem()
	m := mgr(t, nil, mem)
	s, _ := m.Add("cam", "synthetic:fps=0,frames=150")
	waitEnded(t, s)
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	if !mem.closed.Load() {
		t.Fatal("sink не закрито")
	}
	var dirs = map[string]int{}
	mem.Query(context.Background(), store.Filter{Type: "line_cross"}, func(e analytics.Event) error { dirs[e.Direction]++; return nil })
	if dirs["in"] == 0 {
		t.Fatalf("очікувались перетини лінії: %v", dirs)
	}
	if st := s.Stats(); st.Events == 0 || len(st.Lines) == 0 {
		t.Fatalf("%+v", st)
	}
}

func TestNoGoroutineLeak(t *testing.T) {
	before := runtime.NumGoroutine()
	m := mgr(t, nil, newMem())
	s, _ := m.Add("a", "synthetic:fps=30")
	m.Add("b", "synthetic:fps=30")
	time.Sleep(150 * time.Millisecond)
	s.Latest().AddViewer()
	start := time.Now()
	if err := m.Remove("a"); err != nil {
		t.Fatal(err)
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("завершення зайняло %v", d)
	}
	for i := 0; i < 50 && runtime.NumGoroutine() > before; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if after := runtime.NumGoroutine(); after > before {
		buf := make([]byte, 1<<16)
		t.Fatalf("витік горутин: було %d, стало %d\n%s", before, after, buf[:runtime.Stack(buf, true)])
	}
}

func TestAddErrors(t *testing.T) {
	m := mgr(t, nil)
	defer m.Close()
	if _, err := m.Add("", "dragon://x"); !errors.Is(err, errs.ErrInvalidConfig) {
		t.Fatalf("невідоме джерело: %v", err)
	}
	if err := m.Remove("nope"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	for i := 0; i < MaxSources; i++ {
		if _, err := m.Add("", "synthetic:fps=1"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.Add("", "synthetic"); !errors.Is(err, errs.ErrInvalidConfig) {
		t.Fatalf("ліміт: %v", err)
	}
}

func TestLatestRendersWithViewer(t *testing.T) {
	m := mgr(t, nil)
	defer m.Close()
	s, _ := m.Add("a", "synthetic:fps=30")
	s.Latest().AddViewer()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	b, _, err := s.Latest().Wait(ctx, 0)
	if err != nil || len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		t.Fatalf("JPEG: %v %d", err, len(b))
	}
}

func slowOpen(started chan<- struct{}, release <-chan struct{}) func(string, string) (capture.Source, error) {
	return func(spec, id string) (capture.Source, error) {
		if id == "slow" {
			close(started)
			<-release
		}
		return capture.Open(spec, id)
	}
}

func TestSlowOpenDoesNotBlockStats(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	m := mgr(t, func(c *Config) { c.OpenSource = slowOpen(started, release) })
	defer m.Close()
	added := make(chan error, 1)
	go func() { _, err := m.Add("slow", "synthetic:fps=5"); added <- err }()
	<-started
	done := make(chan struct{})
	go func() { m.Stats(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Error("Stats чекає на відкриття джерела")
	}
	if !t.Failed() {
		if _, err := m.Add("slow", "synthetic"); !errors.Is(err, errs.ErrInvalidConfig) {
			t.Errorf("зарезервований id: %v", err)
		}
	}
	close(release)
	if err := <-added; err != nil {
		t.Fatal(err)
	}
	if _, err := m.Get("slow"); err != nil {
		t.Fatal(err)
	}
}

func TestCloseDuringOpen(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	m := mgr(t, func(c *Config) { c.OpenSource = slowOpen(started, release) })
	added := make(chan error, 1)
	go func() { _, err := m.Add("slow", "synthetic:fps=5"); added <- err }()
	<-started
	m.Close()
	close(release)
	if err := <-added; !errors.Is(err, errClosed) {
		t.Fatalf("очікувалась errClosed: %v", err)
	}
	if n := len(m.Sources()); n != 0 {
		t.Fatalf("джерел після Close: %d", n)
	}
}

type lossySink struct{ *countingSink }

func (lossySink) WriteErrors() int64 { return 7 }

func TestStatsIncludeSinkWriteErrors(t *testing.T) {
	m := mgr(t, nil, lossySink{newMem()})
	defer m.Close()
	if n := m.Stats().SinkErrors; n != 7 {
		t.Fatalf("sink_errors = %d", n)
	}
}
