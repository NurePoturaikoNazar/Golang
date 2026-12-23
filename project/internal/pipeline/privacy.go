package pipeline

import (
	"image"
	"image/color"

	"lookout/internal/detect"
	"lookout/internal/track"
)

func hideHeads(img *image.RGBA, dets []detect.Detection, tracks []track.Track) {
	for _, d := range dets {
		if d.Class == "person" {
			pixelate(img, headArea(d.Box, d.Points))
		}
	}
	for _, t := range tracks {
		if t.Class == "person" && t.TimeSinceUpdate > 0 {
			pixelate(img, headArea(t.Box, nil))
		}
	}
}

func headArea(b detect.Box, p []detect.Keypoint) image.Rectangle {
	x0, y0, x1, y1, n := 1e9, 1e9, -1e9, -1e9, 0
	for i := 0; i < 5 && len(p) >= 17; i++ {
		if visible(p, i, 0.3) {
			x0, y0, x1, y1, n = min(x0, p[i].X), min(y0, p[i].Y), max(x1, p[i].X), max(y1, p[i].Y), n+1
		}
	}
	if n == 0 {
		top := image.Rect(int(b.X), int(b.Y), int(b.X+b.W)+1, int(b.Y+0.35*b.H)+1)
		if b.W > b.H {
			return image.Rect(int(b.X), int(b.Y), int(b.X+b.W)+1, int(b.Y+b.H)+1)
		}
		return top
	}
	half := max((x1-x0)*1.3, (y1-y0)*1.3, max(b.W, b.H)*0.1, 12)
	cx, cy := (x0+x1)/2, (y0+y1)/2
	return image.Rect(int(cx-half), int(cy-half), int(cx+half)+1, int(cy+half)+1)
}

func pixelate(img *image.RGBA, r image.Rectangle) {
	r = r.Intersect(img.Bounds())
	if r.Empty() {
		return
	}
	size := max(max(r.Dx(), r.Dy())/5, 8)
	for y := r.Min.Y; y < r.Max.Y; y += size {
		for x := r.Min.X; x < r.Max.X; x += size {
			cell := image.Rect(x, y, x+size, y+size).Intersect(r)
			fillRect(img, cell, average(img, cell))
		}
	}
}

func average(img *image.RGBA, r image.Rectangle) color.RGBA {
	var sr, sg, sb, n int
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := img.RGBAAt(x, y)
			sr, sg, sb, n = sr+int(c.R), sg+int(c.G), sb+int(c.B), n+1
		}
	}
	return color.RGBA{uint8(sr / n), uint8(sg / n), uint8(sb / n), 255}
}
