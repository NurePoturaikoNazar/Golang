package analytics

import (
	"bytes"
	"encoding/json"
	"errors"
	"image/png"
	"strings"
	"testing"
	"time"

	"lookout/internal/detect"
	"lookout/internal/errs"
	"lookout/internal/track"
)

var base = time.Unix(1000, 0)

func tr(id int64, cx, cy float64) track.Track {
	return track.Track{ID: id, Class: "person", Conf: .9, State: track.Confirmed, Box: detect.Box{X: cx - 5, Y: cy - 5, W: 10, H: 10}}
}

func engine(r *Rules) *Engine { return NewEngine(NewRuleSet(r), 3, NewHeatmap(16)) }

var vline = Line{ID: "gate", A: Point{100, 0}, B: Point{100, 200}}

func TestLineCrossDirectionsAndHysteresis(t *testing.T) {
	e := engine(&Rules{Lines: []Line{vline}})
	fi := FrameInfo{SourceID: "s", Width: 640, Height: 480}
	var evs []Event
	for i, x := range []float64{80, 90, 110, 120} {
		fi.Seq, fi.Time = int64(i), base.Add(time.Duration(i)*time.Second)
		evs = append(evs, e.Process(fi, []track.Track{tr(1, x, 100)})...)
	}
	if len(evs) != 1 || evs[0].Direction != "in" || evs[0].Type != LineCross {
		t.Fatalf("очікувалась 1 подія in: %+v", evs)
	}
	evs = nil
	for i, x := range []float64{110, 90} {
		fi.Time = base.Add(time.Duration(10+i) * time.Second)
		evs = append(evs, e.Process(fi, []track.Track{tr(1, x, 100)})...)
	}
	if len(evs) != 1 || evs[0].Direction != "out" {
		t.Fatalf("очікувалась подія out: %+v", evs)
	}
	if c := e.Counts(); len(c) != 1 || c[0].In != 1 || c[0].Out != 1 {
		t.Fatalf("лічильники: %+v", c)
	}

	e2 := engine(&Rules{Lines: []Line{vline}})
	n := 0
	for i := 0; i < 100; i++ {
		x := 98.0 + float64(i%2)*4
		n += len(e2.Process(fi, []track.Track{tr(1, x, 100)}))
	}
	if n != 0 {
		t.Fatalf("тремтіння породило %d подій", n)
	}
}

func TestLineCrossOutsideSegmentIgnored(t *testing.T) {
	e := engine(&Rules{Lines: []Line{vline}})
	fi := FrameInfo{SourceID: "s"}
	e.Process(fi, []track.Track{tr(1, 80, 400)})
	if evs := e.Process(fi, []track.Track{tr(1, 120, 400)}); len(evs) != 0 {
		t.Fatalf("перетин продовження лінії: %+v", evs)
	}
}

var square = Zone{ID: "z", Polygon: []Point{{0, 0}, {100, 0}, {100, 100}, {0, 100}}, DwellSeconds: 30}

func TestZoneEnterDwellExit(t *testing.T) {
	e := engine(&Rules{Zones: []Zone{square}})
	step := func(sec int, cx float64) []Event {
		return e.Process(FrameInfo{SourceID: "s", Time: base.Add(time.Duration(sec) * time.Second)}, []track.Track{tr(1, cx, 50)})
	}
	if evs := step(0, 200); len(evs) != 0 {
		t.Fatal(evs)
	}
	if evs := step(1, 50); len(evs) != 1 || evs[0].Type != ZoneEnter {
		t.Fatalf("enter: %+v", evs)
	}
	if evs := step(20, 50); len(evs) != 0 {
		t.Fatalf("рано: %+v", evs)
	}
	if evs := step(31, 50); len(evs) != 1 || evs[0].Type != DwellExceeded {
		t.Fatalf("dwell: %+v", evs)
	}
	if evs := step(60, 50); len(evs) != 0 {
		t.Fatalf("dwell має бути одноразовим: %+v", evs)
	}
	if evs := step(61, 200); len(evs) != 1 || evs[0].Type != ZoneExit {
		t.Fatalf("exit: %+v", evs)
	}

	step(62, 50)
	evs := e.Process(FrameInfo{SourceID: "s", Time: base.Add(63 * time.Second)}, nil)
	if len(evs) != 1 || evs[0].Type != ZoneExit || evs[0].Class != "person" {
		t.Fatalf("exit при зникненні: %+v", evs)
	}
}

func TestPolygonFivePlusVertices(t *testing.T) {
	star := []Point{{50, 0}, {100, 40}, {80, 100}, {20, 100}, {0, 40}}
	if !pointInPolygon(Point{50, 50}, star) || pointInPolygon(Point{5, 5}, star) {
		t.Fatal("ray casting")
	}
}

func TestParseRulesInvalid(t *testing.T) {
	cases := map[string]string{
		"lines[0].id":       `{"lines":[{"id":"","a":[0,0],"b":[1,1]}]}`,
		"lines[0]":          `{"lines":[{"id":"a","a":[1,1],"b":[1,1]}]}`,
		"zones[0].polygon":  `{"zones":[{"id":"z","polygon":[[0,0],[1,1]]}]}`,
		"самоперетинається": `{"zones":[{"id":"z","polygon":[[0,0],[10,10],[10,0],[0,10]]}]}`,
		"unknown field":     `{"lines":[],"oops":1}`,
		"дублюється":        `{"lines":[{"id":"a","a":[0,0],"b":[1,1]},{"id":"a","a":[0,0],"b":[2,2]}]}`,
	}
	for want, js := range cases {
		_, err := ParseRules([]byte(js))
		if !errors.Is(err, errs.ErrInvalidRule) || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", want, err)
		}
	}
	if _, err := ParseRules([]byte(`{"lines":[{"id":"a","a":[0,0],"b":[1,1]}],"zones":[{"id":"z","polygon":[[0,0],[10,0],[10,10]]}]}`)); err != nil {
		t.Fatal(err)
	}
}

func FuzzParseRules(f *testing.F) {
	f.Add([]byte(`{"lines":[{"id":"a","a":[0,0],"b":[1,1]}]}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		if _, err := ParseRules(b); err != nil && !errors.Is(err, errs.ErrInvalidRule) {
			t.Fatalf("неочікувана помилка: %v", err)
		}
	})
}

func TestEventJSON(t *testing.T) {
	b, _ := json.Marshal(Event{Type: ZoneEnter, SourceID: "s", TrackID: 2, FrameSeq: 3})
	for _, k := range []string{`"source_id"`, `"track_id"`, `"frame_seq"`, `"snapshot_path"`, `"zone_enter"`} {
		if !bytes.Contains(b, []byte(k)) {
			t.Errorf("немає %s у %s", k, b)
		}
	}
}

func TestHeatmap(t *testing.T) {
	h := NewHeatmap(4)
	h.Add(10, 10, 100, 100, 0)
	h.Add(10, 10, 100, 100, 0.5)
	if v := h.Snapshot()[0][0]; v < 0.49 || v > 0.51 {
		t.Fatalf("час у клітинці: %v", v)
	}
	var buf bytes.Buffer
	if err := h.WritePNG(&buf, 4); err != nil {
		t.Fatal(err)
	}
	if _, err := png.Decode(&buf); err != nil {
		t.Fatal(err)
	}
}

func TestRuleSetHotSwap(t *testing.T) {
	rs := NewRuleSet(nil)
	if rs.Get() == nil {
		t.Fatal("Get не має повертати nil")
	}
	rs.Set(&Rules{Lines: []Line{vline}})
	if len(rs.Get().Lines) != 1 {
		t.Fatal("Set")
	}
}

func TestHeatmapCountsEveryTrack(t *testing.T) {
	h := NewHeatmap(4)
	e := NewEngine(NewRuleSet(nil), 3, h)
	fi := FrameInfo{SourceID: "s", Width: 400, Height: 400}
	for i := 0; i < 3; i++ {
		fi.Time = base.Add(time.Duration(i) * 500 * time.Millisecond)
		e.Process(fi, []track.Track{tr(1, 50, 50), tr(2, 150, 150), tr(3, 350, 350)})
	}
	g := h.Snapshot()
	for _, c := range []int{0, 1, 3} {
		if v := g[c][c]; v < 0.99 || v > 1.01 {
			t.Fatalf("клітинка %d: %v с замість 1", c, v)
		}
	}
}
