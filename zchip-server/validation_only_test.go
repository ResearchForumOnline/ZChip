package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestServiceValidationMatchesLoader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input.v14")
	if err := WriteAgentWeights(path, []fixtureTensor{{"a", []int{1, 5}, []float32{0.5}, []int8{-2, -1, 0, 1, 2}}}); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	damaged := bytes.Clone(original)
	damaged[len(damaged)-1] ^= 1
	badScale := bytes.Clone(original)
	copy(badScale[len(badScale)-13:], []byte{0, 0, 128, 127})
	for _, data := range [][]byte{original, damaged, badScale, original[:len(original)-1], original[:8], append(bytes.Clone(original), 0)} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		full, want, e := LoadAgentWeights(path)
		none, got, other := readAgentWeights(path, false)
		if full != nil {
			if got.Reason != "weights verified" {
				t.Fatal("incorrect verification message")
			}
			want.Reason = got.Reason
		}
		if none != nil || got != want || fmt.Sprint(e) != fmt.Sprint(other) {
			t.Fatalf("validation differs: %+v / %+v (%v, %v)", want, got, e, other)
		}
	}
}

// Compare total Go allocation per load, including the packed input and
// header. No timers or thresholds affect production decisions.
func BenchmarkAgentRefresh(b *testing.B) {
	path := filepath.Join("..", "zchip-auto", "zchip-mind.v14")
	if _, err := os.Stat(path); err != nil {
		b.Skip(err)
	}
	for _, decode := range []bool{true, false} {
		name := "verify"
		if decode {
			name = "full"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				model, status, err := readAgentWeights(path, decode)
				if err != nil || (model != nil) != decode || status.Mode != ModeModel || status.Valid+status.Recovered != status.Values {
					b.Fatalf("failed: %+v %v", status, err)
				}
				b.ReportMetric(float64(status.Values), "weights/op")
			}
		})
	}
}
