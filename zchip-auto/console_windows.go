package main

import "unsafe"

// When launched by Explorer or at sign-in, close a console that belongs
// only to the monitor. Leave shared interactive terminals connected.
func detachOwnConsole() {
	var ids [2]uint32
	count, _, _ := kernel32w.NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&ids[0])), 2)
	if count == 1 {
		kernel32w.NewProc("FreeConsole").Call()
	}
}
