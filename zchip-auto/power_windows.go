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
	st.OnBattery = sps.ACLineStatus == 0
	if sps.BatteryLifePercent != 255 {
		st.BatteryPct = int(sps.BatteryLifePercent)
	}
	return st
}

type filetime struct {
	Low  uint32
	High uint32
}

func (f filetime) ns100() uint64 {
	return uint64(f.High)<<32 | uint64(f.Low)
}

// loadSampler computes busy percentage from GetSystemTimes deltas
// (kernel time includes idle time).
type loadSampler struct {
	prevIdle, prevKernel, prevUser uint64
	primed                         bool
}

func newLoadSampler() *loadSampler { return &loadSampler{} }

func (s *loadSampler) Pct() int {
	var idle, kernel, user filetime
	r, _, _ := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&idle)),
		uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user)),
	)
	if r == 0 {
		return -1
	}
	i, k, u := idle.ns100(), kernel.ns100(), user.ns100()
	if !s.primed || i < s.prevIdle || k < s.prevKernel || u < s.prevUser {
		s.prevIdle, s.prevKernel, s.prevUser, s.primed = i, k, u, true
		return -1
	}
	idleDelta := i - s.prevIdle
	totalDelta := (k - s.prevKernel) + (u - s.prevUser)
	s.prevIdle, s.prevKernel, s.prevUser = i, k, u
	return loadPercent(idleDelta, totalDelta)
}
