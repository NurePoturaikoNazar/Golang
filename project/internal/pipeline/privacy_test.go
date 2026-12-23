package pipeline

import (
	"context"
	"image"
	"image/color"
	"testing"

	"lookout/internal/capture"
	"lookout/internal/detect"
)

func noise() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 200, 200))
	for y := range 200 {
		for x := range 200 {
			img.SetRGBA(x, y, color.RGBA{uint8(x*37 + y*91), uint8(x * y), uint8(x ^ y), 255})
		}
	}
	return img
}

func TestHideHeadsOnlyTouchesHead(t *testing.T) {
	b := detect.Box{X: 60, Y: 40, W: 60, H: 140}
	face := make([]detect.Keypoint, 17)
	for i := range 5 {
		face[i] = detect.Keypoint{X: 90 + float64(i), Y: 60, V: 0.9}
	}
	for name, pts := range map[string][]detect.Keypoint{"точки": face, "без точок": nil, "голови не видно": make([]detect.Keypoint, 17)} {
		orig, img := noise(), noise()
		hideHeads(img, []detect.Detection{{Class: "person", Box: b, Points: pts}, {Class: "car", Box: detect.Box{X: 130, Y: 130, W: 60, H: 60}}}, nil)
		area := headArea(b, pts)
		if !image.Pt(92, 60).In(area) {
			t.Fatalf("%s: голова поза областю %v", name, area)
		}
		changed := 0
		for y := range 200 {
			for x := range 200 {
				if img.RGBAAt(x, y) == orig.RGBAAt(x, y) {
					continue
				}
				if changed++; !image.Pt(x, y).In(area) {
					t.Fatalf("%s: змінено піксель %d,%d поза %v", name, x, y, area)
				}
			}
		}
		if changed < area.Dx()*area.Dy()*9/10 {
			t.Fatalf("%s: змінено лише %d пікселів", name, changed)
		}
	}
}

func TestPixelateOutsideFrame(t *testing.T) {
	img := noise()
	pixelate(img, image.Rect(-50, -50, 20, 20))
	pixelate(img, image.Rect(500, 500, 600, 600))
}

func TestDemoFacesAreHidden(t *testing.T) {
	src, err := capture.NewSynthetic("s", "fps=0,pose=1,frames=390")
	if err != nil {
		t.Fatal(err)
	}
	det := &detect.MockDetector{}
	for {
		f, err := src.Next(context.Background())
		if err != nil {
			return
		}
		dets, _ := det.Detect(context.Background(), f)
		for _, d := range dets {
			area := headArea(d.Box, d.Points)
			for _, p := range d.Points[:5] {
				if !image.Pt(int(p.X), int(p.Y)).In(area) {
					t.Fatalf("кадр %d: точка %v поза %v", f.Seq, p, area)
				}
			}
		}
	}
}
