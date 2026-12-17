//go:build windows

package form

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmInitDialog = 0x0110
	wmCommand    = 0x0111

	idOK      = 1
	idCancel  = 2
	idStation = 1001
	idLeave   = 1002

	idEditServer   = 2001
	idEditUser     = 2002
	idEditPassword = 2003

	dsModalFrame  = 0x80
	dsSetFont     = 0x40
	dsCenter      = 0x0800
	wsPopup       = 0x80000000
	wsCaption     = 0x00C00000
	wsSysMenu     = 0x00080000
	wsVisible     = 0x10000000
	wsChild       = 0x40000000
	wsTabStop     = 0x00010000
	wsBorder      = 0x00800000
	wsVScroll     = 0x00200000
	bsDefButton   = 0x0001
	bsPushButton  = 0x0000
	esLeft        = 0x0000
	esAutoHScroll = 0x0080
	esPassword    = 0x0020
	esMultiline   = 0x0004
	esReadOnly    = 0x0800
	esAutoVScroll = 0x0040
	ssLeft        = 0x0000

	classButton = 0x0080
	classEdit   = 0x0081
	classStatic = 0x0082

	mbOK              = 0x00000000
	mbIconWarning     = 0x00000030
	mbIconInformation = 0x00000040
	mbSetForeground   = 0x00010000

	maxEditChars = 1024
)

var (
	user32                      = windows.NewLazySystemDLL("user32.dll")
	procDialogBoxIndirectParamW = user32.NewProc("DialogBoxIndirectParamW")
	procEndDialog               = user32.NewProc("EndDialog")
	procGetDlgItemTextW         = user32.NewProc("GetDlgItemTextW")
	procSetDlgItemTextW         = user32.NewProc("SetDlgItemTextW")
	procMessageBoxW             = user32.NewProc("MessageBoxW")
)

var (
	modalMu     sync.Mutex
	activeModal *modalState
)

type modalState struct {
	initServer string
	initUser   string
	initPass   string
	showPass   bool
	outValues  Values
	outAction  string
}

func show(f Fields) (Values, bool, error) {
	showPass := strings.TrimSpace(f.Password) != ""
	state := &modalState{
		initServer: f.Values.Server,
		initUser:   f.Values.User,
		initPass:   f.Values.Password,
		showPass:   showPass,
	}

	b := newDialogBuilder(nonEmpty(f.Title, "Denali"), 250, 148)
	y := int16(8)
	if strings.TrimSpace(f.Text) != "" {
		b.addItem(classStatic, wsChild|wsVisible|ssLeft, 10, y, 230, 18, 0, f.Text)
		y += 22
	}

	b.addItem(classStatic, wsChild|wsVisible|ssLeft, 10, y+2, 65, 12, 0, nonEmpty(f.Server, "Server"))
	b.addItem(classEdit, wsChild|wsVisible|wsTabStop|wsBorder|esLeft|esAutoHScroll, 80, y, 160, 14, idEditServer, "")
	y += 20

	b.addItem(classStatic, wsChild|wsVisible|ssLeft, 10, y+2, 65, 12, 0, nonEmpty(f.User, "User"))
	b.addItem(classEdit, wsChild|wsVisible|wsTabStop|wsBorder|esLeft|esAutoHScroll, 80, y, 160, 14, idEditUser, "")
	y += 20

	if showPass {
		b.addItem(classStatic, wsChild|wsVisible|ssLeft, 10, y+2, 65, 12, 0, f.Password)
		b.addItem(classEdit, wsChild|wsVisible|wsTabStop|wsBorder|esLeft|esAutoHScroll|esPassword, 80, y, 160, 14, idEditPassword, "")
		y += 22
	}

	btnY := y + 6
	b.addItem(classButton, wsChild|wsVisible|wsTabStop|bsPushButton, 130, btnY, 50, 15, idCancel, nonEmpty(f.Cancel, "Cancel"))
	b.addItem(classButton, wsChild|wsVisible|wsTabStop|bsDefButton, 188, btnY, 52, 15, idOK, nonEmpty(f.OK, "OK"))
	b.setHeight(btnY + 24)

	ret, err := runModal(b.bytes(), state, formDlgProc)
	if err != nil {
		return Values{}, false, err
	}
	if ret != idOK {
		return Values{}, false, nil
	}
	return Values{
		Server:   strings.TrimSpace(state.outValues.Server),
		User:     strings.TrimSpace(state.outValues.User),
		Password: state.outValues.Password,
	}, true, nil
}

func showStatus(s Status) (string, error) {
	state := &modalState{}
	b := newDialogBuilder(nonEmpty(s.Title, "Denali"), 270, 180)
	y := int16(8)

	for _, line := range []string{s.Text, s.Online, s.User} {
		if strings.TrimSpace(line) != "" {
			b.addItem(classStatic, wsChild|wsVisible|ssLeft, 10, y, 250, 11, 0, line)
			y += 13
		}
	}
	if s.PagesLabel != "" || s.Pages != "" {
		b.addItem(classStatic, wsChild|wsVisible|ssLeft, 10, y, 250, 11, 0, strings.TrimSpace(s.PagesLabel+" "+s.Pages))
		y += 13
	}
	if s.LimitLabel != "" || s.Limit != "" {
		b.addItem(classStatic, wsChild|wsVisible|ssLeft, 10, y, 250, 11, 0, strings.TrimSpace(s.LimitLabel+" "+s.Limit))
		y += 15
	}

	if s.PrintsLabel != "" {
		b.addItem(classStatic, wsChild|wsVisible|ssLeft, 10, y, 250, 11, 0, s.PrintsLabel)
		y += 13
	}

	var listLines []string
	if len(s.Prints) == 0 {
		if s.Empty != "" {
			listLines = append(listLines, s.Empty)
		}
	} else {
		for _, item := range s.Prints {
			listLines = append(listLines, fmt.Sprintf("%s  %s (%s) %s", item.When, item.Document, item.Printer, item.Pages))
		}
	}
	b.addItem(classEdit, wsChild|wsVisible|wsTabStop|wsBorder|wsVScroll|esLeft|esMultiline|esReadOnly|esAutoVScroll, 10, y, 250, 56, 3001, strings.Join(listLines, "\r\n"))
	y += 64

	if strings.TrimSpace(s.Leave) != "" {
		b.addItem(classButton, wsChild|wsVisible|wsTabStop|bsPushButton, 10, y, 64, 15, idLeave, s.Leave)
	}
	if strings.TrimSpace(s.Station) != "" {
		b.addItem(classButton, wsChild|wsVisible|wsTabStop|bsDefButton, 112, y, 86, 15, idStation, s.Station)
	}
	b.addItem(classButton, wsChild|wsVisible|wsTabStop|bsPushButton, 204, y, 56, 15, idCancel, nonEmpty(s.Close, "Close"))
	b.setHeight(y + 24)

	if _, err := runModal(b.bytes(), state, statusDlgProc); err != nil {
		return "", err
	}
	return state.outAction, nil
}

func alert(title, text string) error {
	return messageBox(title, text, mbOK|mbIconWarning|mbSetForeground)
}

func notice(title, text, _ string) error {
	return messageBox(title, text, mbOK|mbIconInformation|mbSetForeground)
}

func messageBox(title, text string, flags uintptr) error {
	tPtr, err := windows.UTF16PtrFromString(nonEmpty(title, "Denali"))
	if err != nil {
		return err
	}
	msgPtr, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return err
	}
	r0, _, callErr := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(msgPtr)), uintptr(unsafe.Pointer(tPtr)), flags)
	if r0 == 0 && callErr != nil && callErr != windows.ERROR_SUCCESS {
		return callErr
	}
	return nil
}

func runModal(tmpl []byte, state *modalState, fn func(uintptr, uintptr, uintptr, uintptr) uintptr) (uintptr, error) {
	modalMu.Lock()
	defer modalMu.Unlock()

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	activeModal = state
	defer func() {
		activeModal = nil
	}()

	cb := syscall.NewCallback(fn)
	ret, _, callErr := procDialogBoxIndirectParamW.Call(
		0,
		uintptr(unsafe.Pointer(&tmpl[0])),
		0,
		cb,
		0,
	)
	if int32(ret) == -1 {
		if callErr != nil && callErr != windows.ERROR_SUCCESS {
			return 0, callErr
		}
		return 0, fmt.Errorf("dialog failed")
	}
	return ret, nil
}

func formDlgProc(hwnd, msg, wParam, _ uintptr) uintptr {
	switch msg {
	case wmInitDialog:
		if activeModal != nil {
			setDlgText(hwnd, idEditServer, activeModal.initServer)
			setDlgText(hwnd, idEditUser, activeModal.initUser)
			if activeModal.showPass {
				setDlgText(hwnd, idEditPassword, activeModal.initPass)
			}
		}
		return 1
	case wmCommand:
		switch uint16(wParam & 0xFFFF) {
		case idOK:
			if activeModal != nil {
				activeModal.outValues = Values{
					Server: getDlgText(hwnd, idEditServer),
					User:   getDlgText(hwnd, idEditUser),
				}
				if activeModal.showPass {
					activeModal.outValues.Password = getDlgText(hwnd, idEditPassword)
				}
			}
			_, _, _ = procEndDialog.Call(hwnd, idOK)
			return 1
		case idCancel:
			_, _, _ = procEndDialog.Call(hwnd, idCancel)
			return 1
		}
	}
	return 0
}

func statusDlgProc(hwnd, msg, wParam, _ uintptr) uintptr {
	switch msg {
	case wmInitDialog:
		return 1
	case wmCommand:
		switch uint16(wParam & 0xFFFF) {
		case idStation:
			if activeModal != nil {
				activeModal.outAction = ActionStation
			}
			_, _, _ = procEndDialog.Call(hwnd, idStation)
			return 1
		case idLeave:
			if activeModal != nil {
				activeModal.outAction = ActionLeave
			}
			_, _, _ = procEndDialog.Call(hwnd, idLeave)
			return 1
		case idOK, idCancel:
			_, _, _ = procEndDialog.Call(hwnd, idCancel)
			return 1
		}
	}
	return 0
}

func setDlgText(hwnd, id uintptr, text string) {
	if text == "" {
		return
	}
	ptr, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	_, _, _ = procSetDlgItemTextW.Call(hwnd, id, uintptr(unsafe.Pointer(ptr)))
}

func getDlgText(hwnd, id uintptr) string {
	buf := make([]uint16, maxEditChars)
	_, _, _ = procGetDlgItemTextW.Call(hwnd, id, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf)
}

type dialogBuilder struct {
	buf   []byte
	count uint16
}

func newDialogBuilder(title string, width, height int16) *dialogBuilder {
	b := &dialogBuilder{}
	style := uint32(wsPopup | wsCaption | wsSysMenu | dsModalFrame | dsSetFont | dsCenter)
	b.writeU32(style)
	b.writeU32(0)
	b.writeU16(0) // item count placeholder at offset 8
	b.writeI16(0)
	b.writeI16(0)
	b.writeI16(width)
	b.writeI16(height)
	b.writeU16(0) // menu
	b.writeU16(0) // window class
	b.writeUTF16(title)
	b.writeU16(9) // font size
	b.writeUTF16("Segoe UI")
	return b
}

func (b *dialogBuilder) setHeight(height int16) {
	binary.LittleEndian.PutUint16(b.buf[16:18], uint16(height))
}

func (b *dialogBuilder) addItem(classAtom uint16, style uint32, x, y, cx, cy int16, id uint16, text string) {
	b.align4()
	b.writeU32(style)
	b.writeU32(0)
	b.writeI16(x)
	b.writeI16(y)
	b.writeI16(cx)
	b.writeI16(cy)
	b.writeU16(id)
	b.writeU16(0xFFFF)
	b.writeU16(classAtom)
	b.writeUTF16(text)
	b.writeU16(0) // creation data
	b.count++
	binary.LittleEndian.PutUint16(b.buf[8:10], b.count)
}

func (b *dialogBuilder) bytes() []byte {
	return b.buf
}

func (b *dialogBuilder) align4() {
	for len(b.buf)%4 != 0 {
		b.buf = append(b.buf, 0)
	}
}

func (b *dialogBuilder) writeU16(v uint16) {
	var tmp [2]byte
	binary.LittleEndian.PutUint16(tmp[:], v)
	b.buf = append(b.buf, tmp[:]...)
}

func (b *dialogBuilder) writeI16(v int16) {
	b.writeU16(uint16(v))
}

func (b *dialogBuilder) writeU32(v uint32) {
	var tmp [4]byte
	binary.LittleEndian.PutUint32(tmp[:], v)
	b.buf = append(b.buf, tmp[:]...)
}

func (b *dialogBuilder) writeUTF16(s string) {
	for _, r := range utf16.Encode([]rune(s)) {
		b.writeU16(r)
	}
	b.writeU16(0)
}

func nonEmpty(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
