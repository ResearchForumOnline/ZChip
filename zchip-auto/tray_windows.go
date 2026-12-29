//go:build windows

package main

// Windows tray implementation: a Win32 NotifyIcon built only on the
// standard library's syscall package (no external modules), per
// ARCHITECTURE.md section 5.4 — auto-start's companion: the icon
// lives in the notification area, closing windows never quits the
// service, and Quit is an explicit menu action.

import (
	"context"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	user32    = syscall.NewLazyDLL("user32.dll")
	shell32   = syscall.NewLazyDLL("shell32.dll")
	kernel32w = syscall.NewLazyDLL("kernel32.dll")

	procRegisterClassEx  = user32.NewProc("RegisterClassExW")
	procCreateWindowEx   = user32.NewProc("CreateWindowExW")
	procDefWindowProc    = user32.NewProc("DefWindowProcW")
	procGetMessage       = user32.NewProc("GetMessageW")
	procPostMessage      = user32.NewProc("PostMessageW")
	procDestroyWindow    = user32.NewProc("DestroyWindow")
	procTranslateMessage = user32.NewProc("TranslateMessage")
	procDispatchMessage  = user32.NewProc("DispatchMessageW")
	procPostQuitMessage  = user32.NewProc("PostQuitMessage")
	procLoadIcon         = user32.NewProc("LoadIconW")
	procCreatePopupMenu  = user32.NewProc("CreatePopupMenu")
	procAppendMenu       = user32.NewProc("AppendMenuW")
	procDestroyMenu      = user32.NewProc("DestroyMenu")
	procGetCursorPos     = user32.NewProc("GetCursorPos")
	procSetForegroundWin = user32.NewProc("SetForegroundWindow")
	procTrackPopupMenu   = user32.NewProc("TrackPopupMenu")
	procShellNotifyIcon  = shell32.NewProc("Shell_NotifyIconW")
	procShellExecute     = shell32.NewProc("ShellExecuteW")
	procGetModuleHandle  = kernel32w.NewProc("GetModuleHandleW")
)

const (
	wmApp           = 0x8000
	wmTrayCallback  = wmApp + 1
	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205

	nimAdd    = 0
	nimDelete = 2

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	mfString    = 0x00000000
	mfSeparator = 0x00000800

	tpmReturnCmd   = 0x0100
	tpmRightButton = 0x0002

	idiApplication = 32512

	menuOpenStatus = 1
	menuToggleOff  = 2
	menuQuit       = 3
	menuArchive    = 4
)

type point struct{ X, Y int32 }

type winMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

type wndClassEx struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type notifyIconData struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     uintptr
}

type trayState struct {
	ev   TrayEvents
	hwnd uintptr
	nid  notifyIconData
}

// Quit and service cancellation both exit the loop on its owning OS thread.
func startTray(ctx context.Context, ev TrayEvents) {
	if ctx.Err() != nil {
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	ts := &trayState{ev: ev}

	hInstance, _, _ := procGetModuleHandle.Call(0)
	className, _ := syscall.UTF16PtrFromString("ZChipTrayWindow")

	wndProc := syscall.NewCallback(func(hwnd, msg, wparam, lparam uintptr) uintptr {
		if msg == wmTrayCallback {
			switch lparam {
			case wmLButtonDblClk:
				if ts.ev.OpenStatus != nil {
					ts.ev.OpenStatus()
				}
				return 0
			case wmRButtonUp:
				ts.showMenu()
				return 0
			}
			return 0
		}
		r, _, _ := procDefWindowProc.Call(hwnd, msg, wparam, lparam)
		return r
	})

	wc := wndClassEx{
		CbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		LpfnWndProc:   wndProc,
		HInstance:     hInstance,
		LpszClassName: className,
	}
	procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))

	windowName, _ := syscall.UTF16PtrFromString("ZChip")
	hwnd, _, _ := procCreateWindowEx.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(windowName)),
		0, 0, 0, 0, 0,
		^uintptr(2), // HWND_MESSAGE (-3): message-only window
		0, hInstance, 0,
	)
	if hwnd == 0 {
		return
	}
	defer procDestroyWindow.Call(hwnd)
	ts.hwnd = hwnd

	icon, _, _ := procLoadIcon.Call(hInstance, 1)
	if icon == 0 {
		icon, _, _ = procLoadIcon.Call(0, uintptr(idiApplication))
	}
	ts.nid = notifyIconData{
		CbSize:           uint32(unsafe.Sizeof(notifyIconData{})),
		HWnd:             hwnd,
		UID:              1,
		UFlags:           nifMessage | nifIcon | nifTip,
		UCallbackMessage: wmTrayCallback,
		HIcon:            icon,
	}
	tip := "ZChip Auto · Open local monitor"
	tip16, _ := syscall.UTF16FromString(tip)
	for i, c := range tip16 {
		if i < len(ts.nid.SzTip) {
			ts.nid.SzTip[i] = c
		}
	}
	procShellNotifyIcon.Call(nimAdd, uintptr(unsafe.Pointer(&ts.nid)))

	runTrayLoop(ctx, hwnd)
	procShellNotifyIcon.Call(nimDelete, uintptr(unsafe.Pointer(&ts.nid)))
}

func runTrayLoop(ctx context.Context, hwnd uintptr) {
	// Ctrl+C cancels the service without sending a tray command. Wake
	// GetMessage once, without a polling timer or a message to another app.
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		procPostMessage.Call(hwnd, 0, 0, 0) // WM_NULL
		close(done)
	})
	defer func() {
		if !stop() {
			<-done // Keep the window alive through the final post.
		}
	}()
	var m winMsg
	for ctx.Err() == nil {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if r == 0 || int32(r) == -1 { // WM_QUIT or error
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (ts *trayState) showMenu() {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)
	addItem := func(id uintptr, text string) {
		t, _ := syscall.UTF16PtrFromString(text)
		procAppendMenu.Call(menu, mfString, id, uintptr(unsafe.Pointer(t)))
	}
	addItem(menuOpenStatus, "Open status page")
	if hasArchive {
		addItem(menuArchive, "Create verified ZIPs…")
	}
	if ts.ev.IsOff != nil && ts.ev.IsOff() {
		addItem(menuToggleOff, "Turn ZChip on")
	} else {
		addItem(menuToggleOff, "Turn ZChip off (stop routing and background work)")
	}
	procAppendMenu.Call(menu, mfSeparator, 0, 0)
	addItem(menuQuit, "Quit ZChip")

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWin.Call(ts.hwnd)
	chosen, _, _ := procTrackPopupMenu.Call(menu,
		tpmReturnCmd|tpmRightButton, uintptr(pt.X), uintptr(pt.Y), 0, ts.hwnd, 0)
	switch chosen {
	case menuArchive:
		go launchArchive()
	case menuOpenStatus:
		if ts.ev.OpenStatus != nil {
			ts.ev.OpenStatus()
		}
	case menuToggleOff:
		if ts.ev.ToggleOff != nil {
			ts.ev.ToggleOff()
		}
	case menuQuit:
		if ts.ev.Quit != nil {
			ts.ev.Quit()
		}
		procPostQuitMessage.Call(0)
	}
}

// openStatusPage opens the local status page in the default browser.
func openStatusPage(url string) {
	verb, _ := syscall.UTF16PtrFromString("open")
	u, _ := syscall.UTF16PtrFromString(url)
	procShellExecute.Call(0, uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(u)), 0, 0, 1) // SW_SHOWNORMAL
}
