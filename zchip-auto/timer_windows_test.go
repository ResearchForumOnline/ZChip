//go:build windows

package main

import (
	"testing"
	"time"
)

func TestCounterDuration(t *testing.T) {
	for _, sample := range []struct {
		start, end, hz int64
		want           time.Duration
	}{
		{0, 100, 10_000_000, 10 * time.Microsecond},
		{1 << 60, (1 << 60) + 7, 10_000_000, 700 * time.Nanosecond},
		{900, 900, 10_000_000, 0},
		{901, 900, 10_000_000, 0},
		{-1, 800, 10_000_000, 0},
		{1, 9, -1, 0},
		{1, 9, 0, 0},
	} {
		if got := counterDuration(sample.start, sample.end, sample.hz); got != sample.want {
			t.Errorf("got %s for %+v", got, sample)
		}
	}
	if tickFrequency <= 0 {
		t.Fatal("Performance counter unavailable")
	}
}

func TestWindowsShortMeasurements(t *testing.T) {
	start := startMeasurement()
	for i := 0; i < 50; i++ {
		if start.elapsed() > 0 {
			return
		}
	}
	t.Fatal("Performance counter did not advance")
}
