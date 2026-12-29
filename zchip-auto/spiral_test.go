package main

import (
	"math"
	"testing"
)

// Independent real-plane oracle for the generated quantum layout.
func TestMindSpiral(t *testing.T) {
	if len(mindSpiral) != 20 {
		t.Fatal("expected twenty radii")
	}
	for i, ring := range mindSpiral {
		mask := 0
		for j, bank := range ring {
			r := (float64(i) + 0.5) / 20
			theta := math.Pi/4 - 5*math.Pi*r/4 + float64(j)*math.Pi/2
			side := (int(math.Round(theta/(math.Pi/2))) + 8) % 4
			if int(bank) != side || mask&(1<<bank) != 0 {
				t.Fatalf("ring %d arm %d got lane %d want %d", i, j, bank, side)
			}
			mask |= 1 << bank
		}
		if mask != 15 {
			t.Fatal("missing lane on ring", i)
		}
	}
}
