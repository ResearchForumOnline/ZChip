package main

import (
	"math"
	"testing"
)

func TestNativeCPUReprime(t *testing.T) {
	var cpu cpuWindow
	for i, step := range []struct {
		mode  int64
		ticks []int64
		want  int
	}{
		{windowsTimes, []int64{10, 30, 90}, -1},
		{windowsTimes, []int64{30, 60, 160}, 80}, // kernel includes idle
		{windowsTimes, nil, -1},
		{windowsTimes, []int64{1030, 1060, 160}, -1}, // no stale idle
		{windowsTimes, []int64{1130, 1160, 160}, 0},
		{windowsTimes, []int64{1170, 1180, 200}, -1}, // impossible kernel delta
		{windowsTimes, []int64{1170, 1200, 200}, -1},
		{windowsTimes, []int64{10, 20, 30}, -1}, // clock reset
		{windowsTimes, []int64{10, 45, 105}, 100},
		{windowsTimes, []int64{10, 45, 105}, -1},
		{windowsTimes, []int64{10, math.MaxInt64, math.MaxInt64}, -1},
		{windowsTimes, []int64{1, 2, -1}, -1},
		{linuxTimes, []int64{1, 2, 3, 4, 5}, -1},
		{linuxTimes, []int64{6, 2, 3, 6, 8}, 50}, // idle + I/O wait
		{linuxTimes, []int64{5, 9, 4, 7, 9}, -1}, // per-core rollback, total still rising
		{linuxTimes, []int64{6, 9, 4, 10}, -1},   // layout changed
		{linuxTimes, []int64{7, 9, 4, 13}, 25},
		{linuxTimes, []int64{8, 10, 5}, -1},
		{9, []int64{8, 10, 5}, -1},
	} {
		if got := cpu.observe(step.mode, step.ticks); got != step.want {
			t.Fatalf("step %d: got %d, want %d", i, got, step.want)
		}
	}
}

func TestLinuxCPUSampleDoesNotUseLifetimeAverage(t *testing.T) {
	var cpu cpuWindow
	for _, bad := range []string{"", "cpu0 3 2 1 1", "cpu 1 2", "cpu 1 bad 2 3", "cpu 1 -1 0 120", "cpu 1 2 0 9223372036854775808"} {
		if cpu.observe(linuxTimes, linuxCPUFields([]byte(bad))) != -1 {
			t.Fatalf("invalid row %q", bad)
		}
		first := linuxCPUFields([]byte("cpu 100 50 100 9900 4 0 0 0 99 31\ncpu0 10 1 7 8\n"))
		if len(first) != 8 || cpu.observe(linuxTimes, first) != -1 {
			t.Fatal("failed to establish a clean baseline")
		}
		first[0] = 0 // the sampler must own its baseline
		got := cpu.observe(linuxTimes, linuxCPUFields([]byte("cpu\t130 50 120 9929 4 20 1 0 120 34")))
		if got != 71 {
			t.Fatalf("CPU=%d, expected 71%% and no guest double-counting", got)
		}
	}
}

func TestNativeCPUSamplesExhaustive(t *testing.T) {
	for total := 1; total <= 100; total++ {
		for i := 0; i <= total; i++ {
			idle := int64(i)
			busy := int64(total) - idle
			for _, m := range []int64{windowsTimes, linuxTimes} {
				a, b := []int64{20, 50, 80}, []int64{20 + idle, 50 + idle, 80 + busy}
				if m == linuxTimes {
					a = []int64{10, 20, 30, 40, 50}
					b = []int64{10 + busy, 20, 30, 40 + idle/2, 50 + idle - idle/2}
				}
				var cpu cpuWindow
				cpu.observe(m, a)
				if got := cpu.observe(m, b); got != 100-100*i/total {
					t.Fatalf("mode=%d idle=%d total=%d busy=%d", m, i, total, got)
				}
			}
		}
	}
}

func BenchmarkNativeCPUWindow(b *testing.B) {
	var cpu cpuWindow
	for i := int64(0); i < int64(b.N); i++ {
		cpu.observe(windowsTimes, []int64{30 * i, 40 * i, 60 * i})
	}
}

func TestBatteryReading(t *testing.T) {
	for pct := -1; pct <= 255; pct++ {
		for _, second := range []int{-1, 0, 57, 100, 101, 255} {
			for flags := 0; flags < 4; flags++ {
				first := batteryReading(PowerState{BatteryPct: -1}, flags&1 != 0, pct)
				got := batteryReading(first, flags&2 != 0, second)
				want := -1
				if pct >= 0 && pct <= 100 {
					want = pct
				}
				if second >= 0 && second <= 100 && (want < 0 || second < want) {
					want = second
				}
				if got.BatteryPct != want || got.OnBattery != (flags != 0) {
					t.Fatalf("pct %d second %d flags %d got %+v want %d", pct, second, flags, got, want)
				}
			}
		}
	}
}
