//go:build windows

package printers

// System returns the placeholder host printer catalog on Windows until the
// native Win32 catalog backend is attached.
func System() Catalog {
	return NewMemory(nil)
}
