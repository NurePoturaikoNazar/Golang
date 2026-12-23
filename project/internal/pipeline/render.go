package pipeline

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"strconv"

	"lookout/internal/analytics"
	"lookout/internal/detect"
	"lookout/internal/track"
)

var glyphs = map[rune][5]uint8{
	'0': {7, 5, 5, 5, 7}, '1': {2, 6, 2, 2, 7}, '2': {7, 1, 7, 4, 7}, '3': {7, 1, 7, 1, 7}, '4': {5, 5, 7, 1, 1},
	'5': {7, 4, 7, 1, 7}, '6': {7, 4, 7, 5, 7}, '7': {7, 1, 1, 1, 1}, '8': {7, 5, 7, 5, 7}, '9': {7, 5, 7, 1, 7},
	'A': {2, 5, 7, 5, 5}, 'C': {3, 4, 4, 4, 3}, 'D': {6, 5, 5, 5, 6}, 'E': {7, 4, 6, 4, 7}, 'F': {7, 4, 6, 4, 4},
	'H': {5, 5, 7, 5, 5}, 'L': {4, 4, 4, 4, 7}, 'N': {6, 5, 5, 5, 5}, 'O': {2, 5, 5, 5, 2}, 'P': {6, 5, 6, 4, 4},
	'S': {3, 4, 2, 1, 6}, 'T': {7, 2, 2, 2, 2}, 'U': {5, 5, 5, 5, 7}, 'X': {5, 5, 2, 5, 5}, '/': {1, 1, 2, 4, 4},
}

func drawText(img *image.RGBA, x, y int, text string, c color.RGBA) {
	for i, ch := range text {
		for r, bits := range glyphs[ch] {
			for col := 0; col < 3; col++ {
				if bits>>(2-col)&1 == 1 {
					fillRect(img, image.Rect(x+(i*4+col)*2, y+r*2, x+(i*4+col)*2+2, y+r*2+2), c)
				}
			}
		}
	}
}

func drawLabel(img *image.RGBA, x, y int, text string, c color.RGBA) {
	fillRect(img, image.Rect(x, y, x+len(text)*8+4, y+16), c)
	drawText(img, x+3, y+3, text, color.RGBA{255, 255, 255, 255})
}

func fillRect(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	draw.Draw(img, r.Intersect(img.Bounds()), image.NewUniform(c), image.Point{}, draw.Src)
}

func strokeRect(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	fillRect(img, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+2), c)
	fillRect(img, image.Rect(r.Min.X, r.Max.Y-2, r.Max.X, r.Max.Y), c)
	fillRect(img, image.Rect(r.Min.X, r.Min.Y, r.Min.X+2, r.Max.Y), c)
	fillRect(img, image.Rect(r.Max.X-2, r.Min.Y, r.Max.X, r.Max.Y), c)
}

func drawLine(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA) {
	dx, dy := abs(x1-x0), -abs(y1-y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	for err := dx + dy; ; {
		fillRect(img, image.Rect(x0, y0, x0+2, y0+2), c)
		if x0 == x1 && y0 == y1 {
			return
		}
		if e2 := 2 * err; e2 >= dy {
			err += dy
			x0 += sx
		} else if e2 <= dx {
			err += dx
			y0 += sy
		}
	}
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

var palette = []color.RGBA{{255, 80, 80, 255}, {80, 255, 120, 255}, {80, 180, 255, 255}, {255, 220, 60, 255}, {230, 100, 255, 255}}

func renderJPEG(tf trackedFrame, rules *analytics.Rules, privacy bool) []byte {
	src := tf.frame.Img
	if src == nil {
		return nil
	}
	img := image.NewRGBA(src.Bounds())
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
	if privacy {
		hideHeads(img, tf.dets, tf.tracks)
	}
	white := color.RGBA{255, 255, 255, 255}
	for _, l := range rules.Lines {
		drawLine(img, int(l.A[0]), int(l.A[1]), int(l.B[0]), int(l.B[1]), color.RGBA{255, 60, 200, 255})
	}
	for _, z := range rules.Zones {
		for i := range z.Polygon {
			a, b := z.Polygon[i], z.Polygon[(i+1)%len(z.Polygon)]
			drawLine(img, int(a[0]), int(a[1]), int(b[0]), int(b[1]), color.RGBA{60, 255, 255, 255})
		}
	}
	for _, t := range tf.tracks {
		c := palette[int(t.ID)%len(palette)]
		if t.State == track.Lost {
			c = color.RGBA{150, 150, 150, 255}
		}
		r := image.Rect(int(t.Box.X), int(t.Box.Y), int(t.Box.X+t.Box.W), int(t.Box.Y+t.Box.H))
		o := tf.over[t.ID]
		for i := 1; i < len(o.Trail); i++ {
			a, b := o.Trail[i-1], o.Trail[i]
			drawLine(img, int(a[0]), int(a[1]), int(b[0]), int(b[1]), c)
		}
		if o.Label != "" {
			c = alertColor
			drawLabel(img, max(r.Min.X, 0), min(r.Max.Y+2, img.Bounds().Max.Y-16), o.Label, c)
		}
		strokeRect(img, r, c)
		id := strconv.FormatInt(t.ID, 10)
		drawText(img, r.Min.X+3, r.Min.Y-14, id, white)
		if o.Speed >= 10 && t.TimeSinceUpdate == 0 {
			drawText(img, r.Min.X+3+8*(len(id)+1), r.Min.Y-14, strconv.Itoa(int(o.Speed))+"PX/S", c)
		}
		if t.State == track.Confirmed && t.TimeSinceUpdate <= 2 {
			drawPose(img, t)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 75}); err != nil {
		return nil
	}
	return buf.Bytes()
}

var (
	skeletonEdges = [][2]int{{5, 7}, {7, 9}, {6, 8}, {8, 10}, {5, 6}, {5, 11}, {6, 12}, {11, 12}, {11, 13}, {13, 15}, {12, 14}, {14, 16}}
	alertColor    = color.RGBA{230, 40, 30, 255}
	headColor     = color.RGBA{255, 160, 0, 255}
	handColor     = color.RGBA{190, 255, 0, 255}
	boneColor     = color.RGBA{255, 255, 255, 255}
)

func visible(p []detect.Keypoint, i int, min float64) bool { return i < len(p) && p[i].V >= min }

func drawPose(img *image.RGBA, t track.Track) {
	p := t.Points
	if len(p) < 17 {
		return
	}
	for _, e := range skeletonEdges {
		if visible(p, e[0], 0.4) && visible(p, e[1], 0.4) {
			drawLine(img, int(p[e[0]].X), int(p[e[0]].Y), int(p[e[1]].X), int(p[e[1]].Y), boneColor)
		}
	}
	minSide := max(t.Box.H*0.12, 14)
	x0, y0, x1, y1, n := 1e9, 1e9, -1e9, -1e9, 0
	for i := 0; i < 5; i++ {
		if visible(p, i, 0.4) {
			x0, y0, x1, y1, n = min(x0, p[i].X), min(y0, p[i].Y), max(x1, p[i].X), max(y1, p[i].Y), n+1
		}
	}
	if n > 0 {
		side := max((x1-x0)*1.8, (y1-y0)*1.8, minSide)
		cx, cy := (x0+x1)/2, (y0+y1)/2
		strokeRect(img, image.Rect(int(cx-side/2), int(cy-side/2), int(cx+side/2), int(cy+side/2)), headColor)
	}
	for _, h := range [][2]int{{9, 7}, {10, 8}} {
		if !visible(p, h[0], 0.3) {
			continue
		}
		cx, cy := p[h[0]].X, p[h[0]].Y
		if visible(p, h[1], 0.3) {
			cx, cy = cx+0.25*(cx-p[h[1]].X), cy+0.25*(cy-p[h[1]].Y)
		}
		half := minSide / 2
		strokeRect(img, image.Rect(int(cx-half), int(cy-half), int(cx+half), int(cy+half)), handColor)
	}
}
