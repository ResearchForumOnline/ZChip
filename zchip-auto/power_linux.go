//go:build linux

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// readPower reads /sys/class/power_supply: any battery discharging
// means the machine is on battery.
func readPower() PowerState {
	st := PowerState{BatteryPct: -1}
	entries, err := filepath.Glob("/sys/class/power_supply/*")
	if err != nil {
		return st
	}
	for _, e := range entries {
		typ := readTrim(filepath.Join(e, "type"))
		switch typ {
		case "Battery":
			if readTrim(filepath.Join(e, "status")) == "Discharging" {
				st.OnBattery = true
			}
			if capStr := readTrim(filepath.Join(e, "capacity")); capStr != "" {
				if pct, err := strconv.Atoi(capStr); err == nil {
					if st.BatteryPct < 0 || pct < st.BatteryPct {
						st.BatteryPct = pct
					}
				}
			}
		}
	}
	return st
}

func readTrim(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// loadSampler computes busy percentage from /proc/stat deltas.
type loadSampler struct {
	prevIdle  uint64
	prevTotal uint64
	primed    bool
}

func newLoadSampler() *loadSampler { return &loadSampler{} }

func (s *loadSampler) Pct() int {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return -1
	}
	var idle, total uint64
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "cpu ") {
			continue
		}
		fields := strings.Fields(line)[1:]
		if len(fields) < 4 {
			return -1
		}
		// Linux already includes guest times in user and nice.
		for i, f := range fields[:min(8, len(fields))] {
			v, err := strconv.ParseUint(f, 10, 64)
			if err != nil || v > ^uint64(0)-total {
				return -1
			}
			total += v
			if i == 3 || i == 4 { // idle + iowait
				idle += v
			}
		}
		break
	}
	if !s.primed || total <= s.prevTotal || idle < s.prevIdle {
		s.prevIdle, s.prevTotal, s.primed = idle, total, true
		return -1
	}
	idleDelta := idle - s.prevIdle
	totalDelta := total - s.prevTotal
	s.prevIdle, s.prevTotal = idle, total
	return loadPercent(idleDelta, totalDelta)
}
