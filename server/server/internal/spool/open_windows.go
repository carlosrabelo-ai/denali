//go:build windows

package spool

import "errors"

// Open opens a Windows spooler queue by name.
func Open(name string) (Queue, error) {
	return nil, errors.New("Windows spooler unavailable")
}
