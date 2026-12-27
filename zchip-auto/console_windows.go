package main

import (
	"os"
	"syscall"
	"unsafe"
)

// When launched by Explorer or at sign-in, close a console that belongs
// only to the monitor. Leave shared interactive terminals connected.
func detachOwnConsole() {
	if ownsConsole() {
		kernel32w.NewProc("FreeConsole").Call()
	}
}

func ownsConsole() bool {
	var ids [2]uint32
	count, _, _ := kernel32w.NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&ids[0])), 2)
	return count == 1
}

// A private console can also belong to an unattended subprocess.
// Redirected streams or an invisible console must never wait for a click.
func interactiveDrop() bool {
	if !ownsConsole() {
		return false
	}
	var mode uint32
	for _, f := range []*os.File{os.Stdin, os.Stdout, os.Stderr} {
		if syscall.GetConsoleMode(syscall.Handle(f.Fd()), &mode) != nil {
			return false
		}
	}
	hwnd, _, _ := kernel32w.NewProc("GetConsoleWindow").Call()
	if hwnd == 0 {
		return false
	}
	visible, _, _ := user32.NewProc("IsWindowVisible").Call(hwnd)
	return visible != 0
}

// Explorer closes a private console when the process exits. Keep the
// result legible after a drop. Shared terminals use the ordinary output.
func showModelResult(message string, failed bool) {
	if !interactiveDrop() {
		return
	}
	title, _ := syscall.UTF16PtrFromString("ZChip Auto · Model recovery")
	body, err := syscall.UTF16PtrFromString(message)
	if err != nil {
		return
	}
	style := uintptr(0x40)
	if failed {
		style = 0x30
	}
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), style)
}
