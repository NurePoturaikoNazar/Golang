package detect

import (
	"bytes"
	"context"
	"errors"
	"image"
	"math"
	"testing"

	"lookout/internal/capture"
	"lookout/internal/errs"
)

func TestOverride(t *testing.T) {
	var d Detector = &MockDetector{Fn: func(capture.Frame) []Detection { return []Detection{{Class: "person", Conf: 1, Box: Box{0, 0, 1, 1}}} }}
	got, _ := d.Detect(context.Background(), capture.Frame{})
	if len(got) != 1 {
		t.Fatal("викликано BaseDetector.Detect замість перевизначеного")
	}
	var b Detector = &BaseDetector{}
	if got, _ := b.Detect(context.Background(), capture.Frame{}); len(got) != 0 {
		t.Fatal("базовий Detect має повертати порожньо")
	}
}

func TestMockPanicAndErr(t *testing.T) {
	m := &MockDetector{PanicOn: map[int64]bool{3: true}, ErrOn: map[int64]bool{2: true}}
	if _, err := m.Detect(context.Background(), capture.Frame{Seq: 2}); err == nil {
		t.Fatal("очікувалась помилка")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("очікувалась паніка")
		}
	}()
	_, _ = m.Detect(context.Background(), capture.Frame{Seq: 3})
}

func TestFilter(t *testing.T) {
	if _, err := NewFilter([]string{"dragon"}, 0.5, 0.5); !errors.Is(err, errs.ErrInvalidConfig) {
		t.Fatalf("невідомий клас: %v", err)
	}
	f, _ := NewFilter([]string{"person"}, 0.5, 0.45)
	got := f.Apply([]Detection{{Class: "person", Conf: 0.9}, {Class: "car", Conf: 0.9}, {Class: "person", Conf: 0.2}})
	if len(got) != 1 {
		t.Fatalf("фільтр: %v", got)
	}
}

func TestIoU(t *testing.T) {
	if v := IoU(Box{0, 0, 10, 10}, Box{0, 0, 10, 10}); math.Abs(v-1) > 1e-9 {
		t.Fatal(v)
	}
	if IoU(Box{0, 0, 10, 10}, Box{20, 20, 5, 5}) != 0 {
		t.Fatal("без перетину")
	}
}

func TestDecodeYOLO(t *testing.T) {
	const n, nc = 3, 80
	out := make([]float32, (4+nc)*n)

	set := func(i int, cx, cy, w, h float32, cls int, s float32) {
		out[i], out[n+i], out[2*n+i], out[3*n+i], out[(4+cls)*n+i] = cx, cy, w, h, s
	}
	set(0, 250, 315, 100, 150, 0, 0.9)
	set(1, 252, 316, 100, 150, 0, 0.8)
	set(2, 100, 100, 20, 20, 2, 0.1)
	lb := letterbox{scale: 0.5, padX: 0, padY: 140, srcW: 1280, srcH: 720}
	got := decodeYOLO(out, n, nc, lb, Filter{Conf: 0.5})
	if len(got) != 1 || got[0].Class != "person" {
		t.Fatalf("очікувався 1 person: %+v", got)
	}
	b := got[0].Box
	if math.Abs(b.X-400) > 1 || math.Abs(b.Y-200) > 1 || math.Abs(b.W-200) > 1 || math.Abs(b.H-300) > 1 {
		t.Fatalf("координати кадру: %+v", b)
	}
	if got := decodeYOLO(out, n, nc, lb, Filter{Conf: 0.5, Classes: map[string]bool{"car": true}}); len(got) != 0 {
		t.Fatal("фільтр класів")
	}
}

func TestPrepareLetterbox(t *testing.T) {
	img, lb := prepare(image.NewRGBA(image.Rect(0, 0, 0, 0)), DefaultSize)
	if img == nil || lb.scale != 1 {
		t.Fatal("nil-зображення")
	}
}

func TestYOLOModelMissing(t *testing.T) {
	_, err := NewYOLODetector("nope/model.onnx", "cpu", DefaultSize, Filter{})
	if !errors.Is(err, errs.ErrModelNotLoaded) {
		t.Fatalf("очікувався ErrModelNotLoaded: %v", err)
	}
}

func TestDecodePose(t *testing.T) {
	const n = 2
	out := make([]float32, poseChannels*n)
	set := func(ch, i int, v float32) { out[ch*n+i] = v }
	set(0, 0, 320)
	set(1, 0, 320)
	set(2, 0, 100)
	set(3, 0, 200)
	set(4, 0, 0.9)
	set(5+3*9, 0, 300)
	set(6+3*9, 0, 400)
	set(7+3*9, 0, 0.8)
	set(4, 1, 0.1)
	lb := letterbox{scale: 0.5, padX: 0, padY: 80, srcW: 1280, srcH: 960}
	dets := decodePose(out, n, lb, Filter{Conf: 0.25, NMS: 0.45})
	if len(dets) != 1 {
		t.Fatalf("очікувалась 1 детекція, отримано %d", len(dets))
	}
	d := dets[0]
	if d.Class != "person" || len(d.Points) != poseKeypoints {
		t.Fatalf("клас %q, точок %d", d.Class, len(d.Points))
	}
	wrist := d.Points[9]
	if wrist.X != 600 || wrist.Y != 640 || wrist.V < 0.79 {
		t.Fatalf("зап'ястя %+v, очікувалось (600,640)", wrist)
	}
	if decodePose(out, n, lb, Filter{Conf: 0.25, Classes: map[string]bool{"car": true}}) != nil {
		t.Fatal("фільтр класів має відкидати person")
	}
}

func TestPrepareFastPathMatchesGeneric(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 97, 61))
	for i := range src.Pix {
		src.Pix[i] = byte(i*7 + i/13)
		if i%4 == 3 {
			src.Pix[i] = 255
		}
	}
	sub := src.SubImage(image.Rect(5, 3, 90, 50)).(*image.RGBA)
	fast, lbf := prepare(sub, 64)
	slow, lbs := prepare(struct{ image.Image }{sub}, 64)
	if lbf != lbs || !bytes.Equal(fast.Pix, slow.Pix) {
		t.Fatal("швидка гілка prepare дає інший результат")
	}
}
