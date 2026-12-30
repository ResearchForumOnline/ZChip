//go:build windows && amd64

package archive

import (
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// GetLogicalProcessorInformation reports one mask per physical core.
// Refuse a grouped, restricted or unreadable topology by default.
type processorInfo struct {
	Mask      uintptr
	Kind, Pad uint32
	Payload   [16]byte
}

func availablePhysical() int {
	k := syscall.NewLazyDLL("kernel32.dll")
	current, e := syscall.GetCurrentProcess()
	if e != nil {
		return 0
	}
	var process, system uintptr
	ok, _, _ := k.NewProc("GetProcessAffinityMask").Call(uintptr(current), uintptr(unsafe.Pointer(&process)), uintptr(unsafe.Pointer(&system)))
	if ok == 0 || process != system {
		return 0
	}
	var a [512]processorInfo
	bytes := uint32(unsafe.Sizeof(a))
	ok, _, _ = k.NewProc("GetLogicalProcessorInformation").Call(uintptr(unsafe.Pointer(&a[0])), uintptr(unsafe.Pointer(&bytes)))
	stride := uint32(unsafe.Sizeof(a[0]))
	if ok == 0 || bytes == 0 || bytes > uint32(unsafe.Sizeof(a)) || bytes%stride != 0 {
		return 0
	}
	n := 0
	for _, v := range a[:bytes/stride] {
		if v.Kind == 0 && v.Mask&process != 0 {
			n++
		}
	}
	return n
}

// A four-core topology is eligible for a bounded comparison, not an
// unconditional move to six. All trials require validated unrestricted
// topology, a usable parallel runtime, current headroom and enough data.
func (c *controller) configureCapacity(physical, permitted int) {
	c.sixOK, c.fourCore = false, false
	if c.profile != 0 || c.cores < 4 || c.cores > 64 || physical < 4 || physical > c.cores || permitted < 4 {
		return
	}
	if c.cores < 6 {
		c.sixOK = true
		c.fourCore = true
		return
	}
	// Six or more logical processors still require six physical cores
	// unless a four-core host was explicitly confirmed by the topology.
	if physical >= 6 && permitted >= 6 {
		c.sixOK = true
		return
	}
	if physical == 4 && permitted >= 4 {
		c.sixOK = true
		c.fourCore = true
	}
}
func (c *controller) checkCapacity() {
	c.configureCapacity(availablePhysical(), min(c.cores, runtime.GOMAXPROCS(0)))
}
func (c *controller) updateSix(next counters, valid bool) {
	if !c.sixOK || !valid || next.ram < 1536 {
		c.still = 0
		return
	}
	a := c.prev
	four := int64(0)
	if c.fourCore {
		four = 1
	}
	ok, e := checked("spare_six", int64(c.cores), int64(next.system-a.system), int64(next.idle-a.idle), int64(next.own-a.own), next.ram, four)
	if e != nil || ok != 1 {
		c.still = 0
		return
	}
	c.still = min(c.still+1, 10)
}

type sampleWindow struct {
	Workers, Blocks, Literal            int
	TimeUS, CPUUS, GapUS, Input, Output int64
}
type comparisonReport struct {
	Result  string
	Windows [3]sampleWindow
}
type comparison struct {
	result    *comparisonReport
	phase, at int
	force     bool
	start     counters
	last      time.Time
	clock     func() time.Time
}

const cohort = 24

func (t *comparison) boundary(c *controller, active, sent, remaining int) bool {
	if t.phase == 0 {
		// On a four-core host two 110 ms samples cover more time than
		// three regular samples and reduce accounting jitter from Windows.
		need := 3
		if c.fourCore {
			need = 2
		}
		return c.valid && c.still >= need && active == 4 && remaining >= 96
	}
	return t.phase <= 3 && sent-t.at >= cohort
}
func (t *comparison) output(b *block) {
	if t.phase < 1 || t.phase > 3 {
		return
	}
	a := &t.result.Windows[t.phase-1]
	a.Blocks++
	a.Input += int64(len(b.data))
	a.Output += int64(b.packedSize())
	if b.plain {
		a.Literal++
	}
	now := t.clock()
	a.GapUS = max(a.GapUS, now.Sub(t.last).Microseconds())
	t.last = now
}
func (a sampleWindow) beats(b sampleWindow) bool {
	if a.Workers != 6 || b.Workers != 4 || !a.complete() || !b.complete() {
		return false
	}
	v, e := checked("wins_against_four", b.TimeUS, a.TimeUS, b.CPUUS, a.CPUUS, b.GapUS, a.GapUS, b.Output, a.Output, int64(b.Literal), int64(a.Literal))
	return e == nil && v == 1
}
func (a sampleWindow) complete() bool {
	return a.Blocks == cohort && a.Input == cohort*normalBlock && a.Output > 0 && a.Output < 2*a.Input && a.TimeUS > 0 && a.TimeUS < 3000000 && a.CPUUS > 0 && a.GapUS >= 0 && a.GapUS <= a.TimeUS
}
func (t *comparison) reject(why string) { t.phase = 5; t.result.Result = why }
func (t *comparison) step(c *controller, block int) {
	t.force = true
	now := c.read()
	if !now.valid || now.ram < 1536 || !c.valid || c.still == 0 {
		t.reject("Capacity unavailable")
		return
	}
	if t.phase > 0 {
		a := &t.result.Windows[t.phase-1]
		if now.own < t.start.own || now.own-t.start.own > 1000000000 {
			t.reject("Invalid CPU measurement")
			return
		}
		a.TimeUS = now.when.Sub(t.start.when).Microseconds()
		a.CPUUS = int64(now.own-t.start.own) / 10
		if !a.complete() {
			t.reject("Insufficient measurement")
			return
		}
	}
	if t.phase == 3 {
		v := t.result.Windows
		if v[1].beats(v[0]) && v[1].beats(v[2]) {
			t.phase = 4
			t.result.Result = "Six passed both comparisons"
		} else {
			t.reject("Four retained after comparison")
		}
		return
	}
	t.at = block
	t.phase++
	t.start = now
	t.last = now.when
	t.clock = c.now
	a := &t.result.Windows[t.phase-1]
	a.Workers = 4
	if t.phase == 2 {
		a.Workers = 6
	}
	t.result.Result = "Comparing throughput"
}
func (t *comparison) plan(c *controller, n int, w, reason string) (int, string, string) {
	t.force = false
	if t.phase >= 1 && t.phase <= 4 {
		if !c.valid || c.still == 0 || n != 4 {
			t.reject("Reduced after load changed")
			return n, w, t.result.Result
		}
		switch t.phase {
		case 1, 3:
			return 4, "normal", "Measuring four workers"
		case 2:
			return 6, "normal", "Trying six on this file"
		case 4:
			return 6, "normal", "Six measured faster"
		}
	}
	return n, w, reason
}
