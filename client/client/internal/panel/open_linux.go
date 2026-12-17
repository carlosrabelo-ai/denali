//go:build linux

package panel

import (
	"errors"
	"os/exec"
	"strings"
)

func openURL(addr string) error {
	target := strings.TrimSpace(addr)
	if target == "" {
		return errors.New("empty URL")
	}
	return exec.Command("xdg-open", target).Start()
}
