//go:build windows

package main

import "unsafe"

var lastModelInput = user32.NewProc("GetLastInputInfo")
var modelTicks = kernel32.NewProc("GetTickCount")

// Only the elapsed time since the last input is used. No keystrokes,
// windows, process titles or cursor coordinates are collected.
func modelPCIdle() bool {
	var info struct{ Size, Tick uint32 }
	info.Size = uint32(unsafe.Sizeof(info))
	ok, _, _ := lastModelInput.Call(uintptr(unsafe.Pointer(&info)))
	now, _, _ := modelTicks.Call()
	elapsed := uint32(now) - info.Tick
	return ok != 0 && elapsed >= 60000 && elapsed < 1<<31
}
