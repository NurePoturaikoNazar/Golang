package pipeline

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"lookout/internal/analytics"
	"lookout/internal/capture"
	"lookout/internal/detect"
	"lookout/internal/errs"
	"lookout/internal/store"
	"lookout/internal/track"
)

const MaxSources = 4

var ErrNotFound = errors.New("джерело не знайдено")

type Config struct {
	Workers        int
	QueueSize      int
	NewDetector    func() (detect.Detector, error)
	NewTracker     func() track.Tracker
	Rules          *analytics.RuleSet
	Sinks          []store.EventSink
	Hysteresis     float64
	HeatmapN       int
	ReorderTimeout time.Duration
	EventTimeout   time.Duration
	OpenSource     func(spec, id string) (capture.Source, error)
	Log            *slog.Logger
}

func (c *Config) defaults() error {
	if c.Workers < 1 {
		c.Workers = max(1, runtime.NumCPU()/2)
	}
	if c.QueueSize < 1 {
		c.QueueSize = 2
	}
	if c.ReorderTimeout <= 0 {
		c.ReorderTimeout = 200 * time.Millisecond
	}
	if c.EventTimeout <= 0 {
		c.EventTimeout = 2 * time.Second
	}
	if c.Hysteresis <= 0 {
		c.Hysteresis = 3
	}
	if c.Log == nil {
		c.Log = slog.Default()
	}
	if c.OpenSource == nil {
		c.OpenSource = capture.Open
	}
	if c.Rules == nil {
		c.Rules = analytics.NewRuleSet(nil)
	}
	if c.NewDetector == nil || c.NewTracker == nil {
		return fmt.Errorf("pipeline: потрібні NewDetector і NewTracker: %w", errs.ErrInvalidConfig)
	}
	return nil
}

type Manager struct {
	cfg Config
	ctx context.Context

	mu    sync.Mutex
	srcs  map[string]*Source
	nextN int

	events    chan analytics.Event
	sinkCh    []chan analytics.Event
	fanWG     sync.WaitGroup
	lost      atomic.Int64
	sinkErr   atomic.Int64
	closeErrs []error
	closeOnce sync.Once
}

func NewManager(ctx context.Context, cfg Config) (*Manager, error) {
	if err := cfg.defaults(); err != nil {
		return nil, err
	}
	m := &Manager{cfg: cfg, ctx: ctx, srcs: map[string]*Source{}, events: make(chan analytics.Event, 256)}
	var mu sync.Mutex
	for _, sk := range cfg.Sinks {
		ch := make(chan analytics.Event, 256)
		m.sinkCh = append(m.sinkCh, ch)
		m.fanWG.Add(1)
		go func(sk store.EventSink) {
			defer m.fanWG.Done()
			for e := range ch {
				wctx, cancel := context.WithTimeout(context.Background(), cfg.EventTimeout)
				if err := sk.Write(wctx, e); err != nil {
					m.sinkErr.Add(1)
					cfg.Log.Warn("sink: помилка запису", "err", err)
				}
				cancel()
			}
			if err := sk.Close(); err != nil {
				mu.Lock()
				m.closeErrs = append(m.closeErrs, err)
				mu.Unlock()
			}
		}(sk)
	}
	m.fanWG.Add(1)
	go func() {
		defer m.fanWG.Done()
		for e := range m.events {
			for _, ch := range m.sinkCh {
				m.send(ch, e)
			}
		}
		for _, ch := range m.sinkCh {
			close(ch)
		}
	}()
	return m, nil
}

func (m *Manager) send(ch chan<- analytics.Event, e analytics.Event) {
	select {
	case ch <- e:
		return
	default:
	}
	t := time.NewTimer(m.cfg.EventTimeout)
	defer t.Stop()
	select {
	case ch <- e:
	case <-t.C:
		m.lost.Add(1)
		m.cfg.Log.Error("подію втрачено: приймач не встигає", "id", e.ID, "type", e.Type)
	}
}

func (m *Manager) Rules() *analytics.RuleSet { return m.cfg.Rules }

func (m *Manager) Add(id, spec string) (*Source, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ctx.Err() != nil {
		return nil, m.ctx.Err()
	}
	if len(m.srcs) >= MaxSources {
		return nil, fmt.Errorf("не більше %d джерел: %w", MaxSources, errs.ErrInvalidConfig)
	}
	if id == "" {
		for {
			m.nextN++
			if id = fmt.Sprintf("src-%d", m.nextN); m.srcs[id] == nil {
				break
			}
		}
	} else if m.srcs[id] != nil {
		return nil, fmt.Errorf("джерело %q вже існує: %w", id, errs.ErrInvalidConfig)
	}
	src, err := m.cfg.OpenSource(spec, id)
	if err != nil {
		return nil, fmt.Errorf("джерело %q: %w", spec, err)
	}
	s, err := m.startSource(id, spec, src)
	if err != nil {
		src.Close()
		return nil, err
	}
	m.srcs[id] = s
	return s, nil
}

func (m *Manager) Get(id string) (*Source, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := m.srcs[id]; s != nil {
		return s, nil
	}
	return nil, fmt.Errorf("%q: %w", id, ErrNotFound)
}

func (m *Manager) Remove(id string) error {
	m.mu.Lock()
	s := m.srcs[id]
	delete(m.srcs, id)
	m.mu.Unlock()
	if s == nil {
		return fmt.Errorf("%q: %w", id, ErrNotFound)
	}
	s.Stop()
	return nil
}

func (m *Manager) Sources() []*Source {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*Source, 0, len(m.srcs))
	for _, s := range m.srcs {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].id < out[j].id })
	return out
}

type Overview struct {
	Total      Stats   `json:"total"`
	Sources    []Stats `json:"sources"`
	LostEvents int64   `json:"lost_events"`
	SinkErrors int64   `json:"sink_errors"`
	Goroutines int     `json:"goroutines"`
}

func (m *Manager) Stats() Overview {
	o := Overview{Sources: []Stats{}, LostEvents: m.lost.Load(), SinkErrors: m.sinkErr.Load(), Goroutines: runtime.NumGoroutine()}
	o.Total = Stats{SourceID: "total", Status: "running", Lines: []analytics.LineCount{}}
	for _, s := range m.Sources() {
		st := s.Stats()
		o.Sources = append(o.Sources, st)
		o.Total.CaptureFPS += st.CaptureFPS
		o.Total.DetectFPS += st.DetectFPS
		o.Total.ActiveTracks += st.ActiveTracks
		o.Total.DroppedFrames += st.DroppedFrames
		o.Total.PanicsRecovered += st.PanicsRecovered
		o.Total.Frames += st.Frames
		o.Total.Events += st.Events
		o.Total.LatencyAvgMs = max(o.Total.LatencyAvgMs, st.LatencyAvgMs)
		o.Total.LatencyP50Ms = max(o.Total.LatencyP50Ms, st.LatencyP50Ms)
		o.Total.LatencyP95Ms = max(o.Total.LatencyP95Ms, st.LatencyP95Ms)
		o.Total.Lines = append(o.Total.Lines, st.Lines...)
	}
	return o
}

func (m *Manager) Close() error {
	m.closeOnce.Do(func() {
		for _, s := range m.Sources() {
			s.Stop()
		}
		m.mu.Lock()
		m.srcs = map[string]*Source{}
		m.mu.Unlock()
		close(m.events)
		m.fanWG.Wait()
	})
	return errors.Join(m.closeErrs...)
}
