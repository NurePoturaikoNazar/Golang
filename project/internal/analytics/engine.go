package analytics

import (
	"math"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"lookout/internal/track"
)

type EventType string

const (
	LineCross     EventType = "line_cross"
	ZoneEnter     EventType = "zone_enter"
	ZoneExit      EventType = "zone_exit"
	DwellExceeded EventType = "dwell_exceeded"
	HandRaised    EventType = "hand_raised"
	SOS           EventType = "sos"
	HandAtFace    EventType = "hand_at_face"
	Fall          EventType = "fall"
	SpeedExceeded EventType = "speed_exceeded"
	ZoneCrowded   EventType = "zone_crowded"
)

var EventTypes = []EventType{LineCross, ZoneEnter, ZoneExit, DwellExceeded, HandRaised, SOS, HandAtFace, Fall, SpeedExceeded, ZoneCrowded}

type Event struct {
	ID           int64     `json:"id"`
	Type         EventType `json:"type"`
	Time         time.Time `json:"time"`
	SourceID     string    `json:"source_id"`
	TrackID      int64     `json:"track_id"`
	Class        string    `json:"class"`
	RuleID       string    `json:"rule_id,omitempty"`
	Direction    string    `json:"direction,omitempty"`
	FrameSeq     int64     `json:"frame_seq"`
	Confidence   float64   `json:"confidence"`
	SnapshotPath string    `json:"snapshot_path"`
}

var nextEventID atomic.Int64

func init() { nextEventID.Store(time.Now().UnixMicro()) }

type FrameInfo struct {
	SourceID      string
	Seq           int64
	Time          time.Time
	Width, Height int
}

type LineCount struct {
	LineID string `json:"line_id"`
	Class  string `json:"class"`
	In     int    `json:"in"`
	Out    int    `json:"out"`
}

type stKey struct {
	rule  string
	track int64
}

type lineSt struct{ side int }

type zoneSt struct {
	inside  bool
	since   time.Time
	dwelled bool
	class   string
	conf    float64
}

type Engine struct {
	rules *RuleSet
	hyst  float64
	heat  *Heatmap
	last  time.Time

	lines map[stKey]*lineSt
	zones map[stKey]*zoneSt

	mu     sync.Mutex
	counts map[[2]string]*LineCount
}

func NewEngine(rules *RuleSet, hyst float64, heat *Heatmap) *Engine {
	return &Engine{rules: rules, hyst: hyst, heat: heat,
		lines: map[stKey]*lineSt{}, zones: map[stKey]*zoneSt{}, counts: map[[2]string]*LineCount{}}
}

func NewEvent(t EventType, fi FrameInfo, tr track.Track, rule, dir string) Event {
	return Event{ID: nextEventID.Add(1), Type: t, Time: fi.Time, SourceID: fi.SourceID, TrackID: tr.ID,
		Class: tr.Class, RuleID: rule, Direction: dir, FrameSeq: fi.Seq, Confidence: tr.Conf}
}

func (e *Engine) frameGap(ts time.Time) float64 {
	dt := 0.0
	if !e.last.IsZero() {
		dt = min(max(ts.Sub(e.last).Seconds(), 0), 1)
	}
	if ts.After(e.last) {
		e.last = ts
	}
	return dt
}

func (e *Engine) Process(fi FrameInfo, tracks []track.Track) []Event {
	rules := e.rules.Get()
	dt := e.frameGap(fi.Time)
	var evs []Event
	present := make(map[int64]bool, len(tracks))
	for _, tr := range tracks {
		present[tr.ID] = true
		if tr.State != track.Confirmed || tr.TimeSinceUpdate > 0 {
			continue
		}
		cx, cy := tr.Box.Center()
		pt := Point{cx, cy}
		e.heat.Add(cx, cy, fi.Width, fi.Height, dt)
		for _, l := range rules.Lines {
			evs = append(evs, e.line(fi, tr, l, pt)...)
		}
		for _, z := range rules.Zones {
			evs = append(evs, e.zone(fi, tr, z, pt)...)
		}
	}
	evs = append(evs, e.cleanup(fi, rules, present)...)
	return evs
}

func (e *Engine) line(fi FrameInfo, tr track.Track, l Line, p Point) []Event {
	k := stKey{l.ID, tr.ID}
	st := e.lines[k]
	if st == nil {
		st = &lineSt{}
		e.lines[k] = st
	}
	length := math.Hypot(l.B[0]-l.A[0], l.B[1]-l.A[1])
	d := cross(l.A, l.B, p) / length
	if math.Abs(d) <= e.hyst {
		return nil
	}
	side := sgn(d)
	prev := st.side
	st.side = side
	if prev == 0 || prev == side {
		return nil
	}

	t := ((p[0]-l.A[0])*(l.B[0]-l.A[0]) + (p[1]-l.A[1])*(l.B[1]-l.A[1])) / (length * length)
	if t < 0 || t > 1 {
		return nil
	}

	dir := "out"
	if side < 0 {
		dir = "in"
	}
	e.mu.Lock()
	c := e.counts[[2]string{l.ID, tr.Class}]
	if c == nil {
		c = &LineCount{LineID: l.ID, Class: tr.Class}
		e.counts[[2]string{l.ID, tr.Class}] = c
	}
	if dir == "in" {
		c.In++
	} else {
		c.Out++
	}
	e.mu.Unlock()
	return []Event{NewEvent(LineCross, fi, tr, l.ID, dir)}
}

func (e *Engine) zone(fi FrameInfo, tr track.Track, z Zone, p Point) []Event {
	k := stKey{z.ID, tr.ID}
	st := e.zones[k]
	if st == nil {
		st = &zoneSt{}
		e.zones[k] = st
	}
	st.class, st.conf = tr.Class, tr.Conf
	in := z.Contains(p)
	var evs []Event
	switch {
	case in && !st.inside:
		st.inside, st.since, st.dwelled = true, fi.Time, false
		evs = append(evs, NewEvent(ZoneEnter, fi, tr, z.ID, ""))
	case !in && st.inside:
		st.inside = false
		evs = append(evs, NewEvent(ZoneExit, fi, tr, z.ID, ""))
	}

	if st.inside && z.DwellSeconds > 0 && !st.dwelled && fi.Time.Sub(st.since).Seconds() >= z.DwellSeconds {
		st.dwelled = true
		evs = append(evs, NewEvent(DwellExceeded, fi, tr, z.ID, ""))
	}
	return evs
}

func (e *Engine) cleanup(fi FrameInfo, rules *Rules, present map[int64]bool) []Event {
	live := map[string]bool{}
	for _, l := range rules.Lines {
		live[l.ID] = true
	}
	for _, z := range rules.Zones {
		live[z.ID] = true
	}
	var evs []Event
	for k := range e.lines {
		if !present[k.track] || !live[k.rule] {
			delete(e.lines, k)
		}
	}
	for k, st := range e.zones {
		if present[k.track] && live[k.rule] {
			continue
		}
		if st.inside && live[k.rule] {
			evs = append(evs, NewEvent(ZoneExit, fi, track.Track{ID: k.track, Class: st.class, Conf: st.conf}, k.rule, ""))
		}
		delete(e.zones, k)
	}
	return evs
}

func (e *Engine) Counts() []LineCount {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]LineCount, 0, len(e.counts))
	for _, c := range e.counts {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].LineID+out[i].Class < out[j].LineID+out[j].Class
	})
	return out
}
