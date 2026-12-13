package pipeline

import "time"

type entry[T any] struct {
	v    T
	skip bool
	at   time.Time
}

type Reorder[T any] struct {
	next    int64
	buf     map[int64]entry[T]
	timeout time.Duration

	Missed int64
}

func NewReorder[T any](timeout time.Duration) *Reorder[T] {
	return &Reorder[T]{buf: map[int64]entry[T]{}, timeout: timeout}
}

func (r *Reorder[T]) Add(seq int64, v T, skip bool, now time.Time) []T {
	if seq < r.next {
		return nil
	}
	r.buf[seq] = entry[T]{v, skip, now}
	return r.drain()
}

func (r *Reorder[T]) drain() (out []T) {
	for {
		e, ok := r.buf[r.next]
		if !ok {
			return out
		}
		delete(r.buf, r.next)
		r.next++
		if !e.skip {
			out = append(out, e.v)
		}
	}
}

func (r *Reorder[T]) Expire(now time.Time) []T {
	if len(r.buf) == 0 {
		return nil
	}
	minSeq, minAt, first := int64(0), time.Time{}, true
	for s, e := range r.buf {
		if first || s < minSeq {
			minSeq, first = s, false
		}
		if minAt.IsZero() || e.at.Before(minAt) {
			minAt = e.at
		}
	}
	if now.Sub(minAt) < r.timeout {
		return nil
	}
	r.Missed += minSeq - r.next
	r.next = minSeq
	return r.drain()
}

func (r *Reorder[T]) Flush() (out []T) {
	for len(r.buf) > 0 {
		minSeq, first := int64(0), true
		for s := range r.buf {
			if first || s < minSeq {
				minSeq, first = s, false
			}
		}
		r.Missed += minSeq - r.next
		r.next = minSeq
		out = append(out, r.drain()...)
	}
	return out
}
