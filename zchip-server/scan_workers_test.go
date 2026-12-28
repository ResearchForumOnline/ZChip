package main

import (
	"math"
	"testing"
	"time"
)

func TestZMathScanProbe(t *testing.T) {
	ref := VaultCounters{Valid: 33, Rejected: 4}
	for _, tc := range []struct {
		name    string
		elapsed []int64
		want    int
	}{
		{"exact threshold", []int64{100, 80, 80, 100}, 4},
		{"exact budget", []int64{600000, 400000, 400000, 600000}, 4},
		{"late budget", []int64{600000, 400000, 400000, 600001}, 1},
		{"reverse misses", []int64{100, 70, 81, 100}, 1},
		{"bad clock", []int64{100, 70, -1}, 1},
		{"overflow", []int64{100, math.MaxInt64}, 1},
		{"overflow first", []int64{math.MaxInt64}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := 0
			got, first := chooseScanWorkers(4, func(workers int) (VaultCounters, time.Duration) {
				if called >= len(tc.elapsed) || workers != [4]int{1, 4, 4, 1}[called] {
					t.Fatalf("unexpected sample %d (%d workers)", called, workers)
				}
				dt := tc.elapsed[called]
				called++
				return ref, time.Duration(dt)
			})
			if got != tc.want || first != ref || called != len(tc.elapsed) {
				t.Fatalf("got %d workers, calls %d prefix %+v", got, called, first)
			}
		})
	}
}

func TestZMathScanLimits(t *testing.T) {
	for approved := -1; approved <= 6; approved++ {
		for limit := 1; limit <= 8; limit++ {
			for _, words := range []int{0, scanProbeWords - 1, scanProbeWords, scanProbeWords + 1} {
				expected := 1
				if approved >= 2 && approved <= 4 && approved <= limit && words >= scanProbeWords {
					expected = approved
				}
				if got := approvedScanWorkers(approved, limit, words); got != expected {
					t.Fatalf("approved=%d limit=%d n=%d got %d want %d", approved, limit, words, got, expected)
				}
			}
		}
	}
	for _, equal := range [][]int64{{}, {1, 1, 1}, {1, 1, 1, 0}, {0, 1, 1, 1}, {1, 2, 1, 1}} {
		result, err := ZMathCall("scan_probe", []int64{4}, []int64{100, 40, 40, 100}, equal)
		if err != nil || result != 0 {
			t.Fatal("unreliable agreement accepted", equal, result, err)
		}
	}
}

func BenchmarkZMathCompleteScanProbe(b *testing.B) {
	for i := 0; i < b.N; i++ {
		chooseScanWorkers(4, func(workers int) (VaultCounters, time.Duration) {
			return VaultCounters{Valid: 10}, time.Duration(160 / workers)
		})
	}
}
func BenchmarkZMathCachedPlan(b *testing.B) {
	for i := 0; i < b.N; i++ {
		approvedScanWorkers(4, 4, scanProbeWords)
	}
}
