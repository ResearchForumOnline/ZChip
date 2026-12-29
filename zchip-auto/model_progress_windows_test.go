//go:build windows

package main

import (
	"context"
	"testing"
	"time"
)

func TestActiveScanReusesCPUWindowAcrossPhases(t *testing.T) {
	n, opens := 0, 0
	readings := []int{-1, 94, 22, 18}
	w := &modelWatch{
		newProbe: func() func() int {
			opens++
			return func() int {
				if n >= len(readings) {
					t.Fatal("extra CPU observation")
				}
				v := readings[n]
				n++
				return v
			}
		},
		idle:  func() bool { return true },
		pause: func() PauseReason { return PauseNone },
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	report := w.modelProgress(ctx, "fixture", false)
	if n != 0 {
		t.Fatal("sample before first read")
	}
	report("check", 0, 20)
	time.Sleep(modelCPUInterval + time.Millisecond)
	report("repair", 0, 13)
	last := w.snapshot()
	if opens != 1 || n != 4 || last.State != "checking" || last.Phase != "repair" || last.Total != 13 || ctx.Err() != nil {
		t.Fatal(n, opens, last, ctx.Err())
	}
}
