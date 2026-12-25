package main

import "unsafe"

// For a double-click, close only the console created solely for ZChip.
// Never detach an interactive terminal or a CLI subcommand.
func detachOwnConsole() {
	var ids [2]uint32
	count, _, _ := kernel32w.NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&ids[0])), 2)
	if count == 1 {
		kernel32w.NewProc("FreeConsole").Call()
	}
}
