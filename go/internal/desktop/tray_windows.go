//go:build windows

package desktop

import (
	"errors"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The notification-area ("tray") icon, in plain Win32: a hidden window
// that owns the icon and gets its clicks, and a menu built each time it
// opens. Everything here runs on one locked OS thread, the window's.

var (
	user32  = windows.NewLazySystemDLL("user32.dll")
	shell32 = windows.NewLazySystemDLL("shell32.dll")
	kernel  = windows.NewLazySystemDLL("kernel32.dll")

	pRegisterClassEx       = user32.NewProc("RegisterClassExW")
	pCreateWindowEx        = user32.NewProc("CreateWindowExW")
	pDefWindowProc         = user32.NewProc("DefWindowProcW")
	pDestroyWindow         = user32.NewProc("DestroyWindow")
	pGetMessage            = user32.NewProc("GetMessageW")
	pTranslateMessage      = user32.NewProc("TranslateMessage")
	pDispatchMessage       = user32.NewProc("DispatchMessageW")
	pPostMessage           = user32.NewProc("PostMessageW")
	pPostQuitMessage       = user32.NewProc("PostQuitMessage")
	pRegisterWindowMessage = user32.NewProc("RegisterWindowMessageW")
	pCreatePopupMenu       = user32.NewProc("CreatePopupMenu")
	pAppendMenu            = user32.NewProc("AppendMenuW")
	pSetMenuDefaultItem    = user32.NewProc("SetMenuDefaultItem")
	pTrackPopupMenu        = user32.NewProc("TrackPopupMenu")
	pDestroyMenu           = user32.NewProc("DestroyMenu")
	pGetCursorPos          = user32.NewProc("GetCursorPos")
	pSetForegroundWindow   = user32.NewProc("SetForegroundWindow")
	pLoadImage             = user32.NewProc("LoadImageW")
	pGetSystemMetrics      = user32.NewProc("GetSystemMetrics")
	pDestroyIcon           = user32.NewProc("DestroyIcon")
	pShellNotifyIcon       = shell32.NewProc("Shell_NotifyIconW")
	pGetModuleHandle       = kernel.NewProc("GetModuleHandleW")
	errTrayIcon            = errors.New("Windows did not take the tray icon")
	trayMu                 sync.Mutex
	trays                          = map[uintptr]*Tray{}
	wndProcCallback                = windows.NewCallback(wndProc)
	taskbarCreated         uintptr = 0
)

const (
	wmDestroy      = 0x0002
	wmCommand      = 0x0111
	wmNull         = 0x0000
	wmLButtonUp    = 0x0202
	wmRButtonUp    = 0x0205
	wmContextMenu  = 0x007B
	wmApp          = 0x8000
	wmTrayCallback = wmApp + 1
	wmTrayDo       = wmApp + 2 // run the queued functions on the window's thread

	nimAdd     = 0
	nimModify  = 1
	nimDelete  = 2
	nifMessage = 0x01
	nifIcon    = 0x02
	nifTip     = 0x04
	nifInfo    = 0x10
	niifInfo   = 0x01
	niifWarn   = 0x02
	niifError  = 0x03
	// niifQuiet: Windows holds the notification back during the first hour
	// after a new user's first sign-in, and while presenting.
	niifQuiet = 0x80
	// ninBalloonUserClick is the icon's message when the notification is clicked.
	ninBalloonUserClick = 0x0405

	mfString    = 0x0000
	mfChecked   = 0x0008
	mfGrayed    = 0x0001
	mfSeparator = 0x0800

	tpmRightButton = 0x0002
	tpmBottomAlign = 0x0020
	tpmNoNotify    = 0x0080
	tpmReturnCmd   = 0x0100

	imageIcon      = 1
	smCxSmIcon     = 49
	smCySmIcon     = 50
	idiApplication = 32512
)

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   windows.Handle
	icon       windows.Handle
	cursor     windows.Handle
	background windows.Handle
	menuName   *uint16
	className  *uint16
	iconSm     windows.Handle
}

type notifyIconData struct {
	size            uint32
	wnd             windows.HWND
	id              uint32
	flags           uint32
	callbackMessage uint32
	icon            windows.Handle
	tip             [128]uint16
	state           uint32
	stateMask       uint32
	info            [256]uint16
	version         uint32
	infoTitle       [64]uint16
	infoFlags       uint32
	guidItem        windows.GUID
	balloonIcon     windows.Handle
}

type point struct{ x, y int32 }

type msg struct {
	hwnd    windows.HWND
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	private uint32
}

// MenuItem is one line of the tray menu. A nil Do is a separator.
type MenuItem struct {
	Label   string
	Default bool        // in bold; what a click on the icon does
	Checked func() bool // a tick beside it when true
	Enabled func() bool // greyed out when false
	Do      func()      // run on the tray's thread: start a goroutine for anything slow
}

// Tray is the icon in the notification area.
type Tray struct {
	hwnd  windows.HWND
	icon  windows.Handle
	tip   string
	menu  func() []MenuItem
	queue chan func()
	quit  sync.Once

	// BalloonClick, when set, runs on the tray's thread when a notification
	// it showed is clicked.
	BalloonClick func()

	lastClick time.Time
}

// clickGap: clicks on the icon closer together than this count as one.
const clickGap = 1500 * time.Millisecond

// RunTray shows the icon with tip as its tooltip and runs its message loop
// until Quit; ready runs once the icon is there. menu gives the menu's
// items each time it opens.
func RunTray(tip string, menu func() []MenuItem, ready func(*Tray)) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	inst, _, _ := pGetModuleHandle.Call(0)
	class, _ := windows.UTF16PtrFromString("SBSManagementToolTray")
	wc := wndClassEx{wndProc: wndProcCallback, instance: windows.Handle(inst), className: class}
	wc.size = uint32(unsafe.Sizeof(wc))
	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	title, _ := windows.UTF16PtrFromString("SBS Management Tool")
	tbc, _ := windows.UTF16PtrFromString("TaskbarCreated")
	taskbarCreated, _, _ = pRegisterWindowMessage.Call(uintptr(unsafe.Pointer(tbc)))
	// A top-level window that is never shown (not a message-only one: those
	// miss TaskbarCreated, sent when Explorer starts again).
	h, _, err := pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)),
		0, 0, 0, 0, 0, 0, 0, inst, 0)
	if h == 0 {
		return err
	}
	t := &Tray{hwnd: windows.HWND(h), tip: tip, menu: menu, queue: make(chan func(), 16)}
	t.icon = loadAppIcon(windows.Handle(inst))
	trayMu.Lock()
	trays[h] = t
	trayMu.Unlock()
	if !t.notify(nimAdd, nil) {
		pDestroyWindow.Call(h)
		return errTrayIcon
	}
	if ready != nil {
		ready(t)
	}
	var m msg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
	trayMu.Lock()
	delete(trays, h)
	trayMu.Unlock()
	if t.icon != 0 {
		pDestroyIcon.Call(uintptr(t.icon))
	}
	return nil
}

// loadAppIcon is the program's own icon (resource 1, the .syso beside
// main.go) at the size of a small icon, or Windows' generic one.
func loadAppIcon(inst windows.Handle) windows.Handle {
	cx, _, _ := pGetSystemMetrics.Call(smCxSmIcon)
	cy, _, _ := pGetSystemMetrics.Call(smCySmIcon)
	if h, _, _ := pLoadImage.Call(uintptr(inst), 1, imageIcon, cx, cy, 0); h != 0 {
		return windows.Handle(h)
	}
	h, _, _ := pLoadImage.Call(0, idiApplication, imageIcon, cx, cy, 0x8000) // LR_SHARED
	return windows.Handle(h)
}

// balloon is a notification to show: its title, text and icon.
type balloon struct {
	title, text string
	flags       uint32
}

// notify adds, changes or removes the icon; a notification when info is set.
func (t *Tray) notify(op uintptr, info *balloon) bool {
	d := notifyIconData{wnd: t.hwnd, id: 1, flags: nifMessage | nifIcon | nifTip, callbackMessage: wmTrayCallback, icon: t.icon}
	d.size = uint32(unsafe.Sizeof(d))
	copyUTF16(d.tip[:], t.tip)
	if info != nil {
		d.flags |= nifInfo
		copyUTF16(d.infoTitle[:], info.title)
		copyUTF16(d.info[:], info.text)
		d.infoFlags = info.flags
	}
	r, _, _ := pShellNotifyIcon.Call(op, uintptr(unsafe.Pointer(&d)))
	return r != 0
}

func copyUTF16(dst []uint16, s string) {
	u, _ := windows.UTF16FromString(s)
	if len(u) > len(dst) {
		u = u[:len(dst)]
		u[len(u)-1] = 0
	}
	copy(dst, u)
}

// Do runs f on the tray's thread.
func (t *Tray) Do(f func()) {
	t.queue <- f
	pPostMessage.Call(uintptr(t.hwnd), wmTrayDo, 0, 0)
}

// SetTip changes the tooltip.
func (t *Tray) SetTip(tip string) {
	t.Do(func() { t.tip = tip; t.notify(nimModify, nil) })
}

// Balloon shows a notification beside the icon: Windows shows it as a
// toast and keeps it in its notification centre. severity picks its icon:
// "critical" (error), "warning", else information.
func (t *Tray) Balloon(title, text, severity string) {
	flags := uint32(niifInfo)
	switch severity {
	case "critical":
		flags = niifError
	case "warning":
		flags = niifWarn
	}
	b := &balloon{title: title, text: text, flags: flags | niifQuiet}
	t.Do(func() { t.notify(nimModify, b) })
}

// Quit removes the icon and ends RunTray.
func (t *Tray) Quit() {
	t.quit.Do(func() { t.Do(func() { pDestroyWindow.Call(uintptr(t.hwnd)) }) })
}

func (t *Tray) showMenu() {
	items := t.menu()
	m, _, _ := pCreatePopupMenu.Call()
	if m == 0 {
		return
	}
	defer pDestroyMenu.Call(m)
	for i, it := range items {
		if it.Do == nil {
			pAppendMenu.Call(m, mfSeparator, 0, 0)
			continue
		}
		flags := uintptr(mfString)
		if it.Checked != nil && it.Checked() {
			flags |= mfChecked
		}
		if it.Enabled != nil && !it.Enabled() {
			flags |= mfGrayed
		}
		label, _ := windows.UTF16PtrFromString(it.Label)
		pAppendMenu.Call(m, flags, uintptr(i+1), uintptr(unsafe.Pointer(label)))
		if it.Default {
			pSetMenuDefaultItem.Call(m, uintptr(i+1), 0)
		}
	}
	var p point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	// The menu closes when its owner loses the foreground, so it must have it.
	pSetForegroundWindow.Call(uintptr(t.hwnd))
	cmd, _, _ := pTrackPopupMenu.Call(m, tpmRightButton|tpmBottomAlign|tpmNoNotify|tpmReturnCmd,
		uintptr(p.x), uintptr(p.y), 0, uintptr(t.hwnd), 0)
	pPostMessage.Call(uintptr(t.hwnd), wmNull, 0, 0)
	if i := int(cmd) - 1; i >= 0 && i < len(items) && items[i].Do != nil {
		items[i].Do()
	}
}

func (t *Tray) clickDefault() {
	for _, it := range t.menu() {
		if it.Default && it.Do != nil {
			it.Do()
			return
		}
	}
}

func wndProc(hwnd, message, wParam, lParam uintptr) uintptr {
	trayMu.Lock()
	t := trays[hwnd]
	trayMu.Unlock()
	if t != nil {
		switch {
		case message == wmTrayCallback:
			switch lParam & 0xffff {
			case wmLButtonUp:
				// A double-click is two of these: act on the first only.
				if time.Since(t.lastClick) > clickGap {
					t.lastClick = time.Now()
					t.clickDefault()
				}
			case wmRButtonUp, wmContextMenu:
				t.showMenu()
			case ninBalloonUserClick:
				if t.BalloonClick != nil {
					t.BalloonClick()
				}
			}
			return 0
		case message == wmTrayDo:
		drain:
			for {
				select {
				case f := <-t.queue:
					f()
				default:
					break drain
				}
			}
			return 0
		case taskbarCreated != 0 && message == taskbarCreated:
			t.notify(nimAdd, nil) // Explorer started again: show the icon again
			return 0
		case message == wmDestroy:
			t.notify(nimDelete, nil)
			pPostQuitMessage.Call(0)
			return 0
		}
	}
	r, _, _ := pDefWindowProc.Call(hwnd, message, wParam, lParam)
	return r
}
