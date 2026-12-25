package main

// End-to-end test: a fixture in the exact shipping format
// (ZCMIND14, as written by mind/v14store.py) is discovered with
// zero configuration beyond the path override, verified by the
// service constructor, and lands the agent in model mode; the
// vault scrub of the same file agrees with the loader's counters.

import (
	"os"
	"path/filepath"
	"testing"
)

func TestServiceLoadsAgentFixture(t *testing.T) {
	dir := isolateDashboard(t)
	path := filepath.Join(dir, "zchip-mind.v14")
	ints := make([]int8, 32)
	for i := range ints {
		ints[i] = int8((i % 31) - 15)
	}
	err := WriteAgentWeights(path, []fixtureTensor{
		{name: "w", shape: []int{4, 8}, scales: []float32{1, 0.5, 2, 0.25}, ints: ints},
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.AgentWeightsPath = path
	svc, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if svc.agentStatus.Mode != ModeModel {
		t.Fatalf("agent mode = %s, want model (%s)", svc.agentStatus.Mode, svc.agentStatus.Reason)
	}
	if svc.agentStatus.Valid != 32 {
		t.Fatalf("valid words = %d, want 32", svc.agentStatus.Valid)
	}
	c, err := ScrubAgentWeights(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Valid != 32 || c.Rejected != 0 {
		t.Fatalf("scrub counters = %+v, want 32 valid 0 rejected", c)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
