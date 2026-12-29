package gguf

import (
	"context"
	"os"
	"testing"
)

func TestModelPlanBounds(t *testing.T) {
	// Check the exact v1 layout on either side of every group boundary.
	for limit := int64(0); limit <= maxBytes; limit += 1 << 30 {
		for _, delta := range []int64{-1, 0, 1, 24, block - 1, block, block + 1} {
			size := limit + delta
			var want int64
			if size >= 24 && size <= maxBytes {
				blocks := ceil(size, block)
				want = ceil(blocks, ceil(blocks, depth*maxLanes))
			}
			got, err := ZMathCall("blocks_per_group", []int64{size})
			if err != nil || got != want {
				t.Fatalf("size %d: %d want %d, %v", size, got, want, err)
			}
		}
	}
	for _, tt := range []struct{ size, want int64 }{
		{23, 0}, {24, 1}, {8 << 20, 1}, {(8 << 20) + 1, 2}, {128 << 20, 16}, {maxBytes, 16}, {maxBytes + 1, 0},
	} {
		got, err := ZMathCall("repair_capacity", []int64{tt.size})
		if err != nil || got != tt.want {
			t.Fatalf("capacity %+v: %d %v", tt, got, err)
		}
	}
}

func TestSparseRepairChecksInputsAndOutputAgain(t *testing.T) {
	for _, change := range []string{"source", "sidecar"} {
		path, side, original := fixture(t, block*4+17)
		pin := hash(original)
		original[1] ^= 5
		save(t, path, original)
		var touched bool
		progress := WithProgress(context.Background(), func(step string, n, _ int64) {
			if step == "repair" && n > 0 && !touched {
				touched = true
				target := path
				if change == "sidecar" {
					target = side
				}
				if err := os.Truncate(target, 2); err != nil {
					t.Fatal(err)
				}
			}
		})
		if _, err := Verify(progress, path, side, pin, path+".new"); err == nil || !touched {
			t.Fatalf("changed %s accepted: %v", change, err)
		}
		absent(t, path+".new")
	}
}

// More than 16 distinct damaged lanes require streamed reconstruction.
func TestDenseDamageFallback(t *testing.T) {
	if testing.Short() {
		t.Skip("full fallback exercises a 129 MiB model")
	}
	path, side, data := fixture(t, (128<<20)+24)
	pin := hash(data)
	for i := 0; i < 17; i++ {
		data[i*block+4] ^= byte(i + 1)
	}
	save(t, path, data)
	out := path + ".new"
	report, err := Verify(context.Background(), path, side, pin, out)
	if err != nil || report.Status != "repaired" || report.DamagedBlocks != 17 || hash(read(t, out)) != pin || report.ActualSHA256 != hash(data) {
		t.Fatalf("dense fallback %+v %v", report, err)
	}
}
