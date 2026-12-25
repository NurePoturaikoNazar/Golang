//go:build !gocv

package detect

import (
	"fmt"

	"lookout/internal/errs"
)

func SetThreads(int) {}

func newEngine(string, string) (engine, error) {
	return nil, fmt.Errorf("збірку виконано без тегу gocv (go build -tags gocv): %w", errs.ErrModelNotLoaded)
}
