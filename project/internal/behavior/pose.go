package behavior

import (
	"math"

	"lookout/internal/detect"
)

const (
	nose          = 0
	leftShoulder  = 5
	rightShoulder = 6
	leftWrist     = 9
	rightWrist    = 10
	leftHip       = 11
	rightHip      = 12

	minVisibility = 0.4
)

type Pose []detect.Keypoint

func (p Pose) at(i int) (detect.Keypoint, bool) {
	if len(p) < 17 || p[i].V < minVisibility {
		return detect.Keypoint{}, false
	}
	return p[i], true
}

func (p Pose) mid(a, b int) (detect.Keypoint, bool) {
	ka, okA := p.at(a)
	kb, okB := p.at(b)
	switch {
	case okA && okB:
		return detect.Keypoint{X: (ka.X + kb.X) / 2, Y: (ka.Y + kb.Y) / 2, V: 1}, true
	case okA:
		return ka, true
	}
	return kb, okB
}

func dist(a, b detect.Keypoint) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) }

func (p Pose) scale() float64 {
	s := 0.0
	l, okL := p.at(leftShoulder)
	r, okR := p.at(rightShoulder)
	if okL && okR {
		s = dist(l, r)
	}
	sh, okS := p.mid(leftShoulder, rightShoulder)
	hip, okH := p.mid(leftHip, rightHip)
	if okS && okH {
		s = max(s, dist(sh, hip)*0.6)
	}
	return s
}

func (p Pose) atFace(wrist int) bool {
	w, okW := p.at(wrist)
	n, okN := p.at(nose)
	s := p.scale()
	return okW && okN && s > 0 && dist(w, n) < 0.6*s
}

func (p Pose) raised(wrist int) bool {
	w, okW := p.at(wrist)
	sh, okS := p.mid(leftShoulder, rightShoulder)
	s := p.scale()
	if !okW || !okS || s <= 0 || p.atFace(wrist) {
		return false
	}
	if n, ok := p.at(nose); ok {
		return w.Y < n.Y-0.3*s
	}
	return w.Y < sh.Y-s
}

func (p Pose) handsUp() int {
	if o := postureOf(p, detect.Box{}); o == lying || o == tilted {
		return 0
	}
	n := 0
	for _, w := range []int{leftWrist, rightWrist} {
		if p.raised(w) {
			n++
		}
	}
	return n
}

type posture int

const (
	unknown posture = iota
	upright
	tilted
	lying
)

func postureOf(p Pose, b detect.Box) posture {
	if len(p) == 0 {
		switch {
		case b.H > 1.3*b.W:
			return upright
		case b.W > 1.2*b.H:
			return lying
		}
		return tilted
	}
	sh, okS := p.mid(leftShoulder, rightShoulder)
	hip, okH := p.mid(leftHip, rightHip)
	if !okS || !okH || sh == hip {
		return unknown
	}
	angle := math.Atan2(math.Abs(sh.X-hip.X), hip.Y-sh.Y) * 180 / math.Pi
	switch {
	case angle < 30:
		return upright
	case angle > 55:
		return lying
	}
	return tilted
}
