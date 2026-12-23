package capture

import (
	"context"
	"fmt"
	"image"
	"strings"
	"sync/atomic"
	"time"

	"lookout/internal/errs"
)

type Object struct {
	Class      string
	X, Y, W, H float64
	Points     [][3]float64
}

type Frame struct {
	Seq      int64
	SourceID string
	Time     time.Time
	Img      image.Image
	Width    int
	Height   int
	Truth    []Object
}

type Source interface {
	Next(ctx context.Context) (Frame, error)
	ID() string
	Close() error
}

var realOpener func(spec, id string) (Source, error)

func Open(spec, id string) (Source, error) {
	spec = strings.TrimSpace(spec)
	switch {
	case spec == "":
		return nil, fmt.Errorf("порожня специфікація джерела: %w", errs.ErrInvalidConfig)
	case spec == "synthetic" || strings.HasPrefix(spec, "synthetic:"):
		return NewSynthetic(id, strings.TrimPrefix(strings.TrimPrefix(spec, "synthetic"), ":"))
	}
	if realOpener == nil {
		return nil, fmt.Errorf("джерело %q потребує збірки з тегом gocv (go build -tags gocv): %w", spec, errs.ErrInvalidConfig)
	}
	return realOpener(spec, id)
}

type DropQueue struct {
	ch      chan Frame
	dropped atomic.Int64
}

func NewDropQueue(capacity int) *DropQueue {
	if capacity < 1 {
		panic("capture.NewDropQueue: місткість має бути ≥ 1 (порушення інваріанта, REQ-CAP-03)")
	}
	return &DropQueue{ch: make(chan Frame, capacity)}
}

func (q *DropQueue) Push(f Frame) (dropped []Frame) {
	for {
		select {
		case q.ch <- f:
			return dropped
		default:
		}
		select {
		case old := <-q.ch:
			q.dropped.Add(1)
			dropped = append(dropped, old)
		default:
		}
	}
}

func (q *DropQueue) Out() <-chan Frame { return q.ch }

func (q *DropQueue) Close() { close(q.ch) }

func (q *DropQueue) Dropped() int64 { return q.dropped.Load() }
