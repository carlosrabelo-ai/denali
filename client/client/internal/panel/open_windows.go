//go:build windows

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
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", target).Start()
}
