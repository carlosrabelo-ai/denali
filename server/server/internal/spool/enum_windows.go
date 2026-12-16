//go:build windows

package spool

import (
	"context"
	"fmt"
	"unsafe"

	"github.com/carlosrabelo/denali/server/server/internal/job"
	"golang.org/x/sys/windows"
)

const (
	jobInfoLevel2 = 2
	enumPageSize  = 100
	maxListed     = 1000
)

// Jobs lists queued print jobs in batches of 100 up to 1000 entries.
func (p *Printer) Jobs(ctx context.Context) ([]job.Job, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.handle == 0 {
		return nil, fmt.Errorf("printer %s is closed", p.name)
	}

	var all []job.Job
	first := uint32(0)
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		batch, err := p.enumPageLocked(first, enumPageSize)
		if err != nil {
			return nil, err
		}
		all = append(all, batch...)
		if len(all) >= maxListed {
			return nil, fmt.Errorf("queue %s has more than %d jobs", p.name, maxListed)
		}
		if len(batch) < enumPageSize {
			break
		}
		first += uint32(len(batch))
	}
	return all, nil
}

func (p *Printer) enumPageLocked(first, count uint32) ([]job.Job, error) {
	var needed, returned uint32
	r1, _, callErr := procEnumJobsW.Call(
		uintptr(p.handle),
		uintptr(first),
		uintptr(count),
		jobInfoLevel2,
		0,
		0,
		uintptr(unsafe.Pointer(&needed)),
		uintptr(unsafe.Pointer(&returned)),
	)
	if r1 != 0 {
		return nil, nil
	}
	if callErr != windows.ERROR_INSUFFICIENT_BUFFER {
		return nil, fmt.Errorf("enum jobs on %s: %w", p.name, lastErr(callErr))
	}
	if needed == 0 {
		return nil, nil
	}

	buf := make([]byte, needed)
	r1, _, callErr = procEnumJobsW.Call(
		uintptr(p.handle),
		uintptr(first),
		uintptr(count),
		jobInfoLevel2,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(needed),
		uintptr(unsafe.Pointer(&needed)),
		uintptr(unsafe.Pointer(&returned)),
	)
	if r1 == 0 {
		return nil, fmt.Errorf("enum jobs on %s: %w", p.name, lastErr(callErr))
	}
	if returned == 0 {
		return nil, nil
	}

	step := unsafe.Sizeof(jobInfo2{})
	if uint64(returned)*uint64(step) > uint64(len(buf)) {
		return nil, fmt.Errorf("enum jobs on %s: short buffer", p.name)
	}

	out := make([]job.Job, 0, returned)
	for i := uint32(0); i < returned; i++ {
		info := (*jobInfo2)(unsafe.Pointer(&buf[uintptr(i)*step]))
		printer := windows.UTF16PtrToString(info.PrinterName)
		if printer == "" {
			printer = p.name
		}
		out = append(out, job.Job{
			ID:           info.JobID,
			Printer:      printer,
			User:         windows.UTF16PtrToString(info.UserName),
			Machine:      windows.UTF16PtrToString(info.MachineName),
			Document:     windows.UTF16PtrToString(info.Document),
			TotalPages:   info.TotalPages,
			PagesPrinted: info.PagesPrinted,
			Status:       info.Status,
		})
	}
	return out, nil
}
