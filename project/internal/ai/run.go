package ai

import (
	"fmt"
	"sort"
	"time"

	"lookout/internal/detect"
	"lookout/internal/track"
)

type Outcome struct {
	IDs      int
	Classes  []string
	Rejected int
}

type rejecter interface{ Rejected() int }

func (s *Scenario) NewTracker(kind string) (track.Tracker, error) {
	cfg := track.DefaultConfig()
	if s.Config != nil {
		cfg.MaxAge, cfg.MinHits = s.Config.MaxAge, s.Config.MinHits
	}
	if kind == "bytetrack" {
		return track.NewByteTrack(cfg)
	}
	return track.NewSORT(cfg)
}

func (s *Scenario) Run(tr track.Tracker) Outcome {
	ids := map[int64]bool{}
	classes := map[string]bool{}
	ts := time.Unix(0, 0)
	for _, f := range s.Frames {
		dets := make([]detect.Detection, len(f.Dets))
		for i, d := range f.Dets {
			dets[i] = detect.Detection{Class: d.Class, Conf: d.Conf, Box: detect.Box{X: float64(d.X), Y: float64(d.Y), W: float64(d.W), H: float64(d.H)}}
		}
		for _, t := range tr.Update(dets, ts) {
			if t.State == track.Confirmed {
				ids[t.ID], classes[t.Class] = true, true
			}
		}
		ts = ts.Add(time.Second / 15)
	}
	o := Outcome{IDs: len(ids)}
	for c := range classes {
		o.Classes = append(o.Classes, c)
	}
	sort.Strings(o.Classes)
	if r, ok := tr.(rejecter); ok {
		o.Rejected = r.Rejected()
	}
	return o
}

func (s *Scenario) Check(o Outcome) error {
	e := s.Expect
	if o.IDs < e.MinIDs || o.IDs > e.MaxIDs {
		return fmt.Errorf("різних confirmed ID: %d, очікувалось %d..%d", o.IDs, e.MinIDs, e.MaxIDs)
	}
	want := append([]string(nil), e.Classes...)
	sort.Strings(want)
	if fmt.Sprint(want) != fmt.Sprint(o.Classes) && !(len(want) == 0 && len(o.Classes) == 0) {
		return fmt.Errorf("класи треків: %v, очікувалось %v", o.Classes, want)
	}
	if e.Rejected != nil && o.Rejected != *e.Rejected {
		return fmt.Errorf("відкинуто детекцій: %d, очікувалось %d", o.Rejected, *e.Rejected)
	}
	return nil
}
