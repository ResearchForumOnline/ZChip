package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"testing"
	"time"
)

// Opt-in research measurement. See zchip-code/results/P22-spec.md for
// the frozen protocol. A single run takes minutes and uses over 3 GB.
const (
	p22Words  = 596_049_920
	p22Bytes  = 1_043_087_360
	p22Faults = 596_050
	p22Seed   = 20261225
	p22Pairs  = 12
)

type p22Trial struct {
	First     string `json:"first"`
	Reference int64  `json:"reference_ns"`
	Direct    int64  `json:"direct_ns"`
}

type p22Case struct {
	Name      string        `json:"case"`
	Expected  VaultCounters `json:"verified_counters"`
	Trials    []p22Trial    `json:"pairs"`
	Reference int64         `json:"reference_median_ns"`
	Direct    int64         `json:"direct_median_ns"`
	Ratio     float64       `json:"reference_over_direct"`
	Wins      int           `json:"direct_paired_wins"`
	Peak      uint64        `json:"max_sampled_go_bytes"`
}

// Generate in blocks of whole seven-byte groups. Keep one full input,
// even when a recovery trial also needs a decoded array and a new output.
func p22Input() []byte {
	rng := rand.New(rand.NewSource(p22Seed))
	words := make([]uint16, 1<<18)
	packed := make([]byte, 0, p22Bytes)
	for remaining := p22Words; remaining > 0; remaining -= len(words) {
		words = words[:min(len(words), remaining)]
		for i := range words {
			words[i] = Codewords[rng.Intn(len(Codewords))]
		}
		packed = append(packed, PackWords(words)...)
	}
	return packed
}

// The same XORs apply and remove the faults. Use int64 for bit offsets so
// the package still compiles on 32-bit targets, which skip this experiment.
func p22Toggle(data []byte) {
	flip := func(bit int64) { data[bit/8] ^= 1 << (bit % 8) }
	for k := int64(0); k < p22Faults; k++ {
		start := (1000*k + k%4) * 14
		flip(start + k%14)
		if k%2 == 1 {
			flip(start + (k+7)%14)
		}
	}
}

func p22Measure(t *testing.T, c *p22Case, data []byte, direct, repair bool) int64 {
	t.Helper()
	debug.FreeOSMemory()
	var counts VaultCounters
	var result []byte
	var err error
	start := time.Now()
	switch {
	case !direct:
		var words []uint16
		words, err = UnpackWords(data, p22Words)
		if err == nil {
			counts = ScrubWords(words)
			if repair {
				result = PackWords(words)
			}
		}
	case repair:
		err = checkPackedSize(data, p22Words)
		if err == nil {
			result = bytes.Clone(data)
			counts = packedLayout{}.scan(data, p22Words, result)
		}
	default:
		counts, err = ScanPackedV14(data, p22Words)
	}
	ns := time.Since(start).Nanoseconds()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	c.Peak = max(c.Peak, stats.Sys-stats.HeapReleased)
	if c.Peak > 4_000_000_000 {
		t.Fatalf("memory budget exceeded: %d bytes", c.Peak)
	}
	if err != nil || counts != c.Expected {
		t.Fatalf("%s direct=%t: %+v, %v", c.Name, direct, counts, err)
	}
	if repair {
		p22Toggle(data)
		ok := bytes.Equal(result, data)
		p22Toggle(data)
		if !ok {
			t.Fatalf("%s direct=%t: repaired bytes differ", c.Name, direct)
		}
	}
	return ns
}

func p22Median(ns []int64) int64 {
	slices.Sort(ns)
	return (ns[len(ns)/2-1] + ns[len(ns)/2]) / 2
}

func TestP22Scale(t *testing.T) {
	if os.Getenv("ZCHIP_LARGE_BENCH") != "1" || strconv.IntSize < 64 {
		t.Skip("requires a 64-bit host and ZCHIP_LARGE_BENCH=1")
	}
	old := runtime.GOMAXPROCS(2)
	defer runtime.GOMAXPROCS(old)
	started := time.Now().UTC()
	data := p22Input()
	if len(data) != p22Bytes {
		t.Fatalf("packed length %d", len(data))
	}
	clean := sha256.Sum256(data)
	cases := []p22Case{{Name: "clean_counts"}, {Name: "sparse_counts"}, {Name: "sparse_recovery"}}
	for i := range cases {
		c := &cases[i]
		repair := i == 2
		var damaged int64
		if i > 0 {
			damaged = p22Faults
			p22Toggle(data)
		}
		c.Expected = VaultCounters{Valid: p22Words - damaged, Detected: damaged, Recovered: damaged}
		c.Expected.ByCodebook[CodebookV14] = CodebookCounters{
			Valid: p22Words - damaged, Detected: damaged, Recovered: damaged,
		}
		p22Measure(t, c, data, false, repair)
		p22Measure(t, c, data, true, repair)
		var reference, direct []int64
		for pair := 1; pair <= p22Pairs; pair++ {
			trial := p22Trial{First: "reference"}
			if pair%2 == 0 {
				trial.First = "direct"
				trial.Direct = p22Measure(t, c, data, true, repair)
				trial.Reference = p22Measure(t, c, data, false, repair)
			} else {
				trial.Reference = p22Measure(t, c, data, false, repair)
				trial.Direct = p22Measure(t, c, data, true, repair)
			}
			reference = append(reference, trial.Reference)
			direct = append(direct, trial.Direct)
			if trial.Direct < trial.Reference {
				c.Wins++
			}
			c.Trials = append(c.Trials, trial)
			t.Logf("%s pair %d reference %.3f s, direct %.3f s", c.Name, pair, float64(trial.Reference)/1e9, float64(trial.Direct)/1e9)
		}
		c.Reference, c.Direct = p22Median(reference), p22Median(direct)
		c.Ratio = float64(c.Reference) / float64(c.Direct)
		if i > 0 {
			p22Toggle(data)
		}
		if sha256.Sum256(data) != clean {
			t.Fatal("input changed during " + c.Name)
		}
	}
	record, err := json.Marshal(map[string]any{
		"study": "P22", "started_utc": started, "finished_utc": time.Now().UTC(),
		"go": runtime.Version(), "os": runtime.GOOS, "arch": runtime.GOARCH,
		"logical_cpus": runtime.NumCPU(), "gomaxprocs": runtime.GOMAXPROCS(0),
		"input": "synthetic uniform V14", "words": p22Words, "packed_bytes": p22Bytes,
		"clean_sha256": fmt.Sprintf("%x", clean), "seed": p22Seed, "warmups_per_arm": 1,
		"damaged_words": p22Faults, "recovery_byte_comparison": "passed on every warm-up and sample",
		"clean_input_checksums": "passed after every case", "cases": cases,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("P22_JSON %s", record)
}
