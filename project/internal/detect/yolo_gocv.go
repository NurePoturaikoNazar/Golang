//go:build gocv

package detect

import (
	"fmt"
	"image"
	"runtime"

	"gocv.io/x/gocv"

	"lookout/internal/errs"
)

func SetThreads(workers int) { gocv.SetNumThreads(max(1, runtime.NumCPU()/(2*max(1, workers)))) }

type gocvEngine struct{ net gocv.Net }

func newEngine(path, device string) (engine, error) {
	net := gocv.ReadNetFromONNX(path)
	if net.Empty() {
		return nil, errs.ErrModelNotLoaded
	}
	switch device {
	case "", "cpu":
		net.SetPreferableBackend(gocv.NetBackendDefault)
		net.SetPreferableTarget(gocv.NetTargetCPU)
	case "opencl":
		net.SetPreferableBackend(gocv.NetBackendOpenCV)
		net.SetPreferableTarget(gocv.NetTargetFP32)
	case "opencl16":
		net.SetPreferableBackend(gocv.NetBackendOpenCV)
		net.SetPreferableTarget(gocv.NetTargetFP16)
	default:
		net.Close()
		return nil, fmt.Errorf("невідомий пристрій %q (cpu|opencl|opencl16): %w", device, errs.ErrInvalidConfig)
	}
	return &gocvEngine{net: net}, nil
}

func (e *gocvEngine) run(img *image.RGBA) ([]float32, int, int, error) {
	mat, err := gocv.ImageToMatRGB(img)
	if err != nil {
		return nil, 0, 0, err
	}
	defer mat.Close()
	blob := gocv.BlobFromImage(mat, 1.0/255.0, image.Pt(img.Bounds().Dx(), img.Bounds().Dy()), gocv.NewScalar(0, 0, 0, 0), true, false)
	defer blob.Close()
	e.net.SetInput(blob, "")
	out := e.net.Forward("")
	defer out.Close()
	sz := out.Size()
	if len(sz) != 3 {
		return nil, 0, 0, fmt.Errorf("неочікувана форма виходу %v", sz)
	}
	data, err := out.DataPtrFloat32()
	if err != nil {
		return nil, 0, 0, err
	}

	cp := make([]float32, len(data))
	copy(cp, data)
	return cp, sz[2], sz[1] - 4, nil
}

func (e *gocvEngine) close() error { return e.net.Close() }
