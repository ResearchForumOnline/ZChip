package main

import (
	"context"
	"runtime"
	"testing"
	"time"
)

func TestAutomaticDiscoveryWaitsBeforeIO(t *testing.T) {
	for _, reason := range []PauseReason{PauseLoad, PauseBattery, PauseUnknown, PauseNone} {
		name := string(reason)
		if reason == PauseNone {
			name = "recent input"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var idle, discovery int
			w := &modelWatch{
				report:   modelReport{State: "ready", Items: []modelResult{{State: "protected"}}},
				wake:     make(chan bool, 2),
				pause:    func() PauseReason { return reason },
				idle:     func() bool { idle++; return false },
				discover: func(context.Context) ([]string, error) { discovery++; return nil, nil },
			}
			// An explicit wake after the automatic one must still be delivered.
			w.wake <- false
			w.wake <- true
			w.run(ctx, func() bool {
				if len(w.wake) != 0 {
					t.Fatal("automatic check reached file I/O")
				}
				cancel()
				return true
			})
			if ctx.Err() != context.Canceled || len(w.wake) != 0 {
				t.Fatal("explicit wake was lost")
			}
			report := w.snapshot()
			if discovery != 0 || report.Active || report.State != "ready" || len(report.Items) != 1 || report.Items[0].State != "protected" {
				t.Fatalf("unexpected work or lost receipt: %+v", report)
			}
			if (reason == PauseNone && idle != 1) || (reason != PauseNone && idle != 0) {
				t.Fatalf("unexpected input probes: %d", idle)
			}
		})
	}
}

func TestAutomaticDiscoveryResumesAndManualBypassesIdle(t *testing.T) {
	for _, manual := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		var probes, scans int
		w := &modelWatch{
			wake:     make(chan bool, 2),
			pause:    func() PauseReason { return PauseNone },
			idle:     func() bool { probes++; return probes == 2 },
			discover: func(context.Context) ([]string, error) { scans++; cancel(); return nil, nil },
		}
		w.wake <- false
		w.wake <- manual
		w.run(ctx, func() bool { return false })
		cancel()
		if scans != 1 || len(w.wake) != 0 || (manual && probes != 1) || (!manual && probes != 2) {
			t.Fatalf("manual %v: probes %d scans %d", manual, probes, scans)
		}
	}
}

func TestGuideChecksWaitForInputOnlyWhenDue(t *testing.T) {
	s := Service{cfg: DefaultConfig()}
	interval := time.Duration(s.cfg.ScrubIntervalSeconds) * time.Second
	probes := 0
	busy := func() bool { probes++; return false }
	if s.guideCheckDue(interval-time.Nanosecond, busy) || probes != 0 {
		t.Fatal("read input before check was due")
	}
	if got := s.guideCheckDue(interval, busy); got != (runtime.GOOS != "windows") {
		t.Fatalf("busy check eligible %v", got)
	}
	if !s.guideCheckDue(interval+time.Second, func() bool { return true }) {
		t.Fatal("deferred check did not resume")
	}
}
