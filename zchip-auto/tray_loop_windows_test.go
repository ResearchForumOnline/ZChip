//go:build windows

package main

import (
	"context"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// A private message-only window exercises the blocking Win32 loop without
// creating a notification icon or interacting with the user's desktop.
func TestTrayLoopWakesOnCancellation(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	name, err := syscall.UTF16PtrFromString("Static")
	if err != nil {
		t.Fatal(err)
	}
	hwnd, _, err := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(name)), 0, 0, 0, 0, 0, 0, ^uintptr(2), 0, 0, 0)
	if hwnd == 0 {
		t.Fatal(err)
	}
	defer procDestroyWindow.Call(hwnd)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	timeout := make(chan struct{})
	fallback := time.AfterFunc(3*time.Second, func() {
		procPostMessage.Call(hwnd, 0, 0, 0)
		close(timeout)
	})
	runTrayLoop(ctx, hwnd)
	if !fallback.Stop() {
		<-timeout
		t.Fatal("cancelled monitor needed an external wake")
	}
	if ctx.Err() != context.DeadlineExceeded {
		t.Fatal("tray loop exited before cancellation")
	}
}
