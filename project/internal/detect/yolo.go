package detect

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"os"

	"lookout/internal/capture"
	"lookout/internal/errs"
)

const DefaultSize = 640

type letterbox struct {
	scale      float64
	padX, padY float64
	srcW, srcH int
}

func prepare(img image.Image, modelSize int) (*image.RGBA, letterbox) {
	b := img.Bounds()
	lb := letterbox{srcW: b.Dx(), srcH: b.Dy()}
	out := image.NewRGBA(image.Rect(0, 0, modelSize, modelSize))
	grey := color.RGBA{114, 114, 114, 255}
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = grey.R, grey.G, grey.B, 255
	}
	if lb.srcW == 0 || lb.srcH == 0 {
		lb.scale = 1
		return out, lb
	}
	lb.scale = min(float64(modelSize)/float64(lb.srcW), float64(modelSize)/float64(lb.srcH))
	nw, nh := int(float64(lb.srcW)*lb.scale), int(float64(lb.srcH)*lb.scale)
	lb.padX, lb.padY = float64(modelSize-nw)/2, float64(modelSize-nh)/2
	ox, oy := int(lb.padX), int(lb.padY)
	if src, ok := img.(*image.RGBA); ok {
		xs := make([]int, nw)
		for x := range xs {
			xs[x] = min(int(float64(x)/lb.scale), lb.srcW-1) * 4
		}
		for y := 0; y < nh; y++ {
			from := src.Pix[src.PixOffset(b.Min.X, b.Min.Y+min(int(float64(y)/lb.scale), lb.srcH-1)):]
			to := out.Pix[out.PixOffset(ox, oy+y):]
			for x, i := range xs {
				copy(to[x*4:x*4+4], from[i:i+4])
			}
		}
		return out, lb
	}
	for y := 0; y < nh; y++ {
		sy := b.Min.Y + min(int(float64(y)/lb.scale), lb.srcH-1)
		for x := 0; x < nw; x++ {
			sx := b.Min.X + min(int(float64(x)/lb.scale), lb.srcW-1)
			out.Set(ox+x, oy+y, img.At(sx, sy))
		}
	}
	return out, lb
}

func decodeYOLO(out []float32, n, nc int, lb letterbox, f Filter) []Detection {
	conf, nmsThr := f.Conf, f.NMS
	if conf <= 0 {
		conf = 0.25
	}
	if nmsThr <= 0 {
		nmsThr = 0.45
	}
	if n <= 0 || nc <= 0 || len(out) < (4+nc)*n || nc > len(COCO) {
		return nil
	}
	var dets []Detection
	for i := 0; i < n; i++ {
		best, bi := float32(0), -1
		for c := 0; c < nc; c++ {
			if s := out[(4+c)*n+i]; s > best {
				best, bi = s, c
			}
		}
		if bi < 0 || float64(best) < conf {
			continue
		}
		cls := COCO[bi]
		if len(f.Classes) > 0 && !f.Classes[cls] {
			continue
		}
		cx, cy, w, h := float64(out[i]), float64(out[n+i]), float64(out[2*n+i]), float64(out[3*n+i])
		x1 := (cx - w/2 - lb.padX) / lb.scale
		y1 := (cy - h/2 - lb.padY) / lb.scale
		x2 := (cx + w/2 - lb.padX) / lb.scale
		y2 := (cy + h/2 - lb.padY) / lb.scale
		x1, y1 = max(x1, 0), max(y1, 0)
		x2, y2 = min(x2, float64(lb.srcW)), min(y2, float64(lb.srcH))
		if x2 <= x1 || y2 <= y1 {
			continue
		}
		dets = append(dets, Detection{Class: cls, Conf: float64(best), Box: Box{x1, y1, x2 - x1, y2 - y1}})
	}
	return nms(dets, nmsThr)
}

const (
	poseKeypoints = 17
	poseChannels  = 5 + poseKeypoints*3
)

func decodePose(out []float32, n int, lb letterbox, f Filter) []Detection {
	conf, nmsThr := f.Conf, f.NMS
	if conf <= 0 {
		conf = 0.25
	}
	if nmsThr <= 0 {
		nmsThr = 0.45
	}
	if len(f.Classes) > 0 && !f.Classes["person"] {
		return nil
	}
	if n <= 0 || len(out) < poseChannels*n {
		return nil
	}
	var dets []Detection
	for i := 0; i < n; i++ {
		score := float64(out[4*n+i])
		if score < conf {
			continue
		}
		cx, cy, w, h := float64(out[i]), float64(out[n+i]), float64(out[2*n+i]), float64(out[3*n+i])
		x1 := max((cx-w/2-lb.padX)/lb.scale, 0)
		y1 := max((cy-h/2-lb.padY)/lb.scale, 0)
		x2 := min((cx+w/2-lb.padX)/lb.scale, float64(lb.srcW))
		y2 := min((cy+h/2-lb.padY)/lb.scale, float64(lb.srcH))
		if x2 <= x1 || y2 <= y1 {
			continue
		}
		pts := make([]Keypoint, poseKeypoints)
		for k := range pts {
			pts[k] = Keypoint{
				X: (float64(out[(5+3*k)*n+i]) - lb.padX) / lb.scale,
				Y: (float64(out[(6+3*k)*n+i]) - lb.padY) / lb.scale,
				V: float64(out[(7+3*k)*n+i]),
			}
		}
		dets = append(dets, Detection{Class: "person", Conf: score, Box: Box{x1, y1, x2 - x1, y2 - y1}, Points: pts})
	}
	return nms(dets, nmsThr)
}

func nms(d []Detection, thr float64) []Detection {
	sortByConf(d)
	var keep []Detection
outer:
	for _, c := range d {
		for _, k := range keep {
			if k.Class == c.Class && IoU(k.Box, c.Box) > thr {
				continue outer
			}
		}
		keep = append(keep, c)
	}
	return keep
}

type engine interface {
	run(img *image.RGBA) (out []float32, n, nc int, err error)
	close() error
}

type YOLODetector struct {
	BaseDetector
	ModelPath string
	Size      int
	eng       engine
}

func NewYOLODetector(modelPath, device string, size int, f Filter) (*YOLODetector, error) {
	if _, err := os.Stat(modelPath); err != nil {
		return nil, fmt.Errorf("файл моделі %q: %w", modelPath, errs.ErrModelNotLoaded)
	}
	if size <= 0 || size%32 != 0 {
		return nil, fmt.Errorf("imgsz має бути кратним 32, отримано %d: %w", size, errs.ErrInvalidConfig)
	}
	eng, err := newEngine(modelPath, device)
	if err != nil {
		return nil, fmt.Errorf("модель %q: %w", modelPath, err)
	}
	y := &YOLODetector{ModelPath: modelPath, Size: size, eng: eng}
	y.Filter = f
	return y, nil
}

func (y *YOLODetector) Detect(ctx context.Context, f capture.Frame) ([]Detection, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if y.Closed() {
		return nil, fmt.Errorf("детектор закрито: %w", errs.ErrModelNotLoaded)
	}
	if f.Img == nil {
		return nil, nil
	}
	img, lb := prepare(f.Img, y.Size)
	out, n, nc, err := y.eng.run(img)
	if err != nil {
		return nil, err
	}
	if nc == poseChannels-4 {
		return decodePose(out, n, lb, y.Filter), nil
	}
	return decodeYOLO(out, n, nc, lb, y.Filter), nil
}

func (y *YOLODetector) Close() error {
	var err error
	if y.eng != nil && !y.Closed() {
		err = y.eng.close()
	}
	if e := y.BaseDetector.Close(); err == nil {
		err = e
	}
	return err
}
