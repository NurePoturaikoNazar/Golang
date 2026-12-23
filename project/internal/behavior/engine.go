package behavior

import (
	"math"
	"sync"
	"time"

	"lookout/internal/analytics"
	"lookout/internal/track"
)

const (
	trailLength  = 3 * time.Second
	speedWindow  = 700 * time.Millisecond
	minSpeedSpan = 150 * time.Millisecond
	gapPending   = 700 * time.Millisecond
	gapFired     = 2 * time.Second
	crowdHold    = time.Second
	presence     = 500 * time.Millisecond
)

type Config struct {
	SpeedLimit float64
}

type Overlay struct {
	Trail []analytics.Point
	Speed float64
	Label string
}

type Occupancy struct {
	ZoneID string `json:"zone_id"`
	People int    `json:"people"`
	Max    int    `json:"max,omitempty"`
}

type latch struct {
	since, last time.Time
	fired       bool
}

func (l *latch) step(on bool, now time.Time, need time.Duration) bool {
	if !on {
		gap := gapPending
		if l.fired {
			gap = gapFired
		}
		if now.Sub(l.last) > gap {
			*l = latch{}
		}
		return false
	}
	if l.since.IsZero() {
		l.since = now
	}
	l.last = now
	if l.fired || now.Sub(l.since) < need {
		return false
	}
	l.fired = true
	return true
}

type sample struct {
	at time.Time
	p  analytics.Point
}

type latchKey struct {
	track int64
	typ   analytics.EventType
}

type Engine struct {
	rules   []Rule
	latches map[latchKey]*latch
	trails  map[int64][]sample
	crowds  map[string]*latch

	mu  sync.Mutex
	occ []Occupancy
}

func NewEngine(cfg Config) *Engine {
	rules := []Rule{
		newFall(),
		sos{base{analytics.SOS, "SOS", time.Second}},
		handRaised{base{analytics.HandRaised, "HAND UP", time.Second}},
		handAtFace{base{analytics.HandAtFace, "HAND AT FACE", 3 * time.Second}},
	}
	if cfg.SpeedLimit > 0 {
		rules = append(rules, speeding{base{analytics.SpeedExceeded, "FAST", 300 * time.Millisecond}, cfg.SpeedLimit})
	}
	return &Engine{rules: rules, latches: map[latchKey]*latch{}, trails: map[int64][]sample{},
		crowds: map[string]*latch{}, occ: []Occupancy{}}
}

func (e *Engine) Process(fi analytics.FrameInfo, tracks []track.Track, zones []analytics.Zone) ([]analytics.Event, map[int64]Overlay) {
	var evs []analytics.Event
	over := make(map[int64]Overlay, len(tracks))
	present := make(map[int64]bool, len(tracks))
	visible := make(map[int64]bool, len(tracks))
	for _, t := range tracks {
		visible[t.ID] = t.State == track.Confirmed && t.TimeSinceUpdate == 0
	}
	for _, t := range tracks {
		present[t.ID] = true
		if visible[t.ID] {
			x, y := t.Box.Center()
			e.trails[t.ID] = append(e.trails[t.ID], sample{fi.Time, analytics.Point{x, y}})
			s := Subject{Track: t, Pose: Pose(t.Points), Speed: speed(e.trails[t.ID]), Visible: visible}
			for _, r := range e.rules {
				if e.latch(t.ID, r.Type()).step(r.Active(fi.Time, s), fi.Time, r.Hold()) {
					evs = append(evs, analytics.NewEvent(r.Type(), fi, t, "", ""))
				}
			}
		}
		over[t.ID] = e.overlay(t.ID, fi.Time)
	}
	e.forget(present)
	return append(evs, e.crowd(fi, tracks, zones)...), over
}

func (e *Engine) latch(id int64, typ analytics.EventType) *latch {
	k := latchKey{id, typ}
	l := e.latches[k]
	if l == nil {
		l = &latch{}
		e.latches[k] = l
	}
	return l
}

func (e *Engine) overlay(id int64, now time.Time) Overlay {
	tr := e.trails[id]
	for len(tr) > 0 && now.Sub(tr[0].at) > trailLength {
		tr = tr[1:]
	}
	e.trails[id] = tr
	o := Overlay{Speed: speed(tr), Trail: make([]analytics.Point, len(tr))}
	for i, s := range tr {
		o.Trail[i] = s.p
	}
	for _, r := range e.rules {
		if l := e.latches[latchKey{id, r.Type()}]; l != nil && l.fired && now.Sub(l.last) <= gapPending {
			o.Label = r.Label()
			break
		}
	}
	return o
}

func (e *Engine) forget(present map[int64]bool) {
	for k := range e.latches {
		if !present[k.track] {
			delete(e.latches, k)
		}
	}
	for id := range e.trails {
		if !present[id] {
			delete(e.trails, id)
			for _, r := range e.rules {
				r.Forget(id)
			}
		}
	}
}

func (e *Engine) crowd(fi analytics.FrameInfo, tracks []track.Track, zones []analytics.Zone) []analytics.Event {
	var evs []analytics.Event
	occ := make([]Occupancy, 0, len(zones))
	live := make(map[string]bool, len(zones))
	for _, z := range zones {
		live[z.ID] = true
		o := Occupancy{ZoneID: z.ID, Max: z.MaxPeople}
		for _, t := range tracks {
			x, y := t.Box.Center()
			if t.Class == "person" && fi.Time.Sub(t.Seen) <= presence && z.Contains(analytics.Point{x, y}) {
				o.People++
			}
		}
		occ = append(occ, o)
		if e.crowds[z.ID] == nil {
			e.crowds[z.ID] = &latch{}
		}
		if e.crowds[z.ID].step(z.MaxPeople > 0 && o.People > z.MaxPeople, fi.Time, crowdHold) {
			evs = append(evs, analytics.NewEvent(analytics.ZoneCrowded, fi, track.Track{Class: "person"}, z.ID, ""))
		}
	}
	for id := range e.crowds {
		if !live[id] {
			delete(e.crowds, id)
		}
	}
	e.mu.Lock()
	e.occ = occ
	e.mu.Unlock()
	return evs
}

func (e *Engine) Occupancy() []Occupancy {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.occ
}

func speed(tr []sample) float64 {
	if len(tr) < 2 {
		return 0
	}
	last := tr[len(tr)-1]
	first := tr[len(tr)-2]
	for i := len(tr) - 2; i >= 0 && last.at.Sub(tr[i].at) <= speedWindow; i-- {
		first = tr[i]
	}
	dt := last.at.Sub(first.at)
	if dt < minSpeedSpan {
		return 0
	}
	return math.Hypot(last.p[0]-first.p[0], last.p[1]-first.p[1]) / dt.Seconds()
}
