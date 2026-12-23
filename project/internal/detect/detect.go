package detect

import (
	"context"
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"lookout/internal/capture"
	"lookout/internal/errs"
)

type Box struct{ X, Y, W, H float64 }

func (b Box) Center() (float64, float64) { return b.X + b.W/2, b.Y + b.H/2 }

func IoU(a, b Box) float64 {
	iw := min(a.X+a.W, b.X+b.W) - max(a.X, b.X)
	ih := min(a.Y+a.H, b.Y+b.H) - max(a.Y, b.Y)
	if iw <= 0 || ih <= 0 {
		return 0
	}
	inter := iw * ih
	return inter / (a.W*a.H + b.W*b.H - inter)
}

type Keypoint struct{ X, Y, V float64 }

type Detection struct {
	Class  string
	Conf   float64
	Box    Box
	Points []Keypoint
}

type Detector interface {
	Detect(ctx context.Context, frame capture.Frame) ([]Detection, error)
	Close() error
}

type Filter struct {
	Classes   map[string]bool
	Conf, NMS float64
}

func NewFilter(classes []string, conf, nms float64) (Filter, error) {
	f := Filter{Conf: conf, NMS: nms}
	for _, c := range classes {
		if c = strings.TrimSpace(c); c == "" {
			continue
		}
		if !isCOCO(c) {
			return f, fmt.Errorf("невідомий клас %q, допустимі: %s: %w", c, strings.Join(COCO[:], ","), errs.ErrInvalidConfig)
		}
		if f.Classes == nil {
			f.Classes = map[string]bool{}
		}
		f.Classes[c] = true
	}
	return f, nil
}

func (f Filter) Apply(in []Detection) []Detection {
	out := make([]Detection, 0, len(in))
	for _, d := range in {
		if len(f.Classes) > 0 && !f.Classes[d.Class] {
			continue
		}
		if d.Conf < f.Conf {
			continue
		}
		out = append(out, d)
	}
	return out
}

type BaseDetector struct {
	Filter Filter
	closed atomic.Bool
}

func (b *BaseDetector) Detect(ctx context.Context, f capture.Frame) ([]Detection, error) {
	return nil, nil
}

func (b *BaseDetector) Close() error { b.closed.Store(true); return nil }

func (b *BaseDetector) Closed() bool { return b.closed.Load() }

type MockDetector struct {
	BaseDetector
	Fn      func(capture.Frame) []Detection
	PanicOn map[int64]bool
	ErrOn   map[int64]bool
	Delay   func(seq int64) time.Duration

	MissProb, LowConfProb, Jitter float64
	Seed                          int64
}

func (m *MockDetector) Detect(ctx context.Context, f capture.Frame) ([]Detection, error) {
	if m.Delay != nil {
		select {
		case <-time.After(m.Delay(f.Seq)):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if m.PanicOn[f.Seq] {
		panic(fmt.Sprintf("MockDetector: навмисна паніка на кадрі %d", f.Seq))
	}
	if m.ErrOn[f.Seq] {
		return nil, fmt.Errorf("MockDetector: навмисна помилка на кадрі %d", f.Seq)
	}
	var dets []Detection
	if m.Fn != nil {
		dets = m.Fn(f)
	} else {
		rng := rand.New(rand.NewSource(m.Seed + f.Seq))
		for _, t := range f.Truth {
			if rng.Float64() < m.MissProb {
				continue
			}
			c := 0.9
			if rng.Float64() < m.LowConfProb {
				c = 0.3
			}
			j := func() float64 { return (rng.Float64()*2 - 1) * m.Jitter }
			dets = append(dets, Detection{Class: t.Class, Conf: c, Box: Box{t.X + j(), t.Y + j(), t.W, t.H}, Points: keypoints(t.Points)})
		}
	}
	return m.Filter.Apply(dets), nil
}

func keypoints(p [][3]float64) []Keypoint {
	if len(p) == 0 {
		return nil
	}
	out := make([]Keypoint, len(p))
	for i, k := range p {
		out[i] = Keypoint{X: k[0], Y: k[1], V: k[2]}
	}
	return out
}

func (m *MockDetector) Close() error { return m.BaseDetector.Close() }

func sortByConf(d []Detection) {
	sort.Slice(d, func(i, j int) bool { return d[i].Conf > d[j].Conf })
}
