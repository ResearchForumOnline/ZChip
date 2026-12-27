package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"slices"
)

// Keep both historical inputs fixed. The file pin identifies only the
// sampled bytes. It cannot establish the integrity of the entire model.
const (
	syntheticSHA = "f95f927e9edf3300dcbef9b503372462a8b9591d433b7865d5fe400df2e5df21"
	selectedSHA  = "d4c494d710830e74b091b533082b99ca8221a907707625d4839ce2e32435e260"
)

type threeTimes struct {
	Order  string `json:"order"`
	XOR    int64  `json:"xor_ns"`
	Linear int64  `json:"linear_pq_ns"`
	Horner int64  `json:"horner_pq_ns"`
}

type comparison struct {
	Warmups     int          `json:"warmup_rounds"`
	Rows        []threeTimes `json:"rounds"`
	XOR         int64        `json:"xor_median_ns"`
	Linear      int64        `json:"linear_pq_median_ns"`
	Horner      int64        `json:"horner_pq_median_ns"`
	LinearRatio float64      `json:"linear_over_horner_median_time"`
	XORRatio    float64      `json:"horner_over_xor_median_time"`
	BeatsLinear int          `json:"horner_faster_than_linear_rounds"`
	BeatsXOR    int          `json:"horner_faster_than_xor_rounds"`
}

type check struct {
	Positions []int  `json:"erased_positions"`
	XOR       string `json:"xor"`
	Linear    string `json:"linear_pq"`
	Horner    string `json:"horner_pq"`
}

type verification struct {
	Bytes      int     `json:"data_bytes"`
	SHA        string  `json:"data_sha256"`
	Reference  bool    `json:"three_complete_parities_match_scalar"`
	SameP      bool    `json:"identical_p"`
	DifferentQ bool    `json:"different_q"`
	Checks     []check `json:"checks"`
}

type verifiedSample struct {
	geometry
	verification
	Erased   []int64 `json:"erased_source_blocks"`
	Restored string  `json:"both_pq_restored_sha256"`
}

type supplementary struct {
	Go          string          `json:"go"`
	Platform    string          `json:"platform"`
	Procs       int             `json:"gomaxprocs"`
	Clock       string          `json:"clock"`
	BlockBytes  int             `json:"block_bytes"`
	ParityBytes int             `json:"parity_bytes_per_method"`
	Seed        int64           `json:"synthetic_seed"`
	Synthetic   verification    `json:"synthetic"`
	Sample      *verifiedSample `json:"file_sample,omitempty"`
	Timing      comparison      `json:"synthetic_encoding"`
}

// Three encoders, each first/middle/last six times. Every successive
// two rounds reverse the preceding order. Verify every timed output.
func measureThree(s *stripe, h *stripe) (comparison, error) {
	const rounds = 18
	order := [6]string{"XLH", "HLX", "LHX", "XHL", "HXL", "LXH"}
	data := split(s.raw)
	want := [3][]byte{s.parity[0], s.parity[1], h.parity[1]}
	var buffers [3][]byte
	for i := range buffers {
		buffers[i] = make([]byte, 2*blockBytes)
	}
	out := comparison{Warmups: 2}
	var times [3][rounds]int64
	runtime.GC()
	for i := -out.Warmups; i < rounds; i++ {
		perm := order[max(i, 0)%len(order)]
		if i < 0 {
			perm = order[i+out.Warmups]
		}
		for _, key := range perm {
			m := 0
			switch key {
			case 'L':
				m = 1
			case 'H':
				m = 2
			}
			dst := buffers[m]
			var err error
			start := startMeasurement()
			if m == 2 {
				err = encodeHorner(data, dst)
			} else {
				err = encode(s.method[m], data, dst)
			}
			dt := start.elapsed().Nanoseconds()
			if err != nil || dt <= 0 || !bytes.Equal(want[m], dst) {
				return comparison{}, errMismatch
			}
			if i >= 0 {
				times[m][i] = dt
			}
		}
		if i >= 0 {
			r := threeTimes{perm, times[0][i], times[1][i], times[2][i]}
			out.Rows = append(out.Rows, r)
			if r.Horner < r.Linear {
				out.BeatsLinear++
			}
			if r.Horner < r.XOR {
				out.BeatsXOR++
			}
		}
	}
	med := func(t [rounds]int64) int64 { slices.Sort(t[:]); return (t[rounds/2-1] + t[rounds/2]) / 2 }
	out.XOR, out.Linear, out.Horner = med(times[0]), med(times[1]), med(times[2])
	ratio := func(a, b int64) float64 { return math.Round(1000*float64(a)/float64(b)) / 1000 }
	out.LinearRatio = ratio(out.Linear, out.Horner)
	out.XORRatio = ratio(out.Horner, out.XOR)
	if sha256.Sum256(s.raw) != s.sum {
		return comparison{}, errMismatch
	}
	return out, nil
}

type candidates struct {
	linear, horner *stripe
	verified       verification
}

// Check the full output of each encoder by direct field multiplication
// and byte-wise XOR before measuring. The decoder uses separate weight
// tables for the two P/Q variants. These tables are outside the timers.
func checkEncoders(raw []byte, expected string) (*candidates, error) {
	s, err := prepare(raw, products())
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%x", s.sum) != expected {
		return nil, errMismatch
	}
	h := *s
	h.method[1], err = powers()
	if err != nil {
		return nil, err
	}
	h.parity[1] = make([]byte, 2*blockBytes)
	data := split(raw)
	if err := encodeHorner(data, h.parity[1]); err != nil {
		return nil, err
	}
	ref := referenceOutputs(data)
	if !bytes.Equal(ref[0], s.parity[0]) || !bytes.Equal(ref[1], s.parity[1]) || !bytes.Equal(ref[2], h.parity[1]) ||
		!bytes.Equal(ref[1][:blockBytes], ref[2][:blockBytes]) || bytes.Equal(ref[1][blockBytes:], ref[2][blockBytes:]) {
		return nil, errMismatch
	}
	return &candidates{s, &h, verification{Bytes: len(raw), SHA: expected, Reference: true, SameP: true, DifferentQ: true}}, nil
}

func (c *candidates) checkErasures(positions []int) (string, error) {
	l, sum, err := c.linear.challenge(positions)
	if err != nil {
		return "", err
	}
	h, recovered, err := c.horner.challenge(positions)
	if err != nil || l.XOR != h.XOR || l.PQ != h.PQ || sum != recovered {
		return "", errMismatch
	}
	if sha256.Sum256(c.linear.raw) != c.linear.sum {
		return "", errMismatch
	}
	c.verified.Checks = append(c.verified.Checks, check{positions, l.XOR, l.PQ, h.PQ})
	return recovered, nil
}

func compareHorner(path string) (supplementary, error) {
	result := supplementary{Go: runtime.Version(), Platform: runtime.GOOS + "/" + runtime.GOARCH,
		Procs: runtime.GOMAXPROCS(0), Clock: clockName, BlockBytes: blockBytes,
		ParityBytes: 2 * blockBytes, Seed: seed}
	raw := make([]byte, blocks*blockBytes)
	rand.New(rand.NewSource(seed)).Read(raw)
	c, err := checkEncoders(raw, syntheticSHA)
	if err != nil {
		return supplementary{}, err
	}
	for _, loss := range [][]int{{0}, {1}, {255}, {0, 1}, {0, 2}, {1, 255}, {126, 255}, {0, 1, 2}, {2, 124, 252}} {
		if _, err := c.checkErasures(loss); err != nil {
			return supplementary{}, err
		}
	}
	result.Synthetic = c.verified
	if path != "" {
		sampled, g, err := sample(path)
		if err != nil {
			return supplementary{}, err
		}
		real, err := checkEncoders(sampled, selectedSHA)
		if err != nil {
			return supplementary{}, err
		}
		digest, err := real.checkErasures([]int{0, 2})
		if err != nil || digest != selectedSHA {
			return supplementary{}, errMismatch
		}
		result.Sample = &verifiedSample{g, real.verified, []int64{0, g.Lanes}, digest}
	}
	result.Timing, err = measureThree(c.linear, c.horner)
	return result, err
}
