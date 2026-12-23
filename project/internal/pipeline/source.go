package pipeline

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime/debug"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"lookout/internal/analytics"
	"lookout/internal/behavior"
	"lookout/internal/capture"
	"lookout/internal/detect"
	"lookout/internal/errs"
	"lookout/internal/store"
	"lookout/internal/track"
)

type Stats struct {
	SourceID        string                `json:"source_id"`
	Spec            string                `json:"spec"`
	Status          string                `json:"status"`
	Error           string                `json:"error,omitempty"`
	CaptureFPS      float64               `json:"capture_fps"`
	DetectFPS       float64               `json:"detect_fps"`
	LatencyAvgMs    float64               `json:"latency_avg_ms"`
	LatencyP50Ms    float64               `json:"latency_p50_ms"`
	LatencyP95Ms    float64               `json:"latency_p95_ms"`
	ActiveTracks    int                   `json:"active_tracks"`
	DroppedFrames   int64                 `json:"dropped_frames"`
	PanicsRecovered int64                 `json:"panics_recovered"`
	Frames          int64                 `json:"frames"`
	Detected        int64                 `json:"detected"`
	Events          int64                 `json:"events"`
	Width           int                   `json:"width"`
	Height          int                   `json:"height"`
	Lines           []analytics.LineCount `json:"lines"`
	Zones           []behavior.Occupancy  `json:"zones"`
}

type panicError struct {
	val   any
	Stack []byte
}

func (p *panicError) Error() string {
	return fmt.Sprintf("паніка в детекторі: %v", p.val)
}

func safeDetect(ctx context.Context, d detect.Detector, f capture.Frame) (dets []detect.Detection, err error) {
	defer func() {
		if r := recover(); r != nil {
			dets = nil
			err = &errs.DetectError{Seq: f.Seq, SourceID: f.SourceID, Err: &panicError{val: r, Stack: debug.Stack()}}
		}
	}()
	dets, err = d.Detect(ctx, f)
	if err != nil {
		var de *errs.DetectError
		if !errors.As(err, &de) {
			err = &errs.DetectError{Seq: f.Seq, SourceID: f.SourceID, Err: err}
		}
	}
	return dets, err
}

type msg struct {
	seq  int64
	skip bool
	res  result
}

type result struct {
	frame capture.Frame
	dets  []detect.Detection
}

type trackedFrame struct {
	frame  capture.Frame
	dets   []detect.Detection
	tracks []track.Track
	over   map[int64]behavior.Overlay
}

type Source struct {
	id, spec string
	m        *Manager
	src      capture.Source
	queue    *capture.DropQueue
	eng      *analytics.Engine
	heat     *analytics.Heatmap
	latest   *Latest
	snaps    *snapshotter
	beh      *behavior.Engine
	lat      *store.Ring[time.Duration]

	cancel   context.CancelFunc
	wg       sync.WaitGroup
	finished chan struct{}

	smu    sync.Mutex
	status string
	errMsg string

	captured, detected, panics, events atomic.Int64
	active                             atomic.Int64
	width, height                      atomic.Int64
	capFPS, detFPS                     atomic.Uint64

	pmu        sync.Mutex
	panicTimes []time.Time
}

func (s *Source) ID() string { return s.id }

func (s *Source) Spec() string { return s.spec }

func (s *Source) Latest() *Latest { return s.latest }

func (s *Source) Heatmap() *analytics.Heatmap { return s.heat }

func (s *Source) setStatus(st, e string) {
	s.smu.Lock()
	defer s.smu.Unlock()
	if s.status == "error" {
		return
	}
	s.status, s.errMsg = st, e
}

func (s *Source) Stats() Stats {
	s.smu.Lock()
	st, em := s.status, s.errMsg
	s.smu.Unlock()
	var sum, p50, p95 float64
	lats := s.lat.Snapshot()
	if n := len(lats); n > 0 {
		ms := make([]float64, n)
		for i, d := range lats {
			ms[i] = float64(d) / float64(time.Millisecond)
			sum += ms[i]
		}
		sort.Float64s(ms)
		p50 = ms[min(n-1, int(math.Ceil(0.5*float64(n)))-1)]
		p95 = ms[min(n-1, int(math.Ceil(0.95*float64(n)))-1)]
		sum /= float64(n)
	}
	lines := s.eng.Counts()
	if lines == nil {
		lines = []analytics.LineCount{}
	}
	zones := []behavior.Occupancy{}
	if s.beh != nil {
		zones = s.beh.Occupancy()
	}
	return Stats{SourceID: s.id, Spec: s.spec, Status: st, Error: em,
		CaptureFPS: math.Float64frombits(s.capFPS.Load()), DetectFPS: math.Float64frombits(s.detFPS.Load()),
		LatencyAvgMs: sum, LatencyP50Ms: p50, LatencyP95Ms: p95, ActiveTracks: int(s.active.Load()),
		DroppedFrames: s.queue.Dropped(), PanicsRecovered: s.panics.Load(), Frames: s.captured.Load(), Detected: s.detected.Load(),
		Events: s.events.Load(), Width: int(s.width.Load()), Height: int(s.height.Load()), Lines: lines, Zones: zones}
}

func (s *Source) Stop() {
	s.cancel()
	s.wg.Wait()
}

func (s *Source) fail(err error) {
	s.setStatus("error", err.Error())
	s.cancel()
}

func (s *Source) notePanic() bool {
	s.pmu.Lock()
	defer s.pmu.Unlock()
	now := time.Now()
	s.panicTimes = append(s.panicTimes, now)
	keep := s.panicTimes[:0]
	for _, t := range s.panicTimes {
		if now.Sub(t) < time.Minute {
			keep = append(keep, t)
		}
	}
	s.panicTimes = keep
	return len(keep) > 5
}

func (s *Source) go_(f func()) {
	s.wg.Add(1)
	go func() { defer s.wg.Done(); f() }()
}

func (m *Manager) newDetectors() ([]detect.Detector, error) {
	cfg := m.cfg
	dets := make([]detect.Detector, 0, cfg.Workers)
	for i := 0; i < cfg.Workers; i++ {
		d, err := cfg.NewDetector()
		if err != nil {
			for _, o := range dets {
				o.Close()
			}
			return nil, fmt.Errorf("детектор: %w", err)
		}
		dets = append(dets, d)
	}
	return dets, nil
}

func (m *Manager) startSource(id, spec string, src capture.Source, dets []detect.Detector) *Source {
	cfg := m.cfg
	ctx, cancel := context.WithCancel(m.ctx)
	heat := analytics.NewHeatmap(cfg.HeatmapN)
	s := &Source{id: id, spec: spec, m: m, src: src, queue: capture.NewDropQueue(cfg.QueueSize),
		eng: analytics.NewEngine(cfg.Rules, cfg.Hysteresis, heat), heat: heat, latest: newLatest(), snaps: newSnapshotter(cfg.SnapshotDir, cfg.SnapshotEvery),
		lat: store.NewRing[time.Duration](1024), cancel: cancel, finished: make(chan struct{}), status: "running"}

	if !cfg.NoBehavior {
		s.beh = behavior.NewEngine(behavior.Config{SpeedLimit: cfg.SpeedLimit})
	}

	results := make(chan msg, cfg.Workers*2+4)
	ordered := make(chan result, 8)
	tracked := make(chan trackedFrame, 8)
	render := make(chan trackedFrame, 1)

	s.go_(func() { s.captureLoop(ctx, results) })

	var workers sync.WaitGroup
	for _, d := range dets {
		workers.Add(1)
		s.go_(func() { defer workers.Done(); s.worker(ctx, d, results) })
	}
	s.go_(func() { workers.Wait(); close(results) })

	s.go_(func() { s.reorderLoop(results, ordered) })

	s.go_(func() {
		defer close(tracked)
		tr := cfg.NewTracker()
		for r := range ordered {
			s.detected.Add(1)
			tracked <- trackedFrame{frame: r.frame, dets: r.dets, tracks: tr.Update(r.dets, r.frame.Time)}
		}
	})

	s.go_(func() {
		defer close(render)
		defer close(s.finished)
		for tf := range tracked {
			s.analyze(&tf)
			select {
			case render <- tf:
			default:
			}
		}
		s.setStatus("ended", "")
	})

	s.go_(func() {
		for tf := range render {
			if s.latest.viewers.Load() > 0 {
				if b := renderJPEG(tf, cfg.Rules.Get(), cfg.Privacy); b != nil {
					s.latest.Set(b)
				}
			}
		}
	})

	s.go_(func() {
		tk := time.NewTicker(time.Second)
		defer tk.Stop()
		var pc, pd int64
		last := time.Now()
		for {
			select {
			case now := <-tk.C:
				dt := now.Sub(last).Seconds()
				last = now
				c, d := s.captured.Load(), s.detected.Load()
				s.capFPS.Store(math.Float64bits(float64(c-pc) / dt))
				s.detFPS.Store(math.Float64bits(float64(d-pd) / dt))
				pc, pd = c, d
			case <-s.finished:
				return
			case <-ctx.Done():
				return
			}
		}
	})
	return s
}

func (s *Source) captureLoop(ctx context.Context, results chan<- msg) {
	defer s.queue.Close()
	defer s.src.Close()
	var seq int64
	fails := 0
	for {
		f, err := s.src.Next(ctx)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, errs.ErrSourceClosed) {
				return
			}

			if fails++; fails >= 10 {
				s.fail(fmt.Errorf("джерело недоступне після %d спроб: %w", fails, err))
				return
			}
			s.m.cfg.Log.Warn("збій джерела, повтор", "source", s.id, "err", err, "attempt", fails)
			t := time.NewTimer(min(time.Second<<(fails-1), 30*time.Second))
			select {
			case <-t.C:
			case <-ctx.Done():
				t.Stop()
				return
			}
			continue
		}
		fails = 0
		f.Seq, f.SourceID = seq, s.id
		seq++
		s.captured.Add(1)
		s.width.Store(int64(f.Width))
		s.height.Store(int64(f.Height))
		for _, d := range s.queue.Push(f) {
			results <- msg{seq: d.Seq, skip: true}
		}
	}
}

func (s *Source) worker(ctx context.Context, det detect.Detector, results chan<- msg) {
	cfg := s.m.cfg
	defer func() { det.Close() }()
	for f := range s.queue.Out() {
		if ctx.Err() != nil {
			results <- msg{seq: f.Seq, skip: true}
			continue
		}
		dets, err := safeDetect(ctx, det, f)
		var pe *panicError
		switch {
		case errors.As(err, &pe):
			s.panics.Add(1)
			cfg.Log.Error("паніка в детекторі перехоплена", "source", s.id, "seq", f.Seq, "panic", pe.val, "stack", string(pe.Stack))
			if s.notePanic() {
				s.fail(fmt.Errorf("забагато паник детектора (>5 за хвилину): %w", err))
			}

			det.Close()
			nd, derr := cfg.NewDetector()
			if derr != nil {
				s.fail(fmt.Errorf("не вдалося перезапустити детектор: %w", derr))
				nd = &detect.BaseDetector{}
			}
			det = nd
		case err != nil && ctx.Err() == nil:
			cfg.Log.Warn("помилка детекції", "source", s.id, "seq", f.Seq, "err", err)
		}
		results <- msg{seq: f.Seq, res: result{frame: f, dets: dets}}
	}
}

func (s *Source) reorderLoop(results <-chan msg, ordered chan<- result) {
	defer close(ordered)
	ro := NewReorder[result](s.m.cfg.ReorderTimeout)
	tk := time.NewTicker(max(s.m.cfg.ReorderTimeout/4, 5*time.Millisecond))
	defer tk.Stop()
	emit := func(rs []result) {
		for _, r := range rs {
			ordered <- r
		}
	}
	for {
		select {
		case m, ok := <-results:
			if !ok {
				emit(ro.Flush())
				return
			}
			emit(ro.Add(m.seq, m.res, m.skip, time.Now()))
		case now := <-tk.C:
			emit(ro.Expire(now))
		}
	}
}

func (s *Source) analyze(tf *trackedFrame) {
	f := tf.frame
	fi := analytics.FrameInfo{SourceID: s.id, Seq: f.Seq, Time: f.Time, Width: f.Width, Height: f.Height}
	evs := s.eng.Process(fi, tf.tracks)
	if s.beh != nil {
		var more []analytics.Event
		more, tf.over = s.beh.Process(fi, tf.tracks, s.m.cfg.Rules.Get().Zones)
		evs = append(evs, more...)
	}
	n := 0
	for _, t := range tf.tracks {
		if t.State == track.Confirmed {
			n++
		}
	}
	s.active.Store(int64(n))
	var jpeg []byte
	for _, e := range evs {
		s.events.Add(1)
		if s.snaps.wants(e) {
			if jpeg == nil {
				jpeg = renderJPEG(*tf, s.m.cfg.Rules.Get(), s.m.cfg.Privacy)
			}
			path, err := s.snaps.save(e, jpeg)
			if err != nil {
				s.m.cfg.Log.Warn("знімок події не збережено", "id", e.ID, "err", err)
			}
			e.SnapshotPath = path
		}
		s.m.send(s.m.events, e)
	}
	s.lat.Push(time.Since(f.Time))
}
