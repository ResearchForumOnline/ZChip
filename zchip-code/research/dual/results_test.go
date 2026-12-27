package main

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"
)

// Verify the preserved records, not a timing threshold for other machines.
func TestRecordedRuns(t *testing.T) {
	read := func(name string, dst any) {
		t.Helper()
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, dst); err != nil {
			t.Fatal(err)
		}
	}
	var first report
	var second supplementary
	read("results.json", &first)
	read("horner-results.json", &second)
	if first.SHA != syntheticSHA || second.Synthetic.SHA != syntheticSHA ||
		first.Sample == nil || second.Sample == nil || first.Sample.SHA != selectedSHA ||
		first.Sample.RestoredSHA != selectedSHA || second.Sample.SHA != selectedSHA ||
		second.Sample.Restored != selectedSHA || !second.Sample.Reference || !second.Synthetic.Reference ||
		first.Sample.geometry != layout(sampleBytes) || second.Sample.geometry != layout(sampleBytes) ||
		first.ParityBytes != 2*blockBytes || second.ParityBytes != first.ParityBytes ||
		first.Sample.SampleBytes != blocks*blockBytes || second.Sample.Bytes != blocks*blockBytes {
		t.Fatal("inconsistent inputs or sample verification")
	}
	if len(first.Results) != 9 || len(second.Synthetic.Checks) != 9 || len(second.Sample.Checks) != 1 {
		t.Fatal("incomplete loss records")
	}
	for i, row := range first.Results {
		r := second.Synthetic.Checks[i]
		if !slices.Equal(row.Positions, r.Positions) || row.XOR != r.XOR || row.PQ != r.Linear || row.PQ != r.Horner {
			t.Fatal("inconsistent erasure results")
		}
	}
	if r := second.Sample.Checks[0]; !slices.Equal(r.Positions, []int{0, 2}) || r.XOR != "refused" || r.Linear != "exact" || r.Horner != "exact" {
		t.Fatal("unexpected sample")
	}
	median := func(v []int64) int64 {
		slices.Sort(v)
		if v[0] <= 0 {
			t.Fatal("invalid time")
		}
		return (v[len(v)/2-1] + v[len(v)/2]) / 2
	}
	ratio := func(a, b int64) float64 { return math.Round(1000*float64(a)/float64(b)) / 1000 }
	a, b := first.Encoding, second.Timing
	if len(a.Pairs) != 16 || a.Warmups != 2 || len(b.Rows) != 18 || b.Warmups != 2 {
		t.Fatal("incomplete timing records")
	}
	var x, l, h []int64
	wins := 0
	for i, r := range a.Pairs {
		if r.First != [2]string{"xor", "pq"}[i%2] {
			t.Fatal("pair order")
		}
		x, l = append(x, r.XOR), append(l, r.PQ)
		if r.PQ < r.XOR {
			wins++
		}
	}
	if median(x) != a.XOR || median(l) != a.PQ || a.Faster != wins || a.Ratio != ratio(a.PQ, a.XOR) {
		t.Fatal("initial timing summary")
	}
	x, l = nil, nil
	overX, overL := 0, 0
	for i, r := range b.Rows {
		if r.Order != [6]string{"XLH", "HLX", "LHX", "XHL", "HXL", "LXH"}[i%6] {
			t.Fatal("round order")
		}
		x, l, h = append(x, r.XOR), append(l, r.Linear), append(h, r.Horner)
		if r.Horner < r.XOR {
			overX++
		}
		if r.Horner < r.Linear {
			overL++
		}
	}
	if median(x) != b.XOR || median(l) != b.Linear || median(h) != b.Horner ||
		overX != b.BeatsXOR || overL != b.BeatsLinear ||
		ratio(b.Linear, b.Horner) != b.LinearRatio || ratio(b.Horner, b.XOR) != b.XORRatio {
		t.Fatal("supplementary timing summary")
	}
}
