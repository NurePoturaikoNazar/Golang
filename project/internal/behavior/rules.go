package behavior

import (
	"math"
	"time"

	"lookout/internal/analytics"
	"lookout/internal/track"
)

type Subject struct {
	track.Track
	Pose    Pose
	Speed   float64
	Visible map[int64]bool
}

type Rule interface {
	Type() analytics.EventType
	Label() string
	Hold() time.Duration
	Active(now time.Time, s Subject) bool
	Forget(trackID int64)
}

type base struct {
	typ   analytics.EventType
	label string
	hold  time.Duration
}

func (b base) Type() analytics.EventType { return b.typ }

func (b base) Label() string { return b.label }

func (b base) Hold() time.Duration { return b.hold }

func (base) Active(time.Time, Subject) bool { return false }

func (base) Forget(int64) {}

type handRaised struct{ base }

func (handRaised) Active(_ time.Time, s Subject) bool { return s.Pose.handsUp() == 1 }

type sos struct{ base }

func (sos) Active(_ time.Time, s Subject) bool { return s.Pose.handsUp() == 2 }

type handAtFace struct{ base }

func (handAtFace) Active(_ time.Time, s Subject) bool {
	return s.Pose.atFace(leftWrist) || s.Pose.atFace(rightWrist)
}

type speeding struct {
	base
	limit float64
}

func (r speeding) Active(_ time.Time, s Subject) bool { return s.Speed > r.limit }

const (
	fallWindow    = 1500 * time.Millisecond
	handoffWindow = 3 * time.Second
)

type stood struct {
	at     time.Time
	x, y   float64
	height float64
}

type fall struct {
	base
	up   map[int64]stood
	down map[int64]bool
}

func newFall() *fall {
	return &fall{base: base{analytics.Fall, "FALL", 2 * time.Second}, up: map[int64]stood{}, down: map[int64]bool{}}
}

func (f *fall) Active(now time.Time, s Subject) bool {
	if s.Class != "person" {
		return false
	}
	for id, u := range f.up {
		if now.Sub(u.at) > handoffWindow {
			delete(f.up, id)
		}
	}
	x, y := s.Box.Center()
	switch postureOf(s.Pose, s.Box) {
	case upright:
		f.up[s.ID] = stood{now, x, y, s.Box.H}
		delete(f.down, s.ID)
	case lying:
		if !f.down[s.ID] && f.fell(now, s, x, y) {
			f.down[s.ID] = true
		}
	}
	return f.down[s.ID]
}

func (f *fall) fell(now time.Time, s Subject, x, y float64) bool {
	if u, ok := f.up[s.ID]; ok {
		return now.Sub(u.at) <= fallWindow
	}
	for other, u := range f.up {
		if !s.Visible[other] && math.Hypot(u.x-x, u.y-y) <= u.height {
			delete(f.up, other)
			return true
		}
	}
	return false
}

func (f *fall) Forget(id int64) { delete(f.down, id) }
