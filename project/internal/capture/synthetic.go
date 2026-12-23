package capture

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strconv"
	"strings"
	"time"

	"lookout/internal/errs"
)

const synthW, synthH = 640, 480

type synthObj struct {
	class          string
	x0, y0, vx, vy float64
	w, h           float64
}

func reflect(p0, v, n, max float64) float64 {
	if max <= 0 {
		return 0
	}
	p := math.Mod(p0+v*n, 2*max)
	if p < 0 {
		p += 2 * max
	}
	if p > max {
		p = 2*max - p
	}
	return p
}

type SyntheticSource struct {
	id      string
	fps     float64
	max     int64
	n       int64
	objs    []synthObj
	next    time.Time
	started bool
	pose    bool
}

func NewSynthetic(id, opts string) (*SyntheticSource, error) {
	s := &SyntheticSource{id: id, fps: 15, objs: []synthObj{
		{"person", 40, 120, 5, 0, 50, 110},
		{"person", 560, 60, -4, 3, 50, 110},
		{"car", 20, 360, 6, 0, 110, 55},
	}}
	for _, kv := range strings.Split(opts, ",") {
		if kv == "" {
			continue
		}
		k, v, ok := strings.Cut(kv, "=")
		f, err := strconv.ParseFloat(v, 64)
		if !ok || err != nil || f < 0 {
			return nil, fmt.Errorf("synthetic: невірна опція %q: %w", kv, errs.ErrInvalidConfig)
		}
		switch k {
		case "fps":
			s.fps = f
		case "frames":
			s.max = int64(f)
		case "pose":
			s.pose = f != 0
		default:
			return nil, fmt.Errorf("synthetic: невідома опція %q: %w", k, errs.ErrInvalidConfig)
		}
	}
	return s, nil
}

func (s *SyntheticSource) ID() string { return s.id }

func (s *SyntheticSource) Close() error { return nil }

func (s *SyntheticSource) Next(ctx context.Context) (Frame, error) {
	if s.max > 0 && s.n >= s.max {
		return Frame{}, errs.ErrSourceClosed
	}
	if s.fps > 0 {
		step := time.Duration(float64(time.Second) / s.fps)
		if !s.started {
			s.started, s.next = true, time.Now()
		}
		if d := time.Until(s.next); d > 0 {
			t := time.NewTimer(d)
			select {
			case <-ctx.Done():
				t.Stop()
				return Frame{}, ctx.Err()
			case <-t.C:
			}
		}
		s.next = s.next.Add(step)
	} else if err := ctx.Err(); err != nil {
		return Frame{}, err
	}
	n := float64(s.n)
	img := image.NewRGBA(image.Rect(0, 0, synthW, synthH))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{30, 30, 34, 255}), image.Point{}, draw.Src)
	f := Frame{Seq: s.n, SourceID: s.id, Time: time.Now(), Img: img, Width: synthW, Height: synthH}
	if s.pose {
		f.Truth = poseScene(n, s.fps)
		for _, o := range f.Truth {
			drawPerson(img, o)
		}
		s.n++
		return f, nil
	}
	for _, o := range s.objs {
		t := Object{Class: o.class, W: o.w, H: o.h,
			X: reflect(o.x0, o.vx, n, synthW-o.w), Y: reflect(o.y0, o.vy, n, synthH-o.h)}
		col := color.RGBA{90, 120, 200, 255}
		if o.class == "car" {
			col = color.RGBA{200, 150, 80, 255}
		}
		draw.Draw(img, image.Rect(int(t.X), int(t.Y), int(t.X+t.W), int(t.Y+t.H)), image.NewUniform(col), image.Point{}, draw.Src)
		f.Truth = append(f.Truth, t)
	}
	s.n++
	return f, nil
}
