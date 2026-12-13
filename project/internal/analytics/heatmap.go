package analytics

import (
	"image"
	"image/color"
	"image/png"
	"io"
	"sync"
	"time"
)

type Heatmap struct {
	mu   sync.Mutex
	n    int
	grid [][]float64
	last time.Time
}

func NewHeatmap(n int) *Heatmap {
	if n <= 0 {
		n = 16
	}
	g := make([][]float64, n)
	for i := range g {
		g[i] = make([]float64, n)
	}
	return &Heatmap{n: n, grid: g}
}

func (h *Heatmap) Add(cx, cy float64, w, ht int, ts time.Time) {
	if h == nil || w <= 0 || ht <= 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	dt := 0.0
	if !h.last.IsZero() {
		dt = min(ts.Sub(h.last).Seconds(), 1)
	}
	if ts.After(h.last) {
		h.last = ts
	}
	x, y := int(cx/float64(w)*float64(h.n)), int(cy/float64(ht)*float64(h.n))
	if x < 0 || y < 0 || x >= h.n || y >= h.n {
		return
	}
	h.grid[y][x] += dt
}

func (h *Heatmap) Snapshot() [][]float64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([][]float64, h.n)
	for i := range out {
		out[i] = append([]float64(nil), h.grid[i]...)
	}
	return out
}

func (h *Heatmap) WritePNG(w io.Writer, scale int) error {
	g := h.Snapshot()
	mx := 0.0
	for _, r := range g {
		for _, v := range r {
			mx = max(mx, v)
		}
	}
	if scale < 1 {
		scale = 16
	}
	img := image.NewRGBA(image.Rect(0, 0, h.n*scale, h.n*scale))
	for y := 0; y < h.n*scale; y++ {
		for x := 0; x < h.n*scale; x++ {
			t := 0.0
			if mx > 0 {
				t = g[y/scale][x/scale] / mx
			}
			img.Set(x, y, color.RGBA{uint8(255 * t), 0, uint8(255 * (1 - t)), 255})
		}
	}
	return png.Encode(w, img)
}
