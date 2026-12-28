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
		if readTrim(filepath.Join(e, "type")) != "Battery" {
			continue
		}
		pct, err := strconv.Atoi(readTrim(filepath.Join(e, "capacity")))
		if err != nil {
			pct = -1
		}
		st = batteryReading(st, readTrim(filepath.Join(e, "status")) == "Discharging", pct)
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

// A read failure must break the sample window, just like a malformed row.
type loadSampler struct{ window cpuWindow }

func newLoadSampler() *loadSampler { return &loadSampler{} }

func (s *loadSampler) Pct() int {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return s.window.observe(linuxTimes, nil)
	}
	return s.window.observe(linuxTimes, linuxCPUFields(data))
}
