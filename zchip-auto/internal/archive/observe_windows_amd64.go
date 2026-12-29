//go:build windows && amd64

package archive

import (
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// These are aggregate accounting counters and the time spent in this process.
// We do not enumerate processes or sample input devices, windows or file names.
var systemClock = syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemTimes")
var memoryCounter = syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

type memoryReport struct {
	Length, Load                                                                       uint32
	Physical, Available, PageTotal, PageAvailable, Virtual, VirtualAvailable, Extended uint64
}

func availableRAM() int64 {
	var v memoryReport
	v.Length = uint32(unsafe.Sizeof(v))
	ok, _, _ := memoryCounter.Call(uintptr(unsafe.Pointer(&v)))
	if ok == 0 || v.Physical == 0 || v.Available > v.Physical {
		return -1
	}
	return int64(v.Available >> 20)
}

type counters struct {
	when              time.Time
	system, idle, own uint64
	ram               int64
	valid             bool
}

func timeUnits(f syscall.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
func observe() counters {
	now := time.Now()
	var idle, kernel, user, created, exited, k, u syscall.Filetime
	ok, _, _ := systemClock.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	h, e := syscall.GetCurrentProcess()
	if ok == 0 || e != nil || syscall.GetProcessTimes(h, &created, &exited, &k, &u) != nil {
		return counters{when: now, ram: -1}
	}
	return counters{when: now, system: timeUnits(kernel) + timeUnits(user), idle: timeUnits(idle), own: timeUnits(k) + timeUnits(u), ram: availableRAM(), valid: true}
}
func outside(a, b counters, cores int) (int, bool) {
	if !a.valid || !b.valid || b.system <= a.system || b.idle < a.idle || b.own < a.own || cores < 1 || cores > 64 {
		return 1000, false
	}
	sys, idle, own := b.system-a.system, b.idle-a.idle, b.own-a.own
	if sys >= 1000000000000 || idle > sys || own > 2*sys {
		return 1000, false
	}
	v, e := checked("outside_pressure", int64(cores), int64(sys), int64(idle), int64(own))
	if e != nil || v < 0 || v > 1000 {
		return 1000, false
	}
	return v, true
}
func newController(profile int) *controller {
	c := &controller{profile: profile, cores: runtime.NumCPU(), read: observe, now: time.Now}
	c.prev = c.read()
	c.checkCapacity()
	return c
}
