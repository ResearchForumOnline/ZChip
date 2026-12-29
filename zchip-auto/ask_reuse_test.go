package main

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestGuideReusesOnlyStaticScores(t *testing.T) {
	model, _, err := loadBundledMind("fixture")
	if err != nil {
		t.Fatal(err)
	}
	g := newMindGuide(model)
	if g == nil {
		t.Fatal("missing built-in guide")
	}
	fixed := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(mindExamples), "\n") {
		for _, phrase := range strings.Split(strings.TrimSpace(line), "|")[1:] {
			if words := mindTokens(phrase); len(words) > 0 {
				fixed[strings.Join(words, " ")] = true
			}
		}
	}
	// Race first use of the same slots with unrelated and unsupported questions.
	questions := []string{
		"Which model is loaded?", "Does ZChip use telemetry?", "Show me the repair log",
		"What does V14 check?", "Can you check my spelling?", "repair and privacy", "repair log", "turn off",
	}
	want := make([]guideMatch, len(questions))
	for i, q := range questions {
		want[i] = g.score(mindQuestion(q))
	}
	start := make(chan struct{})
	var all sync.WaitGroup
	for worker := 0; worker < 12; worker++ {
		all.Add(1)
		go func() {
			defer all.Done()
			<-start
			for i := 0; i < 3*len(questions); i++ {
				j := (worker%2 + i) % len(questions)
				if got := g.classify(questions[j]); got != want[j] {
					t.Errorf("%q: %+v, want %+v", questions[j], got, want[j])
					return
				}
			}
		}()
	}
	close(start)
	all.Wait()
	for i := 0; i < 80; i++ {
		g.classify(fmt.Sprintf("model question %d", i))
	}
	if len(g.anchors) != len(fixed) {
		t.Fatalf("%d slots, want %d fixed phrases", len(g.anchors), len(fixed))
	}
	for key := range fixed {
		if g.anchors[key] == nil {
			t.Fatalf("missing built-in phrase %q", key)
		}
	}
	if slot := g.anchors["repair log"]; slot == nil || slot.match != want[2] || slot.match.Topic != "repair" {
		t.Fatal("built-in score not reused")
	}
	// No two distinct keys can share a Once, even when two topic lists
	// include the same phrase.
	slots := map[*anchorScore]string{}
	for key, slot := range g.anchors {
		if previous, ok := slots[slot]; ok {
			t.Fatalf("shared slot for %q and %q", previous, key)
		}
		slots[slot] = key
	}
}

func TestGuideReadsLiveStateAfterReuse(t *testing.T) {
	isolateDashboard(t)
	model, status, err := loadBundledMind("fixture")
	if err != nil {
		t.Fatal(err)
	}
	cert := Certificate{Ratio: 2, KernelMedianMs: 1, ControlMedianMs: 2}
	router := &Router{
		certs:     &CertStore{Certificates: []Certificate{cert, {Revoked: true}}},
		decisions: []Decision{{Kernel: "fixture"}}, routed: 4, fellBack: 5,
	}
	s := &Service{
		managed: true, guide: newMindGuide(model), agentStatus: status,
		vault: NewVault(), router: router,
		models: &modelWatch{report: modelReport{State: "ready", Items: []modelResult{{Name: "test"}}}},
	}
	full := s.snapshot()
	if len(full.Decisions) != 1 || len(full.Models.Items) != 1 || len(full.CertificatesList) != 1 || full.Certificates != 1 {
		t.Fatal("dashboard records are missing")
	}
	full.Decisions = nil
	full.CertificatesList = nil
	full.Models = modelReport{}
	if !reflect.DeepEqual(s.readStatus(false), full) {
		t.Fatal("guide snapshot lost live readings")
	}
	const q = "Show me the repair log"
	before := s.ask(q)
	s.vault.add(VaultCounters{Recovered: 7})
	after := s.ask(q)
	if before.Mode != "mind" || after.Mode != "mind" || before.Answer == after.Answer || !strings.Contains(after.Answer, "7 words") {
		t.Fatal("stale repair counts", before, after)
	}
	s.health.Checking = true
	if s.ask(q).Mode == "mind" {
		t.Fatal("reuse during integrity check")
	}
	s.health.Checking = false
	s.health.Problem = "unavailable"
	if s.ask(q).Mode == "mind" {
		t.Fatal("reuse after integrity failure")
	}
	s.health.Problem = ""
	for _, off := range []bool{true, false} {
		if err := writeOff(off); err != nil {
			t.Fatal(err)
		}
		if a := s.ask(q); (a.Mode == "mind") == off {
			t.Fatalf("guide did not follow switch off=%t: %+v", off, a)
		}
	}
}
