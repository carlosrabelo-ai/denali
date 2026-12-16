//go:build windows

package printers

// System returns the Windows Win32 print spooler catalog.
func System() Catalog {
	return Windows{}
}
