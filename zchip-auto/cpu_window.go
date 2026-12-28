package main

import (
	"bytes"
	"strconv"
)

const (
	windowsTimes int64 = 1
	linuxTimes   int64 = 2
)

type cpuWindow struct {
	kind     int64
	previous []int64
}

// Keep the small native counter window private to one sampler. Read
// failures are supplied as empty slices, never as fabricated zero ticks.
func (w *cpuWindow) observe(kind int64, counters []int64) int {
	if w.kind != kind {
		w.previous = nil
	}
	result, err := ZMathCall("cpu_window", []int64{kind}, w.previous, counters)
	if err != nil || result < -1 || result > 100 {
		*w = cpuWindow{}
		return -1
	}
	w.kind = kind
	w.previous = append(w.previous[:0], counters...)
	return int(result)
}

// Only the aggregate row at the start of /proc/stat is relevant. Parsing
// stays portable so Linux and Windows fixtures exercise the same adapter.
func linuxCPUFields(data []byte) []int64 {
	row, _, _ := bytes.Cut(data, []byte{'\n'})
	fields := bytes.Fields(row)
	if len(fields) < 5 || !bytes.Equal(fields[0], []byte("cpu")) {
		return nil
	}
	fields = fields[1:min(len(fields), 9)]
	counts := make([]int64, len(fields))
	for i, raw := range fields {
		value, err := strconv.ParseUint(string(raw), 10, 63)
		if err != nil {
			return nil
		}
		counts[i] = int64(value)
	}
	return counts
}

// One sample may include multiple power supplies. Never carry a prior
// interval's battery flag into the next call to readPower.
func batteryReading(st PowerState, discharging bool, percent int) PowerState {
	var was, now int64
	if st.OnBattery {
		was = 1
	}
	if discharging {
		now = 1
	}
	code, err := ZMathCall("battery_sample", []int64{int64(st.BatteryPct), was, int64(percent), now})
	if err != nil || code < 0 || code > 357 || code&255 > 101 {
		return PowerState{OnBattery: st.OnBattery || discharging, BatteryPct: -1}
	}
	return PowerState{OnBattery: code&256 != 0, BatteryPct: int(code&255) - 1}
}
