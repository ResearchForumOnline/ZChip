//go:build !linux && !windows

package main

// Fallback platform (e.g. macOS in this skeleton): power and load
// are reported as unknown/AC and zero load, so the pause rules never
// trigger spuriously. Real readers are a per-OS follow-up; the
// status page shows the values as unknown rather than inventing
// them.

func readPower() PowerState { return PowerState{BatteryPct: -1} }

type loadSampler struct{}

func newLoadSampler() *loadSampler { return &loadSampler{} }

func (s *loadSampler) Pct() int { return 0 }
