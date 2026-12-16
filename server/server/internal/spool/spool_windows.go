//go:build windows

package spool

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"unsafe"

	"github.com/carlosrabelo/denali/server/server/internal/job"
	"golang.org/x/sys/windows"
)

var (
	winspool         = windows.NewLazySystemDLL("winspool.drv")
	procOpenPrinterW = winspool.NewProc("OpenPrinterW")
	procClosePrinter = winspool.NewProc("ClosePrinter")
	procEnumJobsW    = winspool.NewProc("EnumJobsW")
	procSetJobW      = winspool.NewProc("SetJobW")
)

// Printer accesses one Windows print spooler queue via winspool.drv.
type Printer struct {
	mu     sync.Mutex
	name   string
	handle windows.Handle
}

var _ Queue = (*Printer)(nil)

// Open validates layout compatibility and opens the named Windows printer queue.
func Open(name string) (Queue, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return nil, errors.New("printer name is empty")
	}
	if !layoutOK() {
		return nil, errors.New("unexpected JOB_INFO_2W layout")
	}

	ptr, err := windows.UTF16PtrFromString(trimmed)
	if err != nil {
		return nil, err
	}

	var handle windows.Handle
	r1, _, callErr := procOpenPrinterW.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(unsafe.Pointer(&handle)),
		0,
	)
	if r1 == 0 {
		return nil, fmt.Errorf("open printer %s: %w", trimmed, lastErr(callErr))
	}
	return &Printer{name: trimmed, handle: handle}, nil
}

// Close releases the underlying Win32 printer handle once.
func (p *Printer) Close() error {
	p.mu.Lock()
	h := p.handle
	p.handle = 0
	p.mu.Unlock()

	if h == 0 {
		return nil
	}
	r1, _, callErr := procClosePrinter.Call(uintptr(h))
	if r1 == 0 {
		return fmt.Errorf("close printer %s: %w", p.name, lastErr(callErr))
	}
	return nil
}

// Pause holds job id on the Windows print queue.
func (p *Printer) Pause(ctx context.Context, id uint32) error {
	return p.setJob(ctx, id, job.ControlPause)
}

// Resume releases job id from hold on the Windows print queue.
func (p *Printer) Resume(ctx context.Context, id uint32) error {
	return p.setJob(ctx, id, job.ControlResume)
}

// Delete removes job id from the Windows print queue.
func (p *Printer) Delete(ctx context.Context, id uint32) error {
	return p.setJob(ctx, id, job.ControlDelete)
}

func (p *Printer) setJob(ctx context.Context, id, command uint32) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.handle == 0 {
		return fmt.Errorf("printer %s is closed", p.name)
	}
	r1, _, callErr := procSetJobW.Call(
		uintptr(p.handle),
		uintptr(id),
		0,
		0,
		uintptr(command),
	)
	if r1 == 0 {
		return fmt.Errorf("set job %d on %s: %w", id, p.name, lastErr(callErr))
	}
	return nil
}

func lastErr(err error) error {
	if err != nil && err != windows.Errno(0) {
		return err
	}
	return errors.New("win32 call failed")
}
