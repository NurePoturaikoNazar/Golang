package ai

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"lookout/internal/errs"
)

type Num float64

func (n *Num) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		switch strings.ToLower(s) {
		case "nan":
			*n = Num(math.NaN())
		case "inf", "+inf":
			*n = Num(math.Inf(1))
		case "-inf":
			*n = Num(math.Inf(-1))
		default:
			return fmt.Errorf("невідоме числове значення %q", s)
		}
		return nil
	}
	var f float64
	if err := json.Unmarshal(b, &f); err != nil {
		return err
	}
	*n = Num(f)
	return nil
}

func (n Num) MarshalJSON() ([]byte, error) {
	f := float64(n)
	switch {
	case math.IsNaN(f):
		return []byte(`"NaN"`), nil
	case math.IsInf(f, 1):
		return []byte(`"Inf"`), nil
	case math.IsInf(f, -1):
		return []byte(`"-Inf"`), nil
	}
	return json.Marshal(f)
}

type Det struct {
	Class string  `json:"class"`
	Conf  float64 `json:"conf"`
	X     Num     `json:"x"`
	Y     Num     `json:"y"`
	W     Num     `json:"w"`
	H     Num     `json:"h"`
}

type Frame struct {
	Dets []Det `json:"dets"`
}

type TrackerCfg struct {
	MaxAge  int `json:"max_age"`
	MinHits int `json:"min_hits"`
}

type Expect struct {
	MinIDs   int      `json:"min_ids"`
	MaxIDs   int      `json:"max_ids"`
	Classes  []string `json:"classes"`
	Rejected *int     `json:"rejected,omitempty"`
}

type Scenario struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Category   string      `json:"category"`
	Req        string      `json:"req,omitempty"`
	Status     string      `json:"status"`
	ReviewedBy string      `json:"reviewed_by"`
	Note       string      `json:"note"`
	Config     *TrackerCfg `json:"config,omitempty"`
	Frames     []Frame     `json:"frames"`
	Expect     Expect      `json:"expect"`
}

var Categories = []string{"crossing", "occlusion", "fast_motion", "empty_frames", "same_point_classes", "invalid_input"}

const (
	Pending  = "pending"
	Accepted = "accepted"
	Rejected = "rejected"
)

func bad(format string, a ...any) error {
	return fmt.Errorf(format+": %w", append(a, errs.ErrInvalidConfig)...)
}

func (s *Scenario) Validate() error {
	switch {
	case s.ID == "" || s.Name == "":
		return bad("сценарій без id або name")
	case len(s.Frames) == 0:
		return bad("%s: порожній масив frames", s.ID)
	case s.Status != Pending && s.Status != Accepted && s.Status != Rejected:
		return bad("%s: невірний status %q", s.ID, s.Status)
	case s.Status == Accepted && s.ReviewedBy == "":
		return bad("%s: accepted без reviewed_by — сценарій приймає лише людина", s.ID)
	case s.Expect.MinIDs < 0 || s.Expect.MaxIDs < s.Expect.MinIDs:
		return bad("%s: expect.min_ids/max_ids неузгоджені", s.ID)
	case s.Config != nil && (s.Config.MaxAge < 0 || s.Config.MinHits < 1):
		return bad("%s: config.max_age ≥ 0, min_hits ≥ 1", s.ID)
	}
	lax := s.Category == "invalid_input"
	for i, f := range s.Frames {
		for j, d := range f.Dets {
			if d.Class == "" || d.Conf < 0 || d.Conf > 1 {
				return bad("%s: frames[%d].dets[%d]: клас або conf некоректні", s.ID, i, j)
			}
			if lax {
				continue
			}
			for _, v := range []Num{d.X, d.Y, d.W, d.H} {
				if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
					return bad("%s: frames[%d].dets[%d]: NaN/Inf поза категорією invalid_input", s.ID, i, j)
				}
			}
			if d.W <= 0 || d.H <= 0 {
				return bad("%s: frames[%d].dets[%d]: розмір рамки має бути > 0", s.ID, i, j)
			}
		}
	}
	return nil
}

func Parse(data []byte) (*Scenario, error) {
	var s Scenario
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return nil, bad("розбір сценарію: %v", err)
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return &s, nil
}

func CleanJSON(text string) string {
	text = strings.TrimSpace(text)
	if i, j := strings.Index(text, "["), strings.LastIndex(text, "]"); i >= 0 && j > i {
		return text[i : j+1]
	}
	return text
}

func ParseResponse(text string) (ok []*Scenario, rejected []error, err error) {
	var raws []json.RawMessage
	if e := json.Unmarshal([]byte(CleanJSON(text)), &raws); e != nil {
		return nil, nil, bad("відповідь ШІ не є JSON-масивом: %v", e)
	}
	for _, r := range raws {
		s, e := Parse(r)
		if e != nil {
			rejected = append(rejected, e)
			continue
		}
		ok = append(ok, s)
	}
	return ok, rejected, nil
}

func Load(dir string) ([]*Scenario, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	var out []*Scenario
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		s, err := Parse(b)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		out = append(out, s)
	}
	return out, nil
}

func Save(dir string, s *Scenario) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, s.ID+".json"), append(b, '\n'), 0o644)
}
