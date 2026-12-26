package main

import (
	"fmt"
	"time"
)

// Same bytes, same counters. Alternate the first method to distribute
// order effects. Every timed result is checked outside the timed region.
func benchPacked(data []byte, n int, damaged bool) (BenchResult, error) {
	label := "packed-clean"
	recoverable := int64(0)
	if damaged {
		label = "packed-sparse"
		recoverable = int64((n + 999) / 1000)
	}
	direct := func() (VaultCounters, error) { return ScanPackedV14(data, n) }
	reference := func() (VaultCounters, error) {
		ws, err := UnpackWords(data, n)
		if err != nil {
			return VaultCounters{}, err
		}
		return ScrubWords(ws), nil
	}
	methods := []func() (VaultCounters, error){direct, reference}
	var samples [2][]time.Duration
	for pair := -1; pair < 11; pair++ {
		var scores [2]VaultCounters
		for i := 0; i < 2; i++ {
			m := i ^ (pair & 1)
			start := startMeasurement()
			c, err := methods[m]()
			dt := start.elapsed()
			if err != nil {
				return BenchResult{}, err
			}
			if pair >= 0 {
				samples[m] = append(samples[m], dt)
			}
			scores[m] = c
		}
		c := scores[0]
		if c != scores[1] || c.Rejected != 0 || c.Detected != recoverable || c.Recovered != recoverable || c.Valid != int64(n)-recoverable {
			return BenchResult{}, fmt.Errorf("inconsistent validation counts for %s", label)
		}
	}
	z, control := medianDuration(samples[0]), medianDuration(samples[1])
	shape := fmt.Sprintf("%d uniform V14 words, %d two-bit errors", n, recoverable)
	return BenchResult{Workload: label, ZChipMs: z, ControlMs: control, Control: "Unpack then check", Win: z > 0 && z < control, Detail: shape + ". Both methods returned identical counts in memory. File reads and writes are excluded.", shape: shape}, nil
}
