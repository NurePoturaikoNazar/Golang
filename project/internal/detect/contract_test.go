package detect_test

import (
	"testing"

	"lookout/internal/detect"
	"lookout/internal/detect/detectortest"
)

func TestMockContract(t *testing.T) { detectortest.Run(t, &detect.MockDetector{}) }
