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
	k := p.workers
	if n < scanProbeWords || k < 2 || k > limit {
		k = 1
	}
	prefix.add(scanUniformChunks(data, n, k))
	return prefix
}

// Compare both orders and stop on the first loss. Require identical
// counters and at least 20% less elapsed time on both pairs. Decline on
// a slow or unreliable clock, high local contention, or disagreement.
func chooseScanWorkers(limit int, measure func(int) (VaultCounters, time.Duration)) (int, VaultCounters) {
	var reference VaultCounters
	var spent time.Duration
	for pair := 0; pair < 2; pair++ {
		var dt [2]time.Duration
		for i := 0; i < 2; i++ {
			arm := i ^ (pair & 1)
			c, elapsed := measure([2]int{1, limit}[arm])
			if pair == 0 && i == 0 {
				reference = c
			}
			if c != reference || elapsed <= 0 || elapsed > 2*time.Millisecond-spent {
				return 1, reference
			}
			spent += elapsed
			dt[arm] = elapsed
		}
		if 5*dt[1] > 4*dt[0] {
			return 1, reference
		}
	}
	return limit, reference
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
