package spool

import (
	"testing"
	"unsafe"
)

func TestJobInfo2MatchesWin32(t *testing.T) {
	if !layoutOK() {
		var info jobInfo2
		t.Fatalf(
			"unexpected jobInfo2 layout (ptr=%d): size=%d PrinterName=%d Status=%d Submitted=%d PagesPrinted=%d",
			unsafe.Sizeof(uintptr(0)),
			unsafe.Sizeof(info),
			unsafe.Offsetof(info.PrinterName),
			unsafe.Offsetof(info.Status),
			unsafe.Offsetof(info.Submitted),
			unsafe.Offsetof(info.PagesPrinted),
		)
	}
}
