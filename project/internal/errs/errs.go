package errs

import (
	"errors"
	"fmt"
)

var (
	ErrSourceClosed      = errors.New("джерело закрито")
	ErrModelNotLoaded    = errors.New("модель не завантажено")
	ErrInvalidRule       = errors.New("невалідне правило")
	ErrInvalidConfig     = errors.New("невалідна конфігурація")
	ErrSourceUnavailable = errors.New("джерело недоступне")
)

type DetectError struct {
	Seq      int64
	SourceID string
	Err      error
}

func (e *DetectError) Error() string {
	return fmt.Sprintf("детекція кадру %d джерела %q: %v", e.Seq, e.SourceID, e.Err)
}

func (e *DetectError) Unwrap() error { return e.Err }
