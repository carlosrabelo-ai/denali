//go:build windows

package printers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"github.com/carlosrabelo/denali/server/server/internal/job"
	"golang.org/x/sys/windows"
)

const (
	printerEnumLocal  = 2
	printerInfoLevel2 = 2
	printerInfoLevel4 = 4
	attrShared        = 0x00000008
	attrLocal         = 0x00000040
	printerAllAccess  = 0x000F000C
	streamChunkSize   = 64 * 1024
)

var (
	winspool            = windows.NewLazySystemDLL("winspool.drv")
	procEnumPrintersW   = winspool.NewProc("EnumPrintersW")
	procOpenPrinterW    = winspool.NewProc("OpenPrinterW")
	procClosePrinter    = winspool.NewProc("ClosePrinter")
	procGetPrinterW     = winspool.NewProc("GetPrinterW")
	procSetPrinterW     = winspool.NewProc("SetPrinterW")
	procAddPrinterW     = winspool.NewProc("AddPrinterW")
	procReadPrinter     = winspool.NewProc("ReadPrinter")
	procStartDocPrinter = winspool.NewProc("StartDocPrinterW")
	procEndDocPrinter   = winspool.NewProc("EndDocPrinter")
	procWritePrinter    = winspool.NewProc("WritePrinter")
)

type printerDefaults struct {
	Datatype      *uint16
	DevMode       uintptr
	DesiredAccess uint32
}

type printerInfo4 struct {
	PrinterName *uint16
	ServerName  *uint16
	Attributes  uint32
}

type printerInfo2 struct {
	ServerName         *uint16
	PrinterName        *uint16
	ShareName          *uint16
	PortName           *uint16
	DriverName         *uint16
	Comment            *uint16
	Location           *uint16
	DevMode            uintptr
	SepFile            *uint16
	PrintProcessor     *uint16
	Datatype           *uint16
	Parameters         *uint16
	SecurityDescriptor uintptr
	Attributes         uint32
	Priority           uint32
	DefaultPriority    uint32
	StartTime          uint32
	UntilTime          uint32
	Status             uint32
	Jobs               uint32
	AveragePPM         uint32
}

type docInfo1 struct {
	DocName    *uint16
	OutputFile *uint16
	Datatype   *uint16
}

// Windows implements Catalog and Capturer via Win32 winspool.drv calls.
type Windows struct{}

var (
	_ Catalog  = Windows{}
	_ Capturer = Windows{}
)

// List returns installed local Windows printers with sharing status.
func (Windows) List(ctx context.Context) ([]Printer, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	buf, returned, err := enumPrinters(printerInfoLevel4)
	if err != nil {
		return nil, err
	}
	if returned == 0 {
		return nil, nil
	}

	step := unsafe.Sizeof(printerInfo4{})
	if uint64(returned)*uint64(step) > uint64(len(buf)) {
		return nil, errors.New("enum printers: short buffer")
	}

	out := make([]Printer, 0, returned)
	for i := uint32(0); i < returned; i++ {
		info := (*printerInfo4)(unsafe.Pointer(&buf[uintptr(i)*step]))
		out = append(out, Printer{
			Name:   windows.UTF16PtrToString(info.PrinterName),
			Shared: info.Attributes&attrShared != 0,
		})
	}
	return out, nil
}

// EnsureShared ensures the named virtual queue exists and is shared.
func (Windows) EnsureShared(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return errors.New("set the virtual queue name")
	}

	defs := printerDefaults{DesiredAccess: printerAllAccess}
	handle, err := openPrinter(trimmed, &defs)
	if err == nil {
		defer closePrinter(handle)
		return shareExistingPrinter(handle, trimmed)
	}

	driver, err := firstDriverName()
	if err != nil {
		return err
	}

	pName, err := windows.UTF16FromString(trimmed)
	if err != nil {
		return err
	}
	pPort, err := windows.UTF16FromString("NUL:")
	if err != nil {
		return err
	}
	pDriver, err := windows.UTF16FromString(driver)
	if err != nil {
		return err
	}
	pProc, err := windows.UTF16FromString("WinPrint")
	if err != nil {
		return err
	}
	pDatatype, err := windows.UTF16FromString("RAW")
	if err != nil {
		return err
	}

	info := printerInfo2{
		PrinterName:    &pName[0],
		ShareName:      &pName[0],
		PortName:       &pPort[0],
		DriverName:     &pDriver[0],
		PrintProcessor: &pProc[0],
		Datatype:       &pDatatype[0],
		Attributes:     attrShared | attrLocal,
	}

	r1, _, callErr := procAddPrinterW.Call(
		0,
		printerInfoLevel2,
		uintptr(unsafe.Pointer(&info)),
	)
	runtime.KeepAlive(pName)
	runtime.KeepAlive(pPort)
	runtime.KeepAlive(pDriver)
	runtime.KeepAlive(pProc)
	runtime.KeepAlive(pDatatype)

	if r1 == 0 {
		return fmt.Errorf("add printer %s: %w", trimmed, lastWinErr(callErr))
	}
	closePrinter(windows.Handle(r1))
	return nil
}

// Send streams RAW spool bytes from item on its virtual queue to dest.
func (Windows) Send(ctx context.Context, item job.Job, dest string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	trimmedDest := strings.TrimSpace(dest)
	if trimmedDest == "" {
		return errors.New("real printer is not configured")
	}
	trimmedSrc := strings.TrimSpace(item.Printer)
	if trimmedSrc == "" {
		return errors.New("job has no source queue")
	}

	jobSpec := fmt.Sprintf("%s, Job %d", trimmedSrc, item.ID)
	srcHandle, err := openPrinter(jobSpec, nil)
	if err != nil {
		return fmt.Errorf("open job: %w", err)
	}
	defer closePrinter(srcHandle)

	destHandle, err := openPrinter(trimmedDest, nil)
	if err != nil {
		return fmt.Errorf("open destination: %w", err)
	}
	defer closePrinter(destHandle)

	docName, err := windows.UTF16FromString(item.Document)
	if err != nil {
		return err
	}
	datatype, err := windows.UTF16FromString("RAW")
	if err != nil {
		return err
	}
	doc := docInfo1{
		DocName:  &docName[0],
		Datatype: &datatype[0],
	}

	r1, _, callErr := procStartDocPrinter.Call(
		uintptr(destHandle),
		1,
		uintptr(unsafe.Pointer(&doc)),
	)
	runtime.KeepAlive(docName)
	runtime.KeepAlive(datatype)
	if r1 == 0 {
		return fmt.Errorf("start destination document: %w", lastWinErr(callErr))
	}
	defer procEndDocPrinter.Call(uintptr(destHandle))

	buf := make([]byte, streamChunkSize)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		var read uint32
		okRead, _, readErr := procReadPrinter.Call(
			uintptr(srcHandle),
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(len(buf)),
			uintptr(unsafe.Pointer(&read)),
		)
		if okRead == 0 {
			return fmt.Errorf("read job: %w", lastWinErr(readErr))
		}
		if read == 0 {
			return nil
		}

		chunk := buf[:read]
		for len(chunk) > 0 {
			var written uint32
			okWrite, _, writeErr := procWritePrinter.Call(
				uintptr(destHandle),
				uintptr(unsafe.Pointer(&chunk[0])),
				uintptr(len(chunk)),
				uintptr(unsafe.Pointer(&written)),
			)
			if okWrite == 0 {
				return fmt.Errorf("write destination: %w", lastWinErr(writeErr))
			}
			if written == 0 {
				return errors.New("write destination: wrote zero bytes")
			}
			chunk = chunk[written:]
		}
	}
}

// Capture reads RAW spool bytes for item without removing the job.
func (Windows) Capture(ctx context.Context, item job.Job) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	trimmedSrc := strings.TrimSpace(item.Printer)
	if trimmedSrc == "" {
		return nil, errors.New("job has no source queue")
	}

	jobSpec := fmt.Sprintf("%s, Job %d", trimmedSrc, item.ID)
	srcHandle, err := openPrinter(jobSpec, nil)
	if err != nil {
		return nil, fmt.Errorf("open job: %w", err)
	}
	defer closePrinter(srcHandle)

	var out bytes.Buffer
	buf := make([]byte, streamChunkSize)
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var read uint32
		okRead, _, readErr := procReadPrinter.Call(
			uintptr(srcHandle),
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(len(buf)),
			uintptr(unsafe.Pointer(&read)),
		)
		if okRead == 0 {
			return nil, fmt.Errorf("read job: %w", lastWinErr(readErr))
		}
		if read == 0 {
			return out.Bytes(), nil
		}
		_, _ = out.Write(buf[:read])
	}
}

func openPrinter(name string, defs *printerDefaults) (windows.Handle, error) {
	ptr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	var handle windows.Handle
	r1, _, callErr := procOpenPrinterW.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(unsafe.Pointer(&handle)),
		uintptr(unsafe.Pointer(defs)),
	)
	runtime.KeepAlive(ptr)
	if r1 == 0 {
		return 0, lastWinErr(callErr)
	}
	return handle, nil
}

func closePrinter(h windows.Handle) {
	if h != 0 {
		_, _, _ = procClosePrinter.Call(uintptr(h))
	}
}

func enumPrinters(level uint32) ([]byte, uint32, error) {
	var needed, returned uint32
	r1, _, callErr := procEnumPrintersW.Call(
		printerEnumLocal,
		0,
		uintptr(level),
		0,
		0,
		uintptr(unsafe.Pointer(&needed)),
		uintptr(unsafe.Pointer(&returned)),
	)
	if r1 != 0 {
		return nil, 0, nil
	}
	if callErr != windows.ERROR_INSUFFICIENT_BUFFER {
		return nil, 0, fmt.Errorf("enum printers: %w", lastWinErr(callErr))
	}
	if needed == 0 {
		return nil, 0, nil
	}

	buf := make([]byte, needed)
	r1, _, callErr = procEnumPrintersW.Call(
		printerEnumLocal,
		0,
		uintptr(level),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(needed),
		uintptr(unsafe.Pointer(&needed)),
		uintptr(unsafe.Pointer(&returned)),
	)
	if r1 == 0 {
		return nil, 0, fmt.Errorf("enum printers: %w", lastWinErr(callErr))
	}
	return buf, returned, nil
}

func shareExistingPrinter(handle windows.Handle, name string) error {
	var needed uint32
	r1, _, callErr := procGetPrinterW.Call(
		uintptr(handle),
		printerInfoLevel2,
		0,
		0,
		uintptr(unsafe.Pointer(&needed)),
	)
	if r1 == 0 && callErr != windows.ERROR_INSUFFICIENT_BUFFER {
		return fmt.Errorf("get printer %s: %w", name, lastWinErr(callErr))
	}
	if needed == 0 {
		return fmt.Errorf("get printer %s: empty response", name)
	}

	buf := make([]byte, needed)
	r1, _, callErr = procGetPrinterW.Call(
		uintptr(handle),
		printerInfoLevel2,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(needed),
		uintptr(unsafe.Pointer(&needed)),
	)
	if r1 == 0 {
		return fmt.Errorf("get printer %s: %w", name, lastWinErr(callErr))
	}

	if uintptr(len(buf)) < unsafe.Sizeof(printerInfo2{}) {
		return fmt.Errorf("get printer %s: short buffer", name)
	}

	info := (*printerInfo2)(unsafe.Pointer(&buf[0]))
	info.Attributes |= attrShared
	info.SecurityDescriptor = 0

	var shareUTF16 []uint16
	if windows.UTF16PtrToString(info.ShareName) == "" {
		var err error
		shareUTF16, err = windows.UTF16FromString(name)
		if err != nil {
			return err
		}
		info.ShareName = &shareUTF16[0]
	}

	r1, _, callErr = procSetPrinterW.Call(
		uintptr(handle),
		printerInfoLevel2,
		uintptr(unsafe.Pointer(info)),
		0,
	)
	runtime.KeepAlive(shareUTF16)
	runtime.KeepAlive(buf)
	if r1 == 0 {
		return fmt.Errorf("share printer %s: %w", name, lastWinErr(callErr))
	}
	return nil
}

func firstDriverName() (string, error) {
	buf, returned, err := enumPrinters(printerInfoLevel2)
	if err != nil {
		return "", err
	}
	step := unsafe.Sizeof(printerInfo2{})
	if uint64(returned)*uint64(step) > uint64(len(buf)) {
		return "", errors.New("enum printers: short buffer")
	}
	for i := uint32(0); i < returned; i++ {
		info := (*printerInfo2)(unsafe.Pointer(&buf[uintptr(i)*step]))
		driver := strings.TrimSpace(windows.UTF16PtrToString(info.DriverName))
		if driver != "" {
			return driver, nil
		}
	}
	return "", errors.New("install a printer driver before creating the virtual queue")
}

func lastWinErr(err error) error {
	if err != nil && err != windows.Errno(0) {
		return err
	}
	return errors.New("win32 call failed")
}
