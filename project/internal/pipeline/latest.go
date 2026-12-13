package pipeline

import (
	"context"
	"sync"
	"sync/atomic"
)

type Latest struct {
	mu      sync.Mutex
	jpeg    []byte
	seq     int64
	wake    chan struct{}
	viewers atomic.Int32
}

func newLatest() *Latest { return &Latest{wake: make(chan struct{})} }

func (l *Latest) Set(b []byte) {
	l.mu.Lock()
	l.jpeg = b
	l.seq++
	close(l.wake)
	l.wake = make(chan struct{})
	l.mu.Unlock()
}

func (l *Latest) Wait(ctx context.Context, after int64) ([]byte, int64, error) {
	for {
		l.mu.Lock()
		if l.seq > after {
			b, s := l.jpeg, l.seq
			l.mu.Unlock()
			return b, s, nil
		}
		w := l.wake
		l.mu.Unlock()
		select {
		case <-w:
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		}
	}
}

func (l *Latest) AddViewer()    { l.viewers.Add(1) }
func (l *Latest) RemoveViewer() { l.viewers.Add(-1) }

func (l *Latest) ViewersForTest() int32 { return l.viewers.Load() }
