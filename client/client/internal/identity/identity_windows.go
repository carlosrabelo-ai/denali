//go:build windows

package identity

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func current() (string, error) {
	size := uint32(128)
	for {
		buf := make([]uint16, size)
		n := size
		err := windows.GetUserNameEx(windows.NameSamCompatible, &buf[0], &n)
		if err == nil {
			name := strings.TrimSpace(windows.UTF16ToString(buf[:n]))
			if name == "" {
				return "", errors.New("Windows user is empty")
			}
			return name, nil
		}
		if errors.Is(err, windows.ERROR_MORE_DATA) && n > size {
			size = n
			continue
		}
		return "", fmt.Errorf("Windows user: %w", err)
	}
}

func joined() bool {
	var name *uint16
	var status uint32
	err := windows.NetGetJoinInformation(nil, &name, &status)
	if name != nil {
		defer windows.NetApiBufferFree((*byte)(unsafe.Pointer(name)))
	}
	if err != nil {
		return false
	}
	return status == windows.NetSetupDomainName
}
