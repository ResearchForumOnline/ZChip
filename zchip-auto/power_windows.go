//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procGetSystemPowerStat = kernel32.NewProc("GetSystemPowerStatus")
	procGetSystemTimes     = kernel32.NewProc("GetSystemTimes")
)

type systemPowerStatus struct {
	ACLineStatus        byte
	BatteryFlag         byte
	BatteryLifePercent  byte
	SystemStatusFlag    byte
	BatteryLifeTime     uint32
	BatteryFullLifeTime uint32
}

// readPower uses GetSystemPowerStatus: ACLineStatus 0 = on battery.
func readPower() PowerState {
	st := PowerState{BatteryPct: -1}
	var sps systemPowerStatus
	r, _, _ := procGetSystemPowerStat.Call(uintptr(unsafe.Pointer(&sps)))
	if r == 0 {
		return st
	}
	return batteryReading(st, sps.ACLineStatus == 0, int(sps.BatteryLifePercent))
}

type filetime struct {
	Low  uint32
	High uint32
}

func (f filetime) ns100() uint64 {
	return uint64(f.High)<<32 | uint64(f.Low)
}

// Pass native ticks unchanged. ZMath accounts for the Windows kernel
// counter containing idle time and for restarts or missing samples.
type loadSampler struct{ window cpuWindow }

func newLoadSampler() *loadSampler { return &loadSampler{} }

func (s *loadSampler) Pct() int {
	var idle, kernel, user filetime
	r, _, _ := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&idle)),
		uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user)),
	)
	if r == 0 {
		return s.window.observe(windowsTimes, nil)
	}
	return s.window.observe(windowsTimes, []int64{int64(idle.ns100()), int64(kernel.ns100()), int64(user.ns100())})
}
