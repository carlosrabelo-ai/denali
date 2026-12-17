//go:build !linux && !windows

package form

import "errors"

var errUnsupported = errors.New("native dialogs are not supported on this platform")

func show(Fields) (Values, bool, error) {
	return Values{}, false, errUnsupported
}

func showStatus(Status) (string, error) {
	return "", errUnsupported
}

func alert(string, string) error {
	return errUnsupported
}

func notice(string, string, string) error {
	return errUnsupported
}
