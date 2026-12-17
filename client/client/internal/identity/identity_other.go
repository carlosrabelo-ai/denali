//go:build !windows

package identity

import (
	"errors"
	"os/user"
	"strings"
)

func current() (string, error) {
	who, err := user.Current()
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(who.Username)
	if name == "" {
		return "", errors.New("no session user")
	}
	return name, nil
}

func joined() bool {
	return false
}
