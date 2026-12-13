//go:build gocv

package capture

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"gocv.io/x/gocv"

	"lookout/internal/errs"
)

func init() { realOpener = openGocv }

type gocvSource struct {
	id, spec string
	dev      int
	kind     string
	vc       *gocv.VideoCapture
	mat      gocv.Mat
	fps      float64
	next     time.Time
}

func openGocv(spec, id string) (Source, error) {
	s := &gocvSource{id: id, spec: spec}
	switch {
	case strings.HasPrefix(spec, "cam:"):
		n, err := strconv.Atoi(strings.TrimPrefix(spec, "cam:"))
		if err != nil || n < 0 {
			return nil, fmt.Errorf("камера %q: очікується cam:<індекс>: %w", spec, errs.ErrInvalidConfig)
		}
		s.kind, s.dev = "cam", n
	case strings.Contains(spec, "://"):
		s.kind = "net"
	default:
		if _, err := os.Stat(spec); err != nil {
			return nil, fmt.Errorf("відеофайл %q: %w", spec, errs.ErrInvalidConfig)
		}
		s.kind = "file"
	}
	if s.kind == "cam" {
		if err := probeInChild(s.dev); err != nil {
			return nil, fmt.Errorf("камера %q: %w: %v", spec, errs.ErrSourceUnavailable, err)
		}
	}
	s.mat = gocv.NewMat()
	if err := s.open(); err != nil {
		s.mat.Close()
		return nil, err
	}
	return s, nil
}

func (s *gocvSource) open() error {
	var arg any = s.spec
	if s.kind == "cam" {
		arg = s.dev
	}
	vc, err := gocv.OpenVideoCapture(arg)
	if err != nil {
		return fmt.Errorf("не вдалося відкрити %q: %w: %v", s.spec, errs.ErrSourceUnavailable, err)
	}
	s.vc = vc
	if s.fps = vc.Get(gocv.VideoCaptureFPS); s.fps <= 0 || s.fps > 240 {
		s.fps = 25
	}
	return nil
}

func (s *gocvSource) ID() string { return s.id }

func (s *gocvSource) Close() error {
	if s.vc != nil {
		s.vc.Close()
		s.vc = nil
	}
	return s.mat.Close()
}

func (s *gocvSource) Next(ctx context.Context) (Frame, error) {
	if err := ctx.Err(); err != nil {
		return Frame{}, err
	}
	if s.vc == nil {
		if err := s.open(); err != nil {
			return Frame{}, err
		}
	}
	if s.kind == "file" {
		step := time.Duration(float64(time.Second) / s.fps)
		if s.next.IsZero() {
			s.next = time.Now()
		}
		if d := time.Until(s.next); d > 0 {
			select {
			case <-time.After(d):
			case <-ctx.Done():
				return Frame{}, ctx.Err()
			}
		}
		s.next = s.next.Add(step)
	}
	if !s.vc.Read(&s.mat) || s.mat.Empty() {
		if s.kind == "file" {
			return Frame{}, errs.ErrSourceClosed
		}
		s.vc.Close()
		s.vc = nil
		return Frame{}, fmt.Errorf("збій читання з %q", s.spec)
	}
	img, err := s.mat.ToImage()
	if err != nil {
		return Frame{}, err
	}
	b := img.Bounds()
	return Frame{SourceID: s.id, Time: time.Now(), Img: img, Width: b.Dx(), Height: b.Dy()}, nil
}

func probeInChild(dev int) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, exe, "probe-cam", strconv.Itoa(dev)).CombinedOutput()
	if err != nil {
		first, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
		return fmt.Errorf("перевірка пристрою завершилась помилкою (%v): %s", err, first)
	}
	return nil
}

func ProbeCamera(dev int) error {
	vc, err := gocv.OpenVideoCapture(dev)
	if err != nil {
		return err
	}
	defer vc.Close()
	m := gocv.NewMat()
	defer m.Close()
	if !vc.Read(&m) || m.Empty() {
		return errors.New("камера не віддає кадрів")
	}
	return nil
}
