package main

// Benchmark mode: the before/after measurement on the user's own
// machine (ARCHITECTURE.md sections 2.2 and 6).
//
// Method follows the performance contract: one warm-up, then the
// median of 11 runs, same machine, both arms in the same table.
// Results are written to calibration.json, which is the router's
// local evidence: a certificate from the lab is never enough on its
// own — this machine must also confirm the win (router contract,
// point 2).
//
// The two workloads are the ones this skeleton can measure honestly
// today:
//   - vault scrub over a packed V14 word stream, against a SHA-256
//     pass over the same bytes (the classical control);
//   - a pack5 dot product computed from stored V14 words, against a
//     naive scalar dot over the plain values (the naive control).
//
// The dot arm is an in-app calibration harness, not Brady's compiled
// kernel; certificates for the real kernels come only from ZChip
// Code measurements (P8 and successors). Bench mode never invents a
// win: a calibration win is recorded only when the measured median
// actually beats the control's.

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// BenchResult is one workload's pair of medians.
type BenchResult struct {
	Workload  string
	ZChipMs   float64 // median, ZChip-path arm
	ControlMs float64 // median, classical/naive control arm
	Control   string
	Win       bool
	Detail    string
}

func medianDuration(ds []time.Duration) float64 {
	s := append([]time.Duration{}, ds...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	return float64(s[len(s)/2]) / float64(time.Millisecond)
}

// timeMedian runs fn once as warm-up, then 11 timed runs, and
// returns the median in milliseconds.
func timeMedian(fn func()) float64 {
	fn()
	runs := make([]time.Duration, 11)
	for i := range runs {
		start := time.Now()
		fn()
		runs[i] = time.Since(start)
	}
	return medianDuration(runs)
}

// RunBenchmarks executes the benchmark suite and records the
// outcome into calibration.json.
func RunBenchmarks() ([]BenchResult, error) {
	tmp, err := os.MkdirTemp("", "zchip-bench-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	results := []BenchResult{}

	// --- Workload 1: vault scrub vs SHA-256 ---
	const words = 4_000_000
	rng := rand.New(rand.NewSource(42))
	stream := make([]uint16, words)
	for i := range stream {
		stream[i] = Codewords[rng.Intn(32)]
	}
	scrubPath := filepath.Join(tmp, "scrub.bin")
	if err := os.WriteFile(scrubPath, PackWords(stream), 0o644); err != nil {
		return nil, err
	}
	scrubMs := timeMedian(func() {
		data, _ := os.ReadFile(scrubPath)
		ws, err := UnpackWords(data, words)
		if err == nil {
			ScrubWords(ws)
		}
	})
	shaMs := timeMedian(func() { SHA256File(scrubPath) })
	results = append(results, BenchResult{
		Workload:  "vault-scrub",
		ZChipMs:   scrubMs,
		ControlMs: shaMs,
		Control:   "SHA-256 pass over the same bytes",
		Win:       scrubMs < shaMs,
		Detail: fmt.Sprintf("%d words validated/recovered vs whole-file hash only; "+
			"the scrub also repairs damage, the hash only detects it", words),
	})

	// --- Workload 2: pack5 dot from V14 words vs naive scalar dot ---
	const n = 1_000_000
	vals := make([]int8, n)
	wvals := make([]int8, n)
	packed := make([]uint16, n)
	for i := 0; i < n; i++ {
		vals[i] = int8(rng.Intn(31) - 15)
		wvals[i] = int8(rng.Intn(31) - 15)
		w, _ := Pack5(int(vals[i]))
		packed[i] = w
	}
	var sink int64
	naiveMs := timeMedian(func() {
		var acc int64
		for i := 0; i < n; i++ {
			acc += int64(vals[i]) * int64(wvals[i])
		}
		sink = acc
	})
	v14Ms := timeMedian(func() {
		var acc int64
		for i := 0; i < n; i++ {
			v, _ := Unpack5(packed[i])
			acc += int64(v) * int64(wvals[i])
		}
		sink = acc
	})
	_ = sink
	results = append(results, BenchResult{
		Workload:  "zdot",
		ZChipMs:   v14Ms,
		ControlMs: naiveMs,
		Control:   "naive scalar dot over plain values",
		Win:       v14Ms < naiveMs,
		Detail: "in-app calibration harness arm (decode + dot over stored V14 words); " +
			"the certified zdot kernel is a ZChip Code measurement, not this harness",
	})

	// --- Record calibration ---
	cal, err := LoadCalibration()
	if err != nil {
		return results, err
	}
	cal.MachineClass = MachineClass()
	cal.Date = time.Now().Format("2006-01-02")
	for _, r := range results {
		cal.Wins[r.Workload] = r.Win
		cal.Details[r.Workload] = fmt.Sprintf(
			"bench %s: zchip %.3f ms vs %s %.3f ms", cal.Date, r.ZChipMs, r.Control, r.ControlMs)
	}
	if err := SaveCalibration(cal); err != nil {
		return results, err
	}
	return results, nil
}
