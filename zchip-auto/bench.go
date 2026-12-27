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
// The paired packed-scan trials compare equivalent word counters on clean
// and sparsely damaged buffers. The streamed file vs hash measurement
// compares different operations, and cannot authorise routing.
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
	Workload  string  `json:"workload"`
	ZChipMs   float64 `json:"zchip_ms"`
	ControlMs float64 `json:"control_ms"`
	Control   string  `json:"control"`
	Win       bool    `json:"win"`
	Detail    string  `json:"detail"`
	shape     string
}

func medianDuration(ds []time.Duration) float64 {
	if len(ds) == 0 {
		return 0
	}
	for _, d := range ds {
		if d <= 0 {
			return 0
		}
	}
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
		start := startMeasurement()
		fn()
		runs[i] = start.elapsed()
	}
	return medianDuration(runs)
}

// RunBenchmarks executes the benchmark suite and records the
// outcome into calibration.json.
func RunBenchmarks() ([]BenchResult, error) { return runBenchmarks(&Health{}) }

func runBenchmarks(health *Health) ([]BenchResult, error) {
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
	clean := PackWords(stream)
	for _, damaged := range []bool{false, true} {
		data := clean
		if damaged {
			for i := 0; i < words; i += 1000 {
				stream[i] ^= 3
			}
			data = PackWords(stream)
		}
		result, err := benchPacked(data, words, damaged)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	if err := os.WriteFile(scrubPath, clean, 0o600); err != nil {
		return nil, err
	}
	// A failed read can look exceptionally fast. Never record it as a win.
	var runErr error
	scrubMs := timeMedian(func() {
		counts, err := ScanPackedFile(scrubPath, words)
		if err != nil {
			runErr = err
			return
		}
		if counts.Valid != words {
			runErr = fmt.Errorf("benchmark input failed validation")
		}
	})
	shaMs := timeMedian(func() {
		if n, err := SHA256File(scrubPath); err != nil || n != int64(len(clean)) {
			if err == nil {
				err = fmt.Errorf("short hash read")
			}
			runErr = err
		}
	})
	if runErr != nil {
		return nil, runErr
	}
	results = append(results, BenchResult{
		Workload:  "vault-scrub",
		shape:     fmt.Sprintf("scrub %d packed V14 words", words),
		ZChipMs:   scrubMs,
		ControlMs: shaMs,
		Control:   "SHA-256 pass over the same bytes",
		Win:       false,
		Detail:    fmt.Sprintf("%d words checked read-only. SHA-256 computes a digest of the same bytes. These are different tasks.", words),
	})

	// Workload 2 decodes zchip-offset16 V14 words for the local dot product.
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
	var plainSum, storedSum int64
	naiveMs := timeMedian(func() {
		var acc int64
		for i := 0; i < n; i++ {
			acc += int64(vals[i]) * int64(wvals[i])
		}
		plainSum = acc
	})
	v14Ms := timeMedian(func() {
		var acc int64
		for i := 0; i < n; i++ {
			v, _ := Unpack5(packed[i])
			acc += int64(v) * int64(wvals[i])
		}
		storedSum = acc
	})
	if plainSum != storedSum {
		return nil, fmt.Errorf("benchmark dot products disagree")
	}
	results = append(results, BenchResult{
		Workload:  "zdot",
		shape:     fmt.Sprintf("pack5 dot product, %d elements", n),
		ZChipMs:   v14Ms,
		ControlMs: naiveMs,
		Control:   "naive scalar dot over plain values",
		Win:       v14Ms > 0 && v14Ms < naiveMs,
		Detail: "in-app calibration harness arm (decode + dot over stored V14 words); " +
			"the certified zdot kernel is a ZChip Code measurement, not this harness",
	})

	// A missing or unresolved interval must never win or replace a valid calibration.
	for _, r := range results {
		if r.ZChipMs <= 0 || r.ControlMs <= 0 {
			return nil, fmt.Errorf("Timer could not resolve %s. Prior calibration was kept. Run the benchmarks again.", r.Workload)
		}
	}

	// --- Record calibration ---
	cal, err := safeCalibration(health)
	if err != nil {
		return results, err
	}
	if cal.MachineClass != MachineClass() {
		// Never relabel another machine's recorded wins as this one's.
		cal = &Calibration{MachineClass: MachineClass(), Wins: map[string]bool{}, Details: map[string]string{}}
	}
	if cal.Workloads == nil {
		cal.Workloads = map[string]string{}
	}
	cal.Results = results
	cal.Date = time.Now().Format("2006-01-02")
	for _, r := range results {
		cal.Wins[r.Workload] = r.Win && r.Workload != "vault-scrub" && r.Workload != "zdot"
		cal.Workloads[r.Workload] = r.shape
		cal.Details[r.Workload] = fmt.Sprintf(
			"bench %s: zchip %.3f ms vs %s %.3f ms", cal.Date, r.ZChipMs, r.Control, r.ControlMs)
	}
	if err := SaveCalibration(cal); err != nil {
		return results, err
	}
	return results, nil
}
