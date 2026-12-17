//go:build windows

package panel

import "golang.org/x/sys/windows"

var (
	kernel32        = windows.NewLazySystemDLL("kernel32.dll")
	procFreeConsole = kernel32.NewProc("FreeConsole")
)

func detachConsole() {
	_, _, _ = procFreeConsole.Call()
}
