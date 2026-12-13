//go:build !gocv

package capture

import "errors"

func ProbeCamera(dev int) error {
	return errors.New("збірка без тегу gocv не підтримує камери")
}
