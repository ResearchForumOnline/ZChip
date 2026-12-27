package main

import (
	"bytes"
	"runtime"
	"testing"
	"time"
)

func TestFileProbeDecision(t *testing.T) {
	want := VaultCounters{Valid: 256, Detected: 2, Rejected: 1, Recovered: 1}
	want.ByCodebook[0] = CodebookCounters{Valid: 256, Detected: 2, Rejected: 1, Recovered: 1}
	for _, tc := range []struct {
		name             string
		micros           []int
		diverge, workers int
	}{
		{"both orders", []int{100, 80, 79, 100}, -1, 4},
		{"insufficient win", []int{100, 81}, -1, 1},
		{"lost reverse", []int{100, 60, 120, 100}, -1, 1},
		{"changed split", []int{100, 60, 70}, 2, 1},
		{"changed control", []int{100, 60, 70, 100}, 3, 1},
		{"bad clock", []int{0}, -1, 1},
		{"slow probe", []int{1500, 600}, -1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			workers, got := chooseScanWorkers(4, func(k int) (VaultCounters, time.Duration) {
				i := calls
				calls++
				if i >= len(tc.micros) || k != [4]int{1, 4, 4, 1}[i] {
					t.Fatalf("probe %d workers %d", i, k)
				}
				c := want
				if i == tc.diverge {
					c.ByCodebook[1].Rejected++
				}
				return c, time.Duration(tc.micros[i]) * time.Microsecond
			})
			if workers != tc.workers || calls != len(tc.micros) || got != want {
				t.Fatalf("workers %d calls %d prefix %+v", workers, calls, got)
			}
		})
	}
}

func TestUniformChunkBoundaries(t *testing.T) {
	for k := 2; k <= maxScanWorkers; k++ {
		for tail := 0; tail < 4; tail++ {
			words := make([]uint16, scanProbeWords+128+tail)
			for i := range words {
				words[i] = Codewords[(i*29+17)%32]
			}
			step := len(words) / k &^ 3
			for boundary := step; boundary <= len(words)-4; boundary += step {
				for j := -4; j < 4; j++ {
					words[boundary+j] ^= []uint16{1, 3, 7, 0}[(j+4)&3]
				}
			}
			words[0] ^= 3
			words[len(words)-1] ^= 7
			packed := PackWords(words)
			before := bytes.Clone(packed)
			want := ScrubWords(words)
			if got := scanUniformChunks(packed, len(words), k); got != want || !bytes.Equal(before, packed) {
				t.Fatalf("workers %d tail %d got %+v, want %+v", k, tail, got, want)
			}
		}
	}
}

func TestFileProbeFallbackAndConcurrency(t *testing.T) {
	words := make([]uint16, 2*scanProbeWords+3)
	for i := range words {
		words[i] = Codewords[i%32]
	}
	for _, i := range []int{0, scanProbeWords - 1, scanProbeWords, len(words) - 1} {
		words[i] ^= 3
	}
	words[len(words)-2] ^= 7
	data := PackWords(words)
	before := bytes.Clone(data)
	want := ScrubWords(words)
	var p packedFilePlan
	if got := p.scan(data, len(words), len(data)); got != want || p.workers != 0 {
		t.Fatal("small file started probe")
	}
	p.busy.Store(true)
	if got := p.scan(data, len(words), minScanFileBytes); got != want || p.workers != 0 || !p.busy.Load() {
		t.Fatal("busy probe blocked or stolen")
	}
	p.busy.Store(false)
	done := make(chan VaultCounters, 8)
	for i := 0; i < cap(done); i++ {
		go func() { done <- p.scan(data, len(words), minScanFileBytes) }()
	}
	for i := 0; i < cap(done); i++ {
		if got := <-done; got != want {
			t.Fatalf("concurrent counters %+v, want %+v", got, want)
		}
	}
	k := p.workers
	if p.busy.Load() || k > min(maxScanWorkers, runtime.GOMAXPROCS(0)) || (k < 1 && runtime.GOMAXPROCS(0) > 1) {
		t.Fatalf("bad plan %d", k)
	}
	if got := p.scan(data, len(words), minScanFileBytes); got != want || p.workers != k || !bytes.Equal(data, before) {
		t.Fatal("changed bytes, decision or counts")
	}
}
