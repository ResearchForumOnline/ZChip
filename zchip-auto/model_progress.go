package main

import (
	"context"
	"runtime"
	"time"
)

const (
	modelDisplayInterval = 250 * time.Millisecond
	modelInputInterval   = 24 * time.Millisecond
	modelCPUInterval     = 80 * time.Millisecond
	modelBusyRetry       = 160 * time.Millisecond
)

// Keep a short CPU window only while an automatic model scan is in flight.
// This is an additional veto. It cannot override the normal two-second
// service sample, battery state, active benchmark or user inactivity rule.
type modelLoadGate struct {
	sample   func() int
	at       time.Time
	previous int
	reason   PauseReason
}

func (g *modelLoadGate) check(now time.Time) PauseReason {
	if g.sample == nil {
		return PauseNone
	}
	if g.at.IsZero() {
		_ = g.sample() // Establish a baseline. The service already allowed this scan.
		g.at = now
		g.previous = -1
		return PauseNone
	}
	if now.Sub(g.at) >= modelCPUInterval {
		current := g.sample()
		g.at = now
		g.reason = backgroundPause(false, PowerState{}, g.previous, current)
		if current >= 0 && current <= 100 {
			g.previous = current
		}
	}
	return g.reason
}

// The GGUF reader calls this synchronously at each phase boundary and on
// bounded reads. A pause retains the current verification pass and its hash
// state. No new task or periodic system probe runs while the monitor is idle.
func (w *modelWatch) modelProgress(ctx context.Context, name string, manual bool) func(string, int64, int64) {
	var gate modelLoadGate
	if !manual && runtime.GOOS == "windows" {
		if w.newProbe != nil {
			gate.sample = w.newProbe()
		} else {
			gate.sample = newLoadSampler().Pct
		}
	}
	var lastDisplay, lastProbe time.Time
	return func(phase string, n, total int64) {
		now := time.Now()
		display := n == 0 || n >= total || now.Sub(lastDisplay) >= modelDisplayInterval
		if !display && (manual || now.Sub(lastProbe) < modelInputInterval) {
			return
		}
		var timer *time.Timer
		for ctx.Err() == nil {
			lastProbe = now
			global := w.pause() != PauseNone
			active := !global && !manual && !w.idle()
			paused := global || active || gate.check(now) != PauseNone
			if display || paused {
				w.mu.Lock()
				w.report.State = "checking"
				if paused {
					w.report.State = "paused"
				}
				w.report.Name, w.report.Phase = name, phase
				w.report.Done, w.report.Total = n, total
				w.mu.Unlock()
				lastDisplay = now
			}
			if !paused {
				return
			}
			// Input inactivity and the slow service checks need no fast
			// polling. Retry a short CPU burst locally, using one timer.
			wait := modelBusyRetry
			if global || active {
				wait = time.Second
			}
			if timer == nil {
				timer = time.NewTimer(wait)
			} else {
				timer.Reset(wait)
			}
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
				now = time.Now()
				display = true // publish the transition back to checking
			}
		}
	}
}
