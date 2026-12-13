package detectortest

import (
	"context"
	"testing"

	"lookout/internal/capture"
	"lookout/internal/detect"
)

func Run(t *testing.T, d detect.Detector) {
	t.Helper()
	ctx := context.Background()
	t.Run("порожній кадр не панікує", func(t *testing.T) {
		if _, err := d.Detect(ctx, capture.Frame{}); err != nil {
			t.Fatalf("очікувалось без помилки, отримано %v", err)
		}
	})
	t.Run("скасований контекст", func(t *testing.T) {
		c, cancel := context.WithCancel(ctx)
		cancel()
		_, _ = d.Detect(c, capture.Frame{})
	})
	t.Run("Close ідемпотентний", func(t *testing.T) {
		if err := d.Close(); err != nil {
			t.Fatalf("перший Close: %v", err)
		}
		if err := d.Close(); err != nil {
			t.Fatalf("повторний Close: %v", err)
		}
	})
}
