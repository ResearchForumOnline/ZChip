package main

// Power and load sensing for the pause rules (ARCHITECTURE.md
// section 5.4): background work pauses on battery and under load.
// The per-OS readers live in power_linux.go / power_windows.go /
// power_other.go behind these two functions and the loadSampler
// type, which every platform file provides.

// PowerState is the machine's power situation.
type PowerState struct {
	OnBattery  bool
	BatteryPct int // -1 when unknown or not present
}

// PauseReason explains why background work is or is not paused.
type PauseReason string

const (
	PauseNone    PauseReason = ""
	PauseOff     PauseReason = "off switch is off"
	PauseBattery PauseReason = "on battery"
	PauseLoad    PauseReason = "system under load"
	PauseUnknown PauseReason = "waiting for a CPU reading"
)

// A burst over 70% pauses immediately. Resume after two normal samples,
// so background checks do not repeatedly wake up during an interactive job.
func backgroundPause(off bool, p PowerState, previous, current int) PauseReason {
	reason, err := ZMathCall("background_pause", []int64{zmathTruth(off), zmathTruth(p.OnBattery)}, []int64{int64(previous), int64(current)})
	if err != nil {
		return PauseUnknown
	}
	switch reason {
	case 0:
		return PauseNone
	case 1:
		return PauseOff
	case 2:
		return PauseBattery
	case 3:
		return PauseLoad
	default:
		return PauseUnknown
	}
}

// Missing or inconsistent CPU counters must not masquerade as an idle PC.
func loadPercent(idle, total uint64) int {
	pct, err := ZMathCall("load_percent", []int64{int64(idle), int64(total)})
	if err != nil || pct < 0 || pct > 100 {
		return -1
	}
	return int(pct)
}
