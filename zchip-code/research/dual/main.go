// Command dual compares two equal-size parity allocations on known erasures.
// Only an explicit -sample argument opens a GGUF, and then only for reading.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"runtime"
	"slices"
)

const seed int64 = 20261227

type trial struct {
	First string `json:"first"`
	XOR   int64  `json:"xor_ns"`
	PQ    int64  `json:"pq_ns"`
}

type timing struct {
	Warmups int     `json:"warmup_pairs"`
	Pairs   []trial `json:"pairs"`
	XOR     int64   `json:"xor_median_ns"`
	PQ      int64   `json:"pq_median_ns"`
	Ratio   float64 `json:"pq_over_xor_median_time"`
	Faster  int     `json:"pq_faster_pairs"`
}

type outcome struct {
	Positions []int  `json:"erased_positions"`
	XOR       string `json:"xor"`
	PQ        string `json:"pq"`
}

type sampleReport struct {
	geometry
	SampleBytes int     `json:"selected_bytes"`
	SHA         string  `json:"selected_sha256"`
	Blocks      []int64 `json:"erased_source_blocks"`
	Result      outcome `json:"in_memory"`
	RestoredSHA string  `json:"pq_restored_sha256"`
}

type report struct {
	Go          string        `json:"go"`
	Platform    string        `json:"platform"`
	Procs       int           `json:"gomaxprocs"`
	Clock       string        `json:"clock"`
	DataBlocks  int           `json:"data_blocks"`
	BlockBytes  int           `json:"block_bytes"`
	ParityBytes int           `json:"parity_bytes_per_method"`
	TableBytes  int           `json:"pq_encoder_table_bytes"`
	Seed        int64         `json:"synthetic_seed"`
	SHA         string        `json:"synthetic_sha256"`
	Results     []outcome     `json:"synthetic_checks"`
	Encoding    timing        `json:"synthetic_encoding"`
	Sample      *sampleReport `json:"file_sample,omitempty"`
}

type stripe struct {
	raw    []byte
	sum    [32]byte
	parity [2][]byte
	method [2]*tables
}

func prepare(raw []byte, t *tables) (*stripe, error) {
	if len(raw) != blocks*blockBytes || t == nil {
		return nil, errShape
	}
	s := &stripe{raw: raw, sum: sha256.Sum256(raw), method: [2]*tables{nil, t}}
	data := split(raw)
	for m := range s.method {
		s.parity[m] = make([]byte, 2*blockBytes)
		if err := encode(s.method[m], data, s.parity[m]); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Measure encoding into reusable buffers, including clearing and shape
// checks. Time neither the immutable setup nor the post-encode comparison.
func (s *stripe) measure() (timing, error) {
	const pairs = 16
	t := timing{Warmups: 2}
	data := split(s.raw)
	name := [2]string{"xor", "pq"}
	var times [2][pairs]int64
	out := [2][]byte{make([]byte, 2*blockBytes), make([]byte, 2*blockBytes)}
	runtime.GC()
	for pair := -t.Warmups; pair < pairs; pair++ {
		first := pair & 1
		for i := 0; i < 2; i++ {
			m := i ^ first
			start := startMeasurement()
			err := encode(s.method[m], data, out[m])
			ns := start.elapsed().Nanoseconds()
			if err != nil || ns <= 0 || !bytes.Equal(out[m], s.parity[m]) {
				return timing{}, errors.New("invalid timer or inconsistent parity")
			}
			if pair >= 0 {
				times[m][pair] = ns
			}
		}
		if pair >= 0 {
			t.Pairs = append(t.Pairs, trial{name[first], times[0][pair], times[1][pair]})
			if times[1][pair] < times[0][pair] {
				t.Faster++
			}
		}
	}
	median := func(values [pairs]int64) int64 {
		slices.Sort(values[:])
		return (values[pairs/2-1] + values[pairs/2]) / 2
	}
	t.XOR = median(times[0])
	t.PQ = median(times[1])
	t.Ratio = math.Round(1000*float64(t.PQ)/float64(t.XOR)) / 1000
	if sha256.Sum256(s.raw) != s.sum {
		return timing{}, errMismatch
	}
	return t, nil
}

func (s *stripe) challenge(positions []int) (outcome, string, error) {
	// Withhold all bytes of each known erasure. The decoder is never
	// passed a slice into the reference or an unerased neighbouring span.
	damaged := split(bytes.Clone(s.raw))
	for _, i := range positions {
		if i < 0 || i >= blocks || damaged[i] == nil {
			return outcome{}, "", errShape
		}
		clear(damaged[i])
		damaged[i] = nil
	}
	var answers [2]string
	var restored string
	for m, t := range s.method {
		got, err := restore(t, damaged, s.parity[m], s.sum)
		var expected error
		if len(positions) > 2 {
			expected = errCount
		} else if m == 0 && len(positions) == 2 && positions[0]%2 == positions[1]%2 {
			expected = errLane
		}
		if expected != nil {
			if err != expected || got != nil {
				return outcome{}, "", errMismatch
			}
			answers[m] = "refused"
			continue
		}
		if err != nil || !bytes.Equal(got, s.raw) {
			return outcome{}, "", errMismatch
		}
		answers[m] = "exact"
		if m == 1 {
			restored = fmt.Sprintf("%x", sha256.Sum256(got))
		}
	}
	return outcome{positions, answers[0], answers[1]}, restored, nil
}

func run(path string) (report, error) {
	t := products()
	raw := make([]byte, blocks*blockBytes)
	rand.New(rand.NewSource(seed)).Read(raw)
	s, err := prepare(raw, t)
	if err != nil {
		return report{}, err
	}
	result := report{Go: runtime.Version(), Platform: runtime.GOOS + "/" + runtime.GOARCH,
		Procs: runtime.GOMAXPROCS(0), Clock: clockName, DataBlocks: blocks, BlockBytes: blockBytes,
		ParityBytes: 2 * blockBytes, TableBytes: len(t) * 2 * 256 * 2, Seed: seed, SHA: fmt.Sprintf("%x", s.sum)}
	result.Encoding, err = s.measure()
	if err != nil {
		return report{}, err
	}
	for _, loss := range [][]int{{0}, {1}, {255}, {0, 1}, {0, 2}, {1, 255}, {126, 255}, {0, 1, 2}, {2, 124, 252}} {
		o, _, err := s.challenge(loss)
		if err != nil {
			return report{}, err
		}
		result.Results = append(result.Results, o)
	}
	if sha256.Sum256(raw) != s.sum {
		return report{}, errMismatch
	}
	if path != "" {
		selected, g, err := sample(path)
		if err != nil {
			return report{}, err
		}
		real, err := prepare(selected, t)
		if err != nil {
			return report{}, err
		}
		o, restored, err := real.challenge([]int{0, 2})
		if err != nil || sha256.Sum256(selected) != real.sum {
			return report{}, errMismatch
		}
		result.Sample = &sampleReport{g, len(selected), fmt.Sprintf("%x", real.sum),
			[]int64{0, g.Lanes}, o, restored}
	}
	return result, nil
}

func main() {
	horner := flag.Bool("horner", false, "run the supplementary three-encoder comparison")
	path := flag.String("sample", "", "optional original Fit 3 UD-IQ3_S file for the read-only two-lane sample")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	var result any
	var err error
	if *horner {
		result, err = compareHorner(*path)
	} else {
		result, err = run(*path)
	}
	if err == nil {
		writer := json.NewEncoder(os.Stdout)
		writer.SetIndent("", "  ")
		err = writer.Encode(result)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
