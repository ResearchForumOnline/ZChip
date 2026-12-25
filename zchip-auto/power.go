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
)

// backgroundPause applies the section 5.4 rules to background work
// (vault scrubbing, recalibration): pause on any battery use, and
// pause under sustained load. The service samples load over time;
// this function judges one sample set.
func backgroundPause(off bool, p PowerState, loadPct int) PauseReason {
	if off {
		return PauseOff
	}
	if p.OnBattery {
		return PauseBattery
	}
	if loadPct > 70 {
		return PauseLoad
	}
	return PauseNone
}
