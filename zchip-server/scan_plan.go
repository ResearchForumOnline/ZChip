package main

import (
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

// File scans only. A process may have one parallel group, including its
// caller. Concurrent scans take the ordinary serial path without waiting.
// The plan holds neither model bytes nor routing or calibration settings.
type packedFilePlan struct {
	busy    atomic.Bool
	workers int // only read or written by the current owner of busy
}

var localFileScans packedFilePlan

const (
	maxScanWorkers   = 4
	scanProbeWords   = 256 << 10
	minScanFileBytes = 7 << 20 // amortise a probe over at least four full raw blocks
)

// The caller has already checked the packed length and high padding bits.
// All mixed layouts, repair writes and post-repair checks stay serial.
func (p *packedFilePlan) scan(data []byte, n, fileBytes int) VaultCounters {
	if fileBytes < minScanFileBytes || n < scanProbeWords || !p.busy.CompareAndSwap(false, true) {
		return packedLayout{}.scan(data, n, nil)
	}
	defer p.busy.Store(false)
	limit := min(maxScanWorkers, runtime.GOMAXPROCS(0))
	var prefix VaultCounters
	if p.workers == 0 && limit > 1 {
		// The first scan of the prefix is our actual serial result for it.
		// The trial can never override that count or omit later words.
		const size = scanProbeWords / 4 * 7
		sample := data[:size:size]
		p.workers, prefix = chooseScanWorkers(limit, func(k int) (VaultCounters, time.Duration) {
			start := startMeasurement()
			c := scanUniformChunks(sample, scanProbeWords, k)
			return c, start.elapsed()
		})
		data, n = data[size:], n-scanProbeWords
	}
	k := approvedScanWorkers(p.workers, limit, n)
	prefix.add(scanUniformChunks(data, n, k))
	return prefix
}

// Compare both orders and stop on the first loss. Require identical
// counters and at least 20% less elapsed time on both pairs. Decline on
// a slow or unreliable clock, high local contention, or disagreement.
func chooseScanWorkers(limit int, measure func(int) (VaultCounters, time.Duration)) (int, VaultCounters) {
	// The actual serial result is always retained, including on an
	// evaluator error or a timer discontinuity. Only Go reads model bytes.
	ref, first := measure(1)
	elapsed := [4]int64{int64(first)}
	equal := [4]int64{1}
	for done := 1; done <= len(elapsed); done++ {
		next, err := ZMathCall("scan_probe", []int64{int64(limit)}, elapsed[:done], equal[:done])
		if err != nil || next == 0 {
			break
		}
		if next == -1 && done == len(elapsed) && limit >= 2 && limit <= maxScanWorkers {
			return limit, ref
		}
		if done == len(elapsed) || next < 1 || next > int64(limit) || next > maxScanWorkers {
			break
		}
		c, duration := measure(int(next))
		if c == ref {
			equal[done] = 1
		}
		elapsed[done] = int64(duration)
	}
	return 1, ref
}

func approvedScanWorkers(approved, limit, words int) int {
	k, err := ZMathCall("scan_workers", []int64{int64(approved), int64(limit), int64(words), scanProbeWords})
	if err != nil || k < 2 || k > int64(limit) || k > maxScanWorkers || k != int64(approved) {
		return 1
	}
	return int(k)
}

// Split only on whole seven-byte groups. The last piece owns any tail.
// Each call uses the unchanged scalar/lookup decoder and writes a single
// private result. Wait before reducing counts or reusing the read buffer.
func scanUniformChunks(data []byte, n, workers int) VaultCounters {
	if workers == 1 {
		return packedLayout{}.scan(data, n, nil)
	}
	width := n / workers &^ 3
	size := width / 4 * 7
	var part [maxScanWorkers]VaultCounters
	var done sync.WaitGroup
	done.Add(workers - 1)
	for i := 1; i < workers; i++ {
		begin, end, words := i*size, (i+1)*size, width
		if i == workers-1 {
			end, words = len(data), n-i*width
		}
		go func() {
			part[i] = packedLayout{}.scan(data[begin:end:end], words, nil)
			done.Done()
		}()
	}
	total := packedLayout{}.scan(data[:size:size], width, nil)
	done.Wait()
	for i := 1; i < workers; i++ {
		total.add(part[i])
	}
	return total
}
