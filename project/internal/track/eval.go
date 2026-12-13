package track

import (
	"time"

	"lookout/internal/detect"
)

type GTObject struct {
	ID    int
	Class string
	Box   detect.Box
}

type EvalFrame struct {
	Dets []detect.Detection
	GT   []GTObject
}

type Metrics struct {
	MOTA, IDF1      float64
	IDSwitches      int
	FP, FN, GTTotal int
	IDTP, PredTotal int
}

func Evaluate(tr Tracker, frames []EvalFrame) Metrics {
	var m Metrics
	lastTrack := map[int]int64{}
	pair := map[[2]int64]int{}
	ts := time.Unix(0, 0)
	for _, f := range frames {
		tracks := tr.Update(f.Dets, ts)
		ts = ts.Add(time.Second / 15)
		m.GTTotal += len(f.GT)
		m.PredTotal += len(tracks)
		cost := make([][]float64, len(f.GT))
		for i, g := range f.GT {
			cost[i] = make([]float64, len(tracks))
			for j, t := range tracks {
				if g.Class == t.Class {
					cost[i][j] = 1 - detect.IoU(g.Box, t.Box)
				} else {
					cost[i][j] = 1
				}
			}
		}
		matched := 0
		for i, j := range Hungarian(cost) {
			if j < 0 || cost[i][j] > 0.5 {
				continue
			}
			matched++
			g, t := f.GT[i].ID, tracks[j].ID
			if prev, ok := lastTrack[g]; ok && prev != t {
				m.IDSwitches++
			}
			lastTrack[g] = t
			pair[[2]int64{int64(g), t}]++
		}
		m.FN += len(f.GT) - matched
		m.FP += len(tracks) - matched
	}
	if m.GTTotal > 0 {
		m.MOTA = 1 - float64(m.FN+m.FP+m.IDSwitches)/float64(m.GTTotal)
	}

	gi, ti := map[int64]int{}, map[int64]int{}
	for k := range pair {
		if _, ok := gi[k[0]]; !ok {
			gi[k[0]] = len(gi)
		}
		if _, ok := ti[k[1]]; !ok {
			ti[k[1]] = len(ti)
		}
	}
	if len(gi) > 0 {
		cost := make([][]float64, len(gi))
		for i := range cost {
			cost[i] = make([]float64, len(ti))
		}
		for k, c := range pair {
			cost[gi[k[0]]][ti[k[1]]] = -float64(c)
		}
		for i, j := range Hungarian(cost) {
			if j >= 0 {
				m.IDTP -= int(cost[i][j])
			}
		}
	}
	if d := m.GTTotal + m.PredTotal; d > 0 {
		m.IDF1 = 2 * float64(m.IDTP) / float64(d)
	}
	return m
}
