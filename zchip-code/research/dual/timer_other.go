//go:build !windows

package main

import "time"

type measurement struct{ start time.Time }

func startMeasurement() measurement          { return measurement{start: time.Now()} }
func (m measurement) elapsed() time.Duration { return time.Since(m.start) }

const clockName = "time.Since"
