package capture

import (
	"image"
	"image/color"
	"math"
)

const (
	actorPeriod = 26.0
	actorX      = 200.0
	actorFloor  = 440.0
	actorScale  = 1.15
	poseSeconds = 15.0
)

type joints [17][2]float64

func standing() joints {
	return joints{{0, 180}, {-6, 186}, {6, 186}, {-13, 183}, {13, 183}, {-24, 150}, {24, 150}, {-32, 120}, {32, 120},
		{-34, 92}, {34, 92}, {-15, 95}, {15, 95}, {-16, 48}, {16, 48}, {-17, 5}, {17, 5}}
}

func (j *joints) raise(side int) {
	s := float64(2*side - 1)
	j[7+side], j[9+side] = [2]float64{38 * s, 182}, [2]float64{36 * s, 220}
}

func (j *joints) toFace() { j[8], j[10] = [2]float64{38, 128}, [2]float64{11, 172} }

func (j *joints) walk(phase float64) {
	d := 16 * math.Sin(phase)
	j[13][0] += d
	j[15][0] += 1.6 * d
	j[14][0] -= d
	j[16][0] -= 1.6 * d
	j[9][0] -= d
	j[10][0] += d
}

func actorPose(t float64) (j joints, angle float64) {
	j = standing()
	switch t = math.Mod(t, actorPeriod); {
	case t >= 3 && t < 6:
		j.raise(1)
	case t >= 8 && t < 11:
		j.raise(0)
		j.raise(1)
	case t >= 13 && t < 17.5:
		j.toFace()
	case t >= 19 && t < 19.6:
		angle = (t - 19) / 0.6 * math.Pi / 2
	case t >= 19.6 && t < 24:
		angle = math.Pi / 2
	case t >= 24 && t < 25:
		angle = (25 - t) * math.Pi / 2
	}
	return j, angle
}

func (j joints) place(x, floor, scale, angle float64) [][3]float64 {
	sin, cos := math.Sincos(angle)
	out := make([][3]float64, len(j))
	for i, p := range j {
		px, py := p[0]*scale, p[1]*scale
		out[i] = [3]float64{x + px*cos + py*sin, floor - (py*cos - px*sin) - 24*scale*sin, 0.95}
	}
	return out
}

func personAt(pts [][3]float64, scale float64) Object {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range pts {
		x0, y0, x1, y1 = min(x0, p[0]), min(y0, p[1]), max(x1, p[0]), max(y1, p[1])
	}
	pad := 14 * scale
	return Object{Class: "person", X: x0 - pad, Y: y0 - pad, W: x1 - x0 + 2*pad, H: y1 - y0 + 2*pad, Points: pts}
}

func poseScene(n, fps float64) []Object {
	if fps <= 0 {
		fps = poseSeconds
	}
	t := n / fps
	j, angle := actorPose(t)
	out := []Object{personAt(j.place(actorX, actorFloor, actorScale, angle), actorScale)}
	for i, w := range []struct{ x0, v, floor, scale float64 }{{470, 45, 430, 0.62}, {620, 38, 400, 0.55}, {360, 140, 140, 0.5}} {
		j := standing()
		j.walk(t*w.v/8 + float64(i))
		out = append(out, personAt(j.place(330+reflect(w.x0-330, w.v, t, 280), w.floor, w.scale, 0), w.scale))
	}
	return out
}

var actorBones = [][2]int{{5, 7}, {7, 9}, {6, 8}, {8, 10}, {5, 6}, {5, 11}, {6, 12}, {11, 12}, {11, 13}, {13, 15}, {12, 14}, {14, 16}}

func drawPerson(img *image.RGBA, o Object) {
	cloth, skin, dark := color.RGBA{90, 120, 200, 255}, color.RGBA{224, 180, 150, 255}, color.RGBA{40, 30, 30, 255}
	p := o.Points
	head := math.Hypot(p[3][0]-p[4][0], p[3][1]-p[4][1]) * 0.72
	for _, b := range actorBones {
		limb(img, p[b[0]], p[b[1]], head*0.35, cloth)
	}
	disc(img, p[0][0], p[0][1], head, skin)
	disc(img, p[1][0], p[1][1], head*0.16, dark)
	disc(img, p[2][0], p[2][1], head*0.16, dark)
}

func limb(img *image.RGBA, a, b [3]float64, r float64, c color.RGBA) {
	steps := int(math.Hypot(a[0]-b[0], a[1]-b[1])/2) + 1
	for i := 0; i <= steps; i++ {
		k := float64(i) / float64(steps)
		disc(img, a[0]+(b[0]-a[0])*k, a[1]+(b[1]-a[1])*k, r, c)
	}
}

func disc(img *image.RGBA, cx, cy, r float64, c color.RGBA) {
	box := image.Rect(int(cx-r), int(cy-r), int(cx+r)+2, int(cy+r)+2).Intersect(img.Bounds())
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if math.Hypot(float64(x)-cx, float64(y)-cy) <= r {
				img.SetRGBA(x, y, c)
			}
		}
	}
}
