package server

import (
	"context"
	"sync"

	"lookout/internal/analytics"
	"lookout/internal/store"
)

type Hub struct {
	ring *store.Ring[analytics.Event]
	mu   sync.Mutex
	subs map[chan analytics.Event]struct{}
}

func NewHub(n int) *Hub {
	return &Hub{ring: store.NewRing[analytics.Event](n), subs: map[chan analytics.Event]struct{}{}}
}

func (h *Hub) Write(_ context.Context, e analytics.Event) error {
	h.ring.Push(e)
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- e:
		default:
		}
	}
	return nil
}

func (h *Hub) Close() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		close(ch)
		delete(h.subs, ch)
	}
	return nil
}

func (h *Hub) Subscribe() (<-chan analytics.Event, func()) {
	ch := make(chan analytics.Event, 64)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		if _, ok := h.subs[ch]; ok {
			delete(h.subs, ch)
			close(ch)
		}
		h.mu.Unlock()
	}
}

func (h *Hub) Since(last int64) []analytics.Event {
	var out []analytics.Event
	for _, e := range h.ring.Snapshot() {
		if e.ID > last {
			out = append(out, e)
		}
	}
	return out
}
