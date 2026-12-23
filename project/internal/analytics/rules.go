package analytics

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sync/atomic"

	"lookout/internal/errs"
)

type Point [2]float64

type Line struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	A    Point  `json:"a"`
	B    Point  `json:"b"`
}

type Zone struct {
	ID           string  `json:"id"`
	Name         string  `json:"name,omitempty"`
	Polygon      []Point `json:"polygon"`
	DwellSeconds float64 `json:"dwell_seconds,omitempty"`
	MaxPeople    int     `json:"max_people,omitempty"`
}

func (z Zone) Contains(p Point) bool { return pointInPolygon(p, z.Polygon) }

type Rules struct {
	Lines []Line `json:"lines"`
	Zones []Zone `json:"zones"`
}

func ParseRules(data []byte) (*Rules, error) {
	var r Rules
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("zones: %v: %w", err, errs.ErrInvalidRule)
	}
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return &r, nil
}

func (r *Rules) Validate() error {
	ids := map[string]bool{}
	bad := func(format string, a ...any) error {
		return fmt.Errorf(format+": %w", append(a, errs.ErrInvalidRule)...)
	}
	for i, l := range r.Lines {
		switch {
		case l.ID == "":
			return bad("lines[%d].id порожній", i)
		case ids[l.ID]:
			return bad("lines[%d].id %q дублюється", i, l.ID)
		case l.A == l.B || !finite(l.A) || !finite(l.B):
			return bad("lines[%d] (%s): точки a і b мають бути різними скінченними числами", i, l.ID)
		}
		ids[l.ID] = true
	}
	for i, z := range r.Zones {
		switch {
		case z.ID == "":
			return bad("zones[%d].id порожній", i)
		case ids[z.ID]:
			return bad("zones[%d].id %q дублюється", i, z.ID)
		case len(z.Polygon) < 3:
			return bad("zones[%d].polygon (%s): потрібно ≥ 3 вершин, є %d", i, z.ID, len(z.Polygon))
		case z.DwellSeconds < 0:
			return bad("zones[%d].dwell_seconds (%s) від'ємний", i, z.ID)
		case z.MaxPeople < 0:
			return bad("zones[%d].max_people (%s) від'ємний", i, z.ID)
		case selfIntersects(z.Polygon):
			return bad("zones[%d].polygon (%s): полігон самоперетинається", i, z.ID)
		}
		for _, p := range z.Polygon {
			if !finite(p) {
				return bad("zones[%d].polygon (%s): нескінченна координата", i, z.ID)
			}
		}
		ids[z.ID] = true
	}
	return nil
}

func finite(p Point) bool {
	return !math.IsNaN(p[0]) && !math.IsNaN(p[1]) && !math.IsInf(p[0], 0) && !math.IsInf(p[1], 0)
}

func cross(o, a, b Point) float64 { return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0]) }

func sgn(v float64) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

func segIntersect(a, b, c, d Point) bool {
	d1, d2 := sgn(cross(a, b, c)), sgn(cross(a, b, d))
	d3, d4 := sgn(cross(c, d, a)), sgn(cross(c, d, b))
	if d1 != d2 && d3 != d4 {
		return true
	}
	on := func(p, q, r Point) bool {
		return math.Min(p[0], q[0]) <= r[0] && r[0] <= math.Max(p[0], q[0]) && math.Min(p[1], q[1]) <= r[1] && r[1] <= math.Max(p[1], q[1])
	}
	return (d1 == 0 && on(a, b, c)) || (d2 == 0 && on(a, b, d)) || (d3 == 0 && on(c, d, a)) || (d4 == 0 && on(c, d, b))
}

func selfIntersects(p []Point) bool {
	n := len(p)
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			if j == i+1 || (i == 0 && j == n-1) {
				continue
			}
			if segIntersect(p[i], p[(i+1)%n], p[j], p[(j+1)%n]) {
				return true
			}
		}
	}
	return false
}

func pointInPolygon(pt Point, poly []Point) bool {
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a[1] > pt[1]) != (b[1] > pt[1]) && pt[0] < (b[0]-a[0])*(pt[1]-a[1])/(b[1]-a[1])+a[0] {
			in = !in
		}
	}
	return in
}

type RuleSet struct{ p atomic.Pointer[Rules] }

func NewRuleSet(r *Rules) *RuleSet {
	s := &RuleSet{}
	s.Set(r)
	return s
}

func (s *RuleSet) Get() *Rules { return s.p.Load() }

func (s *RuleSet) Set(r *Rules) {
	if r == nil {
		r = &Rules{}
	}
	s.p.Store(r)
}
