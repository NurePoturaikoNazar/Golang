package behavior

import (
	"context"
	"math"
	"testing"
	"time"

	"lookout/internal/analytics"
	"lookout/internal/capture"
	"lookout/internal/detect"
	"lookout/internal/track"
)

var t0 = time.Unix(1_700_000_000, 0)

func person(id int64, pts Pose, b detect.Box) track.Track {
	return track.Track{ID: id, Class: "person", State: track.Confirmed, Box: b, Points: pts}
}

func body(angle float64) Pose {
	p := make(Pose, 17)
	set := func(i int, x, y float64) {
		s, c := math.Sincos(angle)
		p[i] = detect.Keypoint{X: 300 + x*c + y*s, Y: 400 - (y*c - x*s), V: 0.9}
	}
	set(nose, 0, 180)
	set(leftShoulder, -24, 150)
	set(rightShoulder, 24, 150)
	set(leftWrist, -34, 92)
	set(rightWrist, 34, 92)
	set(leftHip, -15, 95)
	set(rightHip, 15, 95)
	return p
}

func with(p Pose, i int, x, y float64) Pose {
	q := append(Pose(nil), p...)
	q[i] = detect.Keypoint{X: 300 + x, Y: 400 - y, V: 0.9}
	return q
}

type player struct {
	e   *Engine
	now time.Time
	seq int64
	got map[analytics.EventType]int
}

func newPlayer(cfg Config) *player {
	return &player{e: NewEngine(cfg), now: t0, got: map[analytics.EventType]int{}}
}

func (p *player) play(d time.Duration, zones []analytics.Zone, tracks ...track.Track) {
	for end := p.now.Add(d); p.now.Before(end); p.now = p.now.Add(100 * time.Millisecond) {
		p.seq++
		for i := range tracks {
			tracks[i].Seen = p.now
		}
		evs, _ := p.e.Process(analytics.FrameInfo{SourceID: "s", Seq: p.seq, Time: p.now}, tracks, zones)
		for _, e := range evs {
			p.got[e.Type]++
		}
	}
}

func (p *player) want(t *testing.T, want map[analytics.EventType]int) {
	t.Helper()
	if len(p.got) != len(want) {
		t.Fatalf("події %v, очікувалось %v", p.got, want)
	}
	for k, n := range want {
		if p.got[k] != n {
			t.Fatalf("події %v, очікувалось %v", p.got, want)
		}
	}
}

var box = detect.Box{X: 260, Y: 200, W: 80, H: 200}

func TestGestures(t *testing.T) {
	stand := body(0)
	one := with(stand, rightWrist, 36, 220)
	both := with(one, leftWrist, -36, 220)
	face := with(stand, leftWrist, 11, 172)
	for name, c := range map[string]struct {
		pose Pose
		hold time.Duration
		want map[analytics.EventType]int
	}{
		"стоїть":              {stand, 5 * time.Second, nil},
		"одна рука":           {one, 5 * time.Second, map[analytics.EventType]int{analytics.HandRaised: 1}},
		"коротко":             {one, 500 * time.Millisecond, nil},
		"дві руки":            {both, 5 * time.Second, map[analytics.EventType]int{analytics.SOS: 1}},
		"рука біля обличчя":   {face, 5 * time.Second, map[analytics.EventType]int{analytics.HandAtFace: 1}},
		"торкнувся обличчя":   {face, 2 * time.Second, nil},
		"модель без точок":    {nil, 5 * time.Second, nil},
		"точки не розпізнано": {make(Pose, 17), 5 * time.Second, nil},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPlayer(Config{})
			p.play(time.Second, nil, person(1, stand, box))
			p.play(c.hold, nil, person(1, c.pose, box))
			p.play(time.Second, nil, person(1, stand, box))
			p.want(t, c.want)
		})
	}
}

func TestGestureSurvivesFlickerAndRearms(t *testing.T) {
	stand := body(0)
	up := with(stand, rightWrist, 36, 220)
	p := newPlayer(Config{})
	for range 5 {
		p.play(500*time.Millisecond, nil, person(1, up, box))
		p.play(300*time.Millisecond, nil, person(1, make(Pose, 17), box))
	}
	p.want(t, map[analytics.EventType]int{analytics.HandRaised: 1})
	p.play(3*time.Second, nil, person(1, stand, box))
	p.play(2*time.Second, nil, person(1, up, box))
	p.want(t, map[analytics.EventType]int{analytics.HandRaised: 2})
}

func TestFall(t *testing.T) {
	lyingBox := detect.Box{X: 260, Y: 330, W: 200, H: 80}
	standing, down := person(1, body(0), box), person(1, body(math.Pi/2), lyingBox)
	one := map[analytics.EventType]int{analytics.Fall: 1}

	t.Run("різке падіння", func(t *testing.T) {
		p := newPlayer(Config{})
		p.play(time.Second, nil, standing)
		p.play(6*time.Second, nil, down)
		p.want(t, one)
	})
	t.Run("одразу встав", func(t *testing.T) {
		p := newPlayer(Config{})
		p.play(time.Second, nil, standing)
		p.play(time.Second, nil, down)
		p.play(3*time.Second, nil, standing)
		p.want(t, nil)
	})
	t.Run("ліг повільно", func(t *testing.T) {
		p := newPlayer(Config{})
		p.play(time.Second, nil, standing)
		p.play(2*time.Second, nil, person(1, body(math.Pi/4), box))
		p.play(6*time.Second, nil, down)
		p.want(t, nil)
	})
	t.Run("лежав від початку", func(t *testing.T) {
		p := newPlayer(Config{})
		p.play(6*time.Second, nil, down)
		p.want(t, nil)
	})
	t.Run("новий ID під час падіння", func(t *testing.T) {
		p := newPlayer(Config{})
		p.play(time.Second, nil, standing)
		p.play(500*time.Millisecond, nil)
		p.play(4*time.Second, nil, person(2, body(math.Pi/2), lyingBox))
		p.want(t, one)
	})
	t.Run("поруч стоїть інша людина", func(t *testing.T) {
		p := newPlayer(Config{})
		p.play(time.Second, nil, standing)
		p.play(6*time.Second, nil, standing, person(2, body(math.Pi/2), lyingBox))
		p.want(t, nil)
	})
	t.Run("без точок тіла", func(t *testing.T) {
		p := newPlayer(Config{})
		p.play(time.Second, nil, person(1, nil, box))
		p.play(4*time.Second, nil, person(1, nil, lyingBox))
		p.want(t, one)
	})
}

func TestSpeed(t *testing.T) {
	for _, limit := range []float64{0, 100} {
		e := NewEngine(Config{SpeedLimit: limit})
		var over map[int64]Overlay
		n := 0
		for i := range 60 {
			var evs []analytics.Event
			tr := track.Track{ID: 1, Class: "car", State: track.Confirmed, Box: detect.Box{X: float64(i) * 6, Y: float64(i) * 8, W: 50, H: 30}}
			evs, over = e.Process(analytics.FrameInfo{Time: t0.Add(time.Duration(i) * 50 * time.Millisecond)}, []track.Track{tr}, nil)
			n += len(evs)
		}
		if s := over[1].Speed; math.Abs(s-200) > 10 {
			t.Fatalf("швидкість %v замість 200", s)
		}
		if limit == 0 && n != 0 || limit > 0 && n != 1 {
			t.Fatalf("ліміт %v: подій %d", limit, n)
		}
		if len(over[1].Trail) < 50 {
			t.Fatalf("слід: %d точок", len(over[1].Trail))
		}
	}
}

func TestCrowd(t *testing.T) {
	zones := []analytics.Zone{{ID: "z", MaxPeople: 1, Polygon: []analytics.Point{{0, 0}, {600, 0}, {600, 600}, {0, 600}}}}
	a, b := person(1, body(0), box), person(2, body(0), detect.Box{X: 100, Y: 200, W: 80, H: 200})
	car := b
	car.ID, car.Class = 3, "car"
	p := newPlayer(Config{})
	p.play(3*time.Second, zones, a, car)
	p.want(t, nil)
	p.play(3*time.Second, zones, a, b)
	p.want(t, map[analytics.EventType]int{analytics.ZoneCrowded: 1})
	if o := p.e.Occupancy(); len(o) != 1 || o[0] != (Occupancy{"z", 2, 1}) {
		t.Fatalf("%+v", o)
	}
	p.play(3*time.Second, zones, a)
	p.play(3*time.Second, zones, a, b)
	p.want(t, map[analytics.EventType]int{analytics.ZoneCrowded: 2})
}

func TestStateIsReleased(t *testing.T) {
	p := newPlayer(Config{SpeedLimit: 1})
	p.play(time.Second, nil, person(1, body(0), box))
	p.play(4*time.Second, nil, person(2, body(0), box))
	p.play(time.Second, nil)
	if len(p.e.latches) != 0 || len(p.e.trails) != 0 {
		t.Fatalf("залишився стан: %d, %d", len(p.e.latches), len(p.e.trails))
	}
}

func TestDemoSceneThroughTracker(t *testing.T) {
	const fps = 15
	for _, step := range []int{1, 5} {
		src, err := capture.NewSynthetic("demo", "fps=0,pose=1,frames=390")
		if err != nil {
			t.Fatal(err)
		}
		det := &detect.MockDetector{}
		tr, _ := track.NewByteTrack(track.DefaultConfig())
		e := NewEngine(Config{SpeedLimit: 100})
		zones := []analytics.Zone{{ID: "hall", MaxPeople: 1, Polygon: []analytics.Point{{330, 170}, {635, 170}, {635, 470}, {330, 470}}}}
		got := map[analytics.EventType]int{}
		for i := 0; ; i++ {
			f, err := src.Next(context.Background())
			if err != nil {
				break
			}
			if i%step != 0 {
				continue
			}
			now := t0.Add(time.Duration(i) * time.Second / fps)
			dets, _ := det.Detect(context.Background(), f)
			evs, _ := e.Process(analytics.FrameInfo{Time: now, Seq: f.Seq}, tr.Update(dets, now), zones)
			for _, ev := range evs {
				got[ev.Type]++
			}
		}
		for _, typ := range []analytics.EventType{analytics.HandRaised, analytics.SOS, analytics.HandAtFace, analytics.Fall} {
			if got[typ] != 1 {
				t.Errorf("%d FPS: %s = %d, усі: %v", fps/step, typ, got[typ], got)
			}
		}
		if got[analytics.ZoneCrowded] == 0 || step == 1 && got[analytics.SpeedExceeded] == 0 {
			t.Errorf("%d FPS: %v", fps/step, got)
		}
	}
}
