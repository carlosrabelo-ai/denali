//go:build !linux && !windows

package tray

import (
	"context"
	"errors"
)

func run(context.Context, Menu) error {
	return errors.New("the tray is available on Windows and Linux")
}
