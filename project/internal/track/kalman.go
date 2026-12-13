package track

import (
	"math"

	"lookout/internal/detect"
)

type mat [][]float64

func zeros(r, c int) mat {
	m := make(mat, r)
	for i := range m {
		m[i] = make([]float64, c)
	}
	return m
}

func eye(n int) mat {
	m := zeros(n, n)
	for i := range m {
		m[i][i] = 1
	}
	return m
}

func (a mat) mul(b mat) mat {
	out := zeros(len(a), len(b[0]))
	for i := range a {
		for k := range b {
			if a[i][k] == 0 {
				continue
			}
			for j := range b[0] {
				out[i][j] += a[i][k] * b[k][j]
			}
		}
	}
	return out
}

func (a mat) t() mat {
	out := zeros(len(a[0]), len(a))
	for i := range a {
		for j := range a[i] {
			out[j][i] = a[i][j]
		}
	}
	return out
}

func (a mat) add(b mat, sign float64) mat {
	out := zeros(len(a), len(a[0]))
	for i := range a {
		for j := range a[i] {
			out[i][j] = a[i][j] + sign*b[i][j]
		}
	}
	return out
}

func (a mat) inv() (mat, bool) {
	n := len(a)
	aug := zeros(n, 2*n)
	for i := range a {
		copy(aug[i], a[i])
		aug[i][n+i] = 1
	}
	for c := 0; c < n; c++ {
		p := c
		for r := c + 1; r < n; r++ {
			if math.Abs(aug[r][c]) > math.Abs(aug[p][c]) {
				p = r
			}
		}
		if math.Abs(aug[p][c]) < 1e-12 {
			return nil, false
		}
		aug[c], aug[p] = aug[p], aug[c]
		d := aug[c][c]
		for j := range aug[c] {
			aug[c][j] /= d
		}
		for r := 0; r < n; r++ {
			if r != c && aug[r][c] != 0 {
				f := aug[r][c]
				for j := range aug[r] {
					aug[r][j] -= f * aug[c][j]
				}
			}
		}
	}
	out := zeros(n, n)
	for i := range out {
		copy(out[i], aug[i][n:])
	}
	return out, true
}

type KalmanBox struct {
	x       mat
	p       mat
	f, q    mat
	h, r    mat
	h1, f1t mat
}

func boxToZ(b detect.Box) mat {
	cx, cy := b.Center()
	return mat{{cx}, {cy}, {b.W * b.H}, {b.W / b.H}}
}

func NewKalmanBox(b detect.Box) *KalmanBox {
	k := &KalmanBox{f: eye(7), q: eye(7), h: zeros(4, 7), r: eye(4), p: eye(7)}
	k.f[0][4], k.f[1][5], k.f[2][6] = 1, 1, 1
	for i := 0; i < 4; i++ {
		k.h[i][i] = 1
	}
	k.r[2][2], k.r[3][3] = 10, 10
	for i := 4; i < 7; i++ {
		k.p[i][i] *= 1000
		k.q[i][i] *= 0.01
	}
	for i := range k.p {
		k.p[i][i] *= 10
	}
	k.q[6][6] *= 0.01
	k.x = zeros(7, 1)
	z := boxToZ(b)
	for i := 0; i < 4; i++ {
		k.x[i][0] = z[i][0]
	}
	return k
}

func (k *KalmanBox) Predict() detect.Box {
	if k.x[6][0]+k.x[2][0] <= 0 {
		k.x[6][0] = 0
	}
	k.x = k.f.mul(k.x)
	k.p = k.f.mul(k.p).mul(k.f.t()).add(k.q, 1)
	return k.Box()
}

func (k *KalmanBox) Update(b detect.Box) {
	z := boxToZ(b)
	y := z.add(k.h.mul(k.x), -1)
	s := k.h.mul(k.p).mul(k.h.t()).add(k.r, 1)
	sinv, ok := s.inv()
	if !ok {
		return
	}
	gain := k.p.mul(k.h.t()).mul(sinv)
	k.x = k.x.add(gain.mul(y), 1)
	k.p = eye(7).add(gain.mul(k.h), -1).mul(k.p)
}

func (k *KalmanBox) Box() detect.Box {
	s, r := k.x[2][0], k.x[3][0]
	if s <= 0 || r <= 0 {
		return detect.Box{X: k.x[0][0], Y: k.x[1][0]}
	}
	w := math.Sqrt(s * r)
	h := s / w
	return detect.Box{X: k.x[0][0] - w/2, Y: k.x[1][0] - h/2, W: w, H: h}
}
