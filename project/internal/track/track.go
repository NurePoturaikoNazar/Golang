package track

import (
	"fmt"
	"log/slog"
	"math"
	"time"

	"lookout/internal/detect"
	"lookout/internal/errs"
)

type State int

const (
	Tentative State = iota
	Confirmed
	Lost
	Removed
)

func (s State) String() string {
	return [...]string{"tentative", "confirmed", "lost", "removed"}[s]
}

type Track struct {
	ID              int64
	Class           string
	Box             detect.Box
	Conf            float64
	State           State
	Hits            int
	TimeSinceUpdate int
	Seen            time.Time
	Points          []detect.Keypoint
}

type Tracker interface {
	Update(dets []detect.Detection, ts time.Time) []Track
}

type Config struct {
	MaxAge       int
	MinHits      int
	IoUThreshold float64
	HighConf     float64
	LowConf      float64
}

func DefaultConfig() Config {
	return Config{MaxAge: 30, MinHits: 3, IoUThreshold: 0.3, HighConf: 0.5, LowConf: 0.1}
}

func (c Config) Validate() error {
	switch {
	case c.MaxAge < 0, c.MinHits < 1:
		return fmt.Errorf("max-age ≥ 0 і min-hits ≥ 1 (отримано %d, %d): %w", c.MaxAge, c.MinHits, errs.ErrInvalidConfig)
	case c.IoUThreshold < 0 || c.IoUThreshold > 1:
		return fmt.Errorf("iou-threshold поза [0,1]: %w", errs.ErrInvalidConfig)
	}
	return nil
}

type trk struct {
	id     int64
	class  string
	kf     *KalmanBox
	state  State
	hits   int
	streak int
	tsu    int
	conf   float64
	seen   time.Time
	points []detect.Keypoint
}

type SORT struct {
	cfg      Config
	tracks   []*trk
	nextID   int64
	rejected int
}

func NewSORT(cfg Config) (*SORT, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &SORT{cfg: cfg, nextID: 1}, nil
}

func MustNewTracker(cfg Config) Tracker {
	s, err := NewSORT(cfg)
	if err != nil {
		panic(fmt.Sprintf("track.MustNewTracker: %v", err))
	}
	return s
}

func (s *SORT) Rejected() int { return s.rejected }

func (s *SORT) valid(dets []detect.Detection) []detect.Detection {
	out := make([]detect.Detection, 0, len(dets))
	for _, d := range dets {
		b := d.Box
		bad := false
		for _, v := range [...]float64{b.X, b.Y, b.W, b.H, d.Conf} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				bad = true
			}
		}
		if bad || b.W <= 0 || b.H <= 0 {
			s.rejected++
			slog.Debug("трекер: детекцію відкинуто", "box", b)
			continue
		}
		out = append(out, d)
	}
	return out
}

func (s *SORT) predict() {
	for _, t := range s.tracks {
		t.kf.Predict()
		if t.tsu > 0 {
			t.streak = 0
		}
		t.tsu++
	}
}

func (s *SORT) match(tidx []int, dets []detect.Detection, thr float64) (pairs [][2]int, unT, unD []int) {
	if len(tidx) == 0 || len(dets) == 0 {
		unT = append(unT, tidx...)
		for j := range dets {
			unD = append(unD, j)
		}
		return
	}
	iou := make([][]float64, len(tidx))
	cost := make([][]float64, len(tidx))
	for i, ti := range tidx {
		iou[i], cost[i] = make([]float64, len(dets)), make([]float64, len(dets))
		for j, d := range dets {
			if s.tracks[ti].class == d.Class {
				iou[i][j] = detect.IoU(s.tracks[ti].kf.Box(), d.Box)
			}
			cost[i][j] = 1 - iou[i][j]
		}
	}
	usedD := make([]bool, len(dets))
	for i, j := range Hungarian(cost) {
		if j >= 0 && iou[i][j] >= thr && iou[i][j] > 0 {
			pairs = append(pairs, [2]int{tidx[i], j})
			usedD[j] = true
		} else {
			unT = append(unT, tidx[i])
		}
	}
	for j := range dets {
		if !usedD[j] {
			unD = append(unD, j)
		}
	}
	return
}

func (s *SORT) apply(pairs [][2]int, dets []detect.Detection, ts time.Time) {
	for _, p := range pairs {
		t, d := s.tracks[p[0]], dets[p[1]]
		t.kf.Update(d.Box)
		t.tsu, t.conf, t.seen = 0, d.Conf, ts
		t.points = smoothPoints(t.points, d.Points)
		t.hits++
		t.streak++
		if t.state == Lost || (t.state == Tentative && t.streak >= s.cfg.MinHits) {
			t.state = Confirmed
		}
	}
}

func smoothPoints(old, cur []detect.Keypoint) []detect.Keypoint {
	if len(old) != len(cur) {
		return cur
	}
	out := make([]detect.Keypoint, len(cur))
	for i, c := range cur {
		o := old[i]
		if o.V > 0.3 && c.V > 0.3 {
			c.X, c.Y = 0.6*c.X+0.4*o.X, 0.6*c.Y+0.4*o.Y
		}
		out[i] = c
	}
	return out
}

func (s *SORT) miss(idx []int) {
	for _, i := range idx {
		t := s.tracks[i]
		switch {
		case t.state == Tentative, t.tsu > s.cfg.MaxAge:
			t.state = Removed
		case t.state == Confirmed:
			t.state = Lost
		}
	}
}

func (s *SORT) spawn(dets []detect.Detection, idx []int, ts time.Time) {
	for _, j := range idx {
		d := dets[j]
		t := &trk{id: s.nextID, class: d.Class, kf: NewKalmanBox(d.Box), hits: 1, streak: 1, conf: d.Conf, seen: ts, points: d.Points}
		s.nextID++
		if s.cfg.MinHits <= 1 {
			t.state = Confirmed
		}
		s.tracks = append(s.tracks, t)
	}
}

func (s *SORT) finish() []Track {
	live := s.tracks[:0]
	out := make([]Track, 0, len(s.tracks))
	for _, t := range s.tracks {
		if t.state == Removed {
			continue
		}
		live = append(live, t)
		if t.state == Confirmed || t.state == Lost {
			out = append(out, Track{ID: t.id, Class: t.class, Box: t.kf.Box(), Conf: t.conf, State: t.state,
				Hits: t.hits, TimeSinceUpdate: t.tsu, Seen: t.seen, Points: t.points})
		}
	}
	s.tracks = live
	return out
}

func (s *SORT) allIdx() []int {
	idx := make([]int, len(s.tracks))
	for i := range idx {
		idx[i] = i
	}
	return idx
}

func (s *SORT) Update(dets []detect.Detection, ts time.Time) []Track {
	dets = s.valid(dets)
	s.predict()
	pairs, unT, unD := s.match(s.allIdx(), dets, s.cfg.IoUThreshold)
	s.apply(pairs, dets, ts)
	s.miss(unT)
	s.spawn(dets, unD, ts)
	return s.finish()
}

type ByteTrack struct{ *SORT }

func NewByteTrack(cfg Config) (*ByteTrack, error) {
	s, err := NewSORT(cfg)
	if err != nil {
		return nil, err
	}
	return &ByteTrack{s}, nil
}

func (b *ByteTrack) Update(dets []detect.Detection, ts time.Time) []Track {
	dets = b.valid(dets)
	var high, low []detect.Detection
	for _, d := range dets {
		switch {
		case d.Conf >= b.cfg.HighConf:
			high = append(high, d)
		case d.Conf >= b.cfg.LowConf:
			low = append(low, d)
		}
	}
	b.predict()
	pairs, unT, unD := b.match(b.allIdx(), high, b.cfg.IoUThreshold)
	b.apply(pairs, high, ts)

	var again, dead []int
	for _, i := range unT {
		if b.tracks[i].state == Tentative {
			dead = append(dead, i)
		} else {
			again = append(again, i)
		}
	}
	pairs2, unT2, _ := b.match(again, low, b.cfg.IoUThreshold)
	b.apply(pairs2, low, ts)
	b.miss(append(dead, unT2...))
	b.spawn(high, unD, ts)
	return b.finish()
}
