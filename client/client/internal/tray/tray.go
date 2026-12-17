// Package tray integrates the client into the desktop notification area.
package tray

import (
	"context"
	"strings"
)

// Menu configures dynamic tray labels and action callbacks.
type Menu struct {
	OpenLabel  func() string
	ExtraLabel func() string
	QuitLabel  string
	OnOpen     func()
	OnExtra    func()
	OnQuit     func()
	Bind       func(update func())
}

// Run registers the desktop tray icon and blocks until ctx is canceled.
func Run(ctx context.Context, menu Menu) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return run(ctx, menu)
}

func openText(menu Menu) string {
	if menu.OpenLabel != nil {
		if text := strings.TrimSpace(menu.OpenLabel()); text != "" {
			return text
		}
	}
	return "Open"
}

func extraText(menu Menu) string {
	if menu.ExtraLabel != nil {
		return strings.TrimSpace(menu.ExtraLabel())
	}
	return ""
}

func quitText(menu Menu) string {
	if text := strings.TrimSpace(menu.QuitLabel); text != "" {
		return text
	}
	return "Quit"
}
