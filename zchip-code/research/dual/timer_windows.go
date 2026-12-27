//go:build windows

package main

import (
	"syscall"
	"time"
	"unsafe"
)

// On Windows, short loops can complete within one tick of time.Now.
// QPC measures only the benchmark interval. It does not change system timers.
var (
	kernel32w     = syscall.NewLazyDLL("kernel32.dll")
	queryTicks    = kernel32w.NewProc("QueryPerformanceCounter")
	tickFrequency = readTicks(kernel32w.NewProc("QueryPerformanceFrequency"))
)

func readTicks(proc *syscall.LazyProc) int64 {
	var ticks int64
	ok, _, _ := proc.Call(uintptr(unsafe.Pointer(&ticks)))
	if ok == 0 {
		return -1
	}
	return ticks
}

type measurement int64

func startMeasurement() measurement { return measurement(readTicks(queryTicks)) }

func (m measurement) elapsed() time.Duration {
	return counterDuration(int64(m), readTicks(queryTicks), tickFrequency)
}

func counterDuration(start, end, frequency int64) time.Duration {
	if start < 0 || end <= start || frequency <= 0 {
		return 0
	}
	// Subtract as integers before converting to avoid precision loss
	// when counting ticks since a long-ago boot.
	return time.Duration(float64(end-start) * float64(time.Second) / float64(frequency))
}

const clockName = "QueryPerformanceCounter"
