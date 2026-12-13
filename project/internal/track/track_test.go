package track

import (
	"math"
	"math/rand"
	"testing"
	"time"

	"lookout/internal/detect"
)

var t0 = time.Unix(0, 0)

func det(class string, x, y float64) detect.Detection {
	return detect.Detection{Class: class, Conf: 0.9, Box: detect.Box{X: x, Y: y, W: 50, H: 100}}
}

func TestKalmanConstantVelocity(t *testing.T) {
	kf := NewKalmanBox(detect.Box{X: 0, Y: 0, W: 50, H: 100})
	for i := 1; i <= 20; i++ {
		kf.Predict()
		kf.Update(detect.Box{X: float64(5 * i), Y: float64(2 * i), W: 50, H: 100})
	}
	var b detect.Box
	for i := 21; i <= 30; i++ {
		b = kf.Predict()
	}
	if math.Abs(b.X-150) > 2 || math.Abs(b.Y-60) > 2 {
		t.Fatalf("передбачення (%.1f,%.1f), очікувалось (150,60)", b.X, b.Y)
	}
}

func bruteMin(cost [][]float64) float64 {
	n, m := len(cost), len(cost[0])
	best := math.Inf(1)
	used := make([]bool, m)
	var rec func(i int, sum float64, cnt int)
	k := min(n, m)
	rec = func(i int, sum float64, cnt int) {
		if i == n {
			if cnt == k && sum < best {
				best = sum
			}
			return
		}
		if n-i > k-cnt {
			rec(i+1, sum, cnt)
		}
		for j := 0; j < m; j++ {
			if !used[j] {
				used[j] = true
				rec(i+1, sum+cost[i][j], cnt+1)
				used[j] = false
			}
		}
	}
	rec(0, 0, 0)
	return best
}

func TestHungarian(t *testing.T) {
	got := Hungarian([][]float64{{4, 1, 3}, {2, 0, 5}, {3, 2, 2}})
	if got[0] != 1 || got[1] != 0 || got[2] != 2 {
		t.Fatalf("еталон: %v", got)
	}
	if len(Hungarian(nil)) != 0 || len(Hungarian([][]float64{})) != 0 {
		t.Fatal("0×N")
	}
	if r := Hungarian([][]float64{{}, {}}); len(r) != 2 || r[0] != -1 {
		t.Fatalf("N×0: %v", r)
	}
	rng := rand.New(rand.NewSource(42))
	for it := 0; it < 300; it++ {
		n, m := 1+rng.Intn(5), 1+rng.Intn(5)
		c := make([][]float64, n)
		for i := range c {
			c[i] = make([]float64, m)
			for j := range c[i] {
				c[i][j] = float64(rng.Intn(20))
			}
		}
		sum, seen := 0.0, map[int]bool{}
		for i, j := range Hungarian(c) {
			if j >= 0 {
				if seen[j] {
					t.Fatal("стовпець використано двічі")
				}
				seen[j] = true
				sum += c[i][j]
			}
		}
		if len(seen) != min(n, m) || sum != bruteMin(c) {
			t.Fatalf("%dx%d сума %v ≠ еталон %v", n, m, sum, bruteMin(c))
		}
	}
}

func FuzzHungarian(f *testing.F) {
	f.Add(int64(1), uint8(3), uint8(4))
	f.Fuzz(func(t *testing.T, seed int64, n, m uint8) {
		rng := rand.New(rand.NewSource(seed))
		N, M := int(n%8), int(m%8)
		c := make([][]float64, N)
		for i := range c {
			c[i] = make([]float64, M)
			for j := range c[i] {
				c[i][j] = rng.Float64()
			}
		}
		Hungarian(c)
	})
}

func TestHungarianPanicsOnRagged(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("очікувалась паніка")
		}
	}()
	Hungarian([][]float64{{1, 2}, {1}})
}

func TestMustNewTrackerPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("від'ємний max-age має панікувати (REQ-ERR-03)")
		}
	}()
	MustNewTracker(Config{MaxAge: -1, MinHits: 1})
}

func TestNewSORTValidation(t *testing.T) {
	if _, err := NewSORT(Config{MaxAge: -1, MinHits: 1}); err == nil {
		t.Fatal("очікувалась помилка")
	}
}

func run(tr Tracker, frames [][]detect.Detection) (last []Track) {
	for _, f := range frames {
		last = tr.Update(f, t0)
	}
	return
}

func TestSORTEmptyAndInvalid(t *testing.T) {
	s, _ := NewSORT(DefaultConfig())
	if got := s.Update(nil, t0); len(got) != 0 {
		t.Fatal(got)
	}
	bad := []detect.Detection{
		{Class: "person", Conf: 0.9, Box: detect.Box{X: math.NaN(), W: 10, H: 10}},
		{Class: "person", Conf: 0.9, Box: detect.Box{W: -5, H: 10}},
	}
	s.Update(bad, t0)
	if s.Rejected() != 2 || len(s.tracks) != 0 {
		t.Fatalf("відкинуто %d, треків %d", s.Rejected(), len(s.tracks))
	}
}

func TestLifecycle(t *testing.T) {
	cfg := Config{MaxAge: 3, MinHits: 3, IoUThreshold: 0.3}
	s, _ := NewSORT(cfg)

	if got := s.Update([]detect.Detection{det("person", 500, 300)}, t0); len(got) != 0 {
		t.Fatal("tentative опублікований")
	}
	s.Update(nil, t0)
	if len(s.tracks) != 0 {
		t.Fatal("tentative має зникнути")
	}

	var got []Track
	for i := 0; i < 3; i++ {
		got = s.Update([]detect.Detection{det("person", 100+float64(i), 100)}, t0)
	}
	if len(got) != 1 || got[0].State != Confirmed {
		t.Fatalf("очікувався confirmed: %+v", got)
	}
	id := got[0].ID

	got = s.Update(nil, t0)
	if len(got) != 1 || got[0].State != Lost {
		t.Fatalf("очікувався lost: %+v", got)
	}

	got = s.Update([]detect.Detection{det("person", 102, 100)}, t0)
	if len(got) != 1 || got[0].State != Confirmed || got[0].ID != id {
		t.Fatalf("lost → confirmed: %+v", got)
	}

	for i := 0; i < cfg.MaxAge+2; i++ {
		got = s.Update(nil, t0)
	}
	if len(got) != 0 || len(s.tracks) != 0 {
		t.Fatalf("трек не видалено: %+v", got)
	}
}

func TestClassSeparation(t *testing.T) {
	s, _ := NewSORT(Config{MaxAge: 5, MinHits: 1, IoUThreshold: 0.3})
	s.Update([]detect.Detection{det("person", 100, 100)}, t0)
	got := s.Update([]detect.Detection{det("car", 101, 100)}, t0)
	ids := map[int64]bool{}
	for _, tr := range got {
		ids[tr.ID] = true
	}
	if len(ids) != 2 {
		t.Fatalf("очікувалось 2 різні треки: %+v", got)
	}
}

func TestCrossingIDSwitches(t *testing.T) {
	var frames []EvalFrame
	for i := 0; i < 60; i++ {
		a := detect.Box{X: 50 + 8*float64(i), Y: 100 + 3*float64(i), W: 50, H: 100}
		b := detect.Box{X: 450 - 8*float64(i), Y: 100 + 3*float64(i), W: 50, H: 100}
		frames = append(frames, EvalFrame{
			Dets: []detect.Detection{{Class: "person", Conf: .9, Box: a}, {Class: "person", Conf: .9, Box: b}},
			GT:   []GTObject{{1, "person", a}, {2, "person", b}},
		})
	}
	s, _ := NewSORT(DefaultConfig())
	if m := Evaluate(s, frames); m.IDSwitches > 1 {
		t.Fatalf("ID-switch = %d", m.IDSwitches)
	}

	s2, _ := NewSORT(DefaultConfig())
	var maxID int64
	for _, f := range frames {
		for _, tr := range s2.Update(f.Dets, t0) {
			if tr.ID > maxID+2 {
				t.Fatalf("ID стрибнув: %d після %d", tr.ID, maxID)
			}
			maxID = max(maxID, tr.ID)
		}
	}
}

func TestByteTrackBeatsSORTOnOcclusion(t *testing.T) {
	var frames []EvalFrame
	for i := 0; i < 80; i++ {
		b := detect.Box{X: 50 + 6*float64(i), Y: 100, W: 50, H: 100}
		conf := 0.9
		if i >= 30 && i < 45 {
			conf = 0.3
		}
		frames = append(frames, EvalFrame{
			Dets: []detect.Detection{{Class: "person", Conf: conf, Box: b}},
			GT:   []GTObject{{1, "person", b}},
		})
	}
	cfg := Config{MaxAge: 5, MinHits: 3, IoUThreshold: 0.3, HighConf: 0.5, LowConf: 0.1}
	s, _ := NewSORT(cfg)
	b, _ := NewByteTrack(cfg)

	var filtered []EvalFrame
	for _, f := range frames {
		g := EvalFrame{GT: f.GT}
		for _, d := range f.Dets {
			if d.Conf >= cfg.HighConf {
				g.Dets = append(g.Dets, d)
			}
		}
		filtered = append(filtered, g)
	}
	ms, mb := Evaluate(s, filtered), Evaluate(b, frames)
	if mb.IDSwitches >= ms.IDSwitches || mb.MOTA <= ms.MOTA {
		t.Fatalf("SORT %+v, ByteTrack %+v", ms, mb)
	}
	var _ Tracker = b
}

func TestByteTrackOverride(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MinHits = 1
	b, _ := NewByteTrack(cfg)
	var tr Tracker = b
	low := detect.Detection{Class: "person", Conf: 0.3, Box: detect.Box{W: 50, H: 100}}
	if got := tr.Update([]detect.Detection{low}, t0); len(got) != 0 {
		t.Fatal("ByteTrack не створює треки зі слабких детекцій")
	}
	s, _ := NewSORT(cfg)
	if got := Tracker(s).Update([]detect.Detection{low}, t0); len(got) != 1 {
		t.Fatal("SORT створює трек з будь-якої детекції")
	}
}

func TestEvaluatePerfect(t *testing.T) {
	var fr []EvalFrame
	for i := 0; i < 20; i++ {
		b := detect.Box{X: float64(i), Y: 0, W: 50, H: 100}
		fr = append(fr, EvalFrame{Dets: []detect.Detection{{Class: "car", Conf: .9, Box: b}}, GT: []GTObject{{1, "car", b}}})
	}
	s, _ := NewSORT(Config{MaxAge: 3, MinHits: 1, IoUThreshold: .3})
	m := Evaluate(s, fr)
	if m.MOTA < 0.99 || m.IDF1 < 0.99 || m.IDSwitches != 0 {
		t.Fatalf("%+v", m)
	}
}

func TestTrackerProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for sc := 0; sc < 1000; sc++ {
		s, _ := NewSORT(Config{MaxAge: 1 + rng.Intn(5), MinHits: 1 + rng.Intn(3), IoUThreshold: 0.3})
		classOf := map[int64]string{}
		for f := 0; f < 15; f++ {
			var ds []detect.Detection
			for k := rng.Intn(4); k > 0; k-- {
				cl := []string{"person", "car"}[rng.Intn(2)]
				ds = append(ds, det(cl, rng.Float64()*300, rng.Float64()*300))
			}
			seen := map[int64]bool{}
			for _, tr := range s.Update(ds, t0) {
				if seen[tr.ID] {
					t.Fatalf("дубль ID %d", tr.ID)
				}
				seen[tr.ID] = true
				if c, ok := classOf[tr.ID]; ok && c != tr.Class {
					t.Fatalf("ID %d змінив клас", tr.ID)
				}
				classOf[tr.ID] = tr.Class
			}
		}
	}
}
