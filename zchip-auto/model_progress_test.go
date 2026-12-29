package main

import (
	"context"
	"testing"
	"time"
)

func TestShortWindowResumesAfterTwoClearSamples(t *testing.T) {
	values := []int{-1, 70, 71, -1, 0, 55, 101, 30}
	want := []PauseReason{PauseNone, PauseNone, PauseLoad, PauseUnknown, PauseLoad, PauseNone, PauseUnknown, PauseNone}
	i := 0
	g := modelLoadGate{sample: func() int {
		if i >= len(values) {
			t.Fatal("extra sample")
		}
		v := values[i]
		i++
		return v
	}}
	now := time.Unix(1000, 0)
	for pos, expected := range want {
		if got := g.check(now); got != expected {
			t.Fatalf("sample %d got %q, want %q", pos, got, expected)
		}
		if got := g.check(now.Add(modelCPUInterval - time.Nanosecond)); got != expected || i != pos+1 {
			t.Fatalf("unstable window at %d: %q, %d calls", pos, got, i)
		}
		now = now.Add(modelCPUInterval)
	}
}

func TestQueuedExplicitCheckGetsPriority(t *testing.T) {
	w := &modelWatch{wake: make(chan bool, 1)}
	if !w.request(false) || !w.request(true) || w.request(false) || w.request(true) {
		t.Fatal("unexpected request acceptance")
	}
	if len(w.wake) != 1 || !<-w.wake {
		t.Fatal("automatic wake displaced the explicit check")
	}
	w.cancel = func() {}
	if w.request(true) || len(w.wake) != 0 {
		t.Fatal("second pass while stage active")
	}
}

func TestExplicitScanStillObeysGlobalPause(t *testing.T) {
	for _, reason := range []PauseReason{PauseBattery, PauseUnknown, PauseLoad} {
		called := make(chan struct{}, 1)
		w := &modelWatch{
			newProbe: func() func() int { t.Fatal("manual request primed short window"); return nil },
			idle:     func() bool { t.Error("manual check consulted input"); return false },
			pause: func() PauseReason {
				select {
				case called <- struct{}{}:
				default:
				}
				return reason
			},
		}
		ctx, cancel := context.WithCancel(context.Background())
		progress := w.modelProgress(ctx, "test", true)
		done := make(chan struct{})
		go func() { defer close(done); progress("check", 1, 9) }()
		select {
		case <-called:
		case <-time.After(3 * time.Second):
			cancel()
			t.Fatal("no pause check")
		}
		cancel()
		select {
		case <-done:
		case <-time.After(750 * time.Millisecond):
			t.Fatal("ignored cancellation")
		}
		snap := w.snapshot()
		if snap.State != "paused" || snap.Done != 1 || snap.Total != 9 {
			t.Fatal(snap)
		}
	}
}

func TestExplicitScanAvoidsInputAndFreshProbe(t *testing.T) {
	calls := 0
	w := &modelWatch{
		newProbe: func() func() int { t.Fatal("manual CPU override"); return nil },
		idle:     func() bool { t.Fatal("manual input probe"); return false },
		pause:    func() PauseReason { calls++; return PauseNone },
	}
	report := w.modelProgress(context.Background(), "test", true)
	report("check", 0, 32)
	report("check", 32, 32)
	if calls != 2 || w.snapshot().Done != 32 {
		t.Fatal(calls, w.snapshot())
	}
}
