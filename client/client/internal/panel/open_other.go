//go:build !linux && !windows

package panel

import "errors"

func openURL(string) error {
	return errors.New("opening browser URLs is not supported on this platform")
}
