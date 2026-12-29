package main

import (
	"math"
	"strings"
	"testing"
)

// Deliberately distinct counts catch answers for a related but wrong field.
// An empty or invalid measurement must never appear as a measured zero.
func counterFixture() StatusSnapshot {
	return StatusSnapshot{
		ManagedMind: true,
		Health:      Health{Checked: "2026-12-29T11:00:00Z"},
		Vault:       VaultCounters{Files: 2, Valid: 47, Detected: 13, Recovered: 7, Rejected: 6},
		Agent:       AgentStatus{Mode: ModeModel, Valid: 101, Values: 101},
		Routed:      11, FellBack: 17, Certificates: 3,
	}
}

func TestGuideCounterSelection(t *testing.T) {
	s := counterFixture()
	for _, tc := range []struct{ key, topic, phrase string }{
		{"words checked", "integrity", "checked 60 words"},
		{"words damaged", "integrity", "detected 13 damaged words"},
		{"valid words", "integrity", "47 valid words"},
		{"routing decisions", "routing", "28 routing decisions"},
		{"words recovered", "repair", "recovered 7 words in memory"},
		{"words rejected", "integrity", "rejected 6 words"},
		{"routed decisions", "routing", "11 routed decisions"},
		{"default path uses", "routing", "default path 17 times"},
		{"valid certificates", "research", "3 valid research certificates"},
		{"model values", "mind", "101 model values"},
	} {
		a, ok := guideCounter(&s, tc.key)
		if !ok || a.Topic != tc.topic || a.Mode != "rules" || !strings.Contains(a.Answer, tc.phrase) {
			t.Errorf("%q: %+v", tc.key, a)
		}
		b, ok := guideCounter(&s, "  "+strings.ToUpper(tc.key)+"? ")
		if !ok || b != a || unsupportedScope(tc.key) != "" {
			t.Errorf("explicit label not reusable: %q", tc.key)
		}
	}
	for _, tc := range []struct{ key, phrase string }{
		{"words recovered", "recovered 1 word in memory"},
		{"words rejected", "rejected 0 words"},
		{"default path uses", "default path 1 time this session"},
		{"routed decisions", "0 routed decisions"},
	} {
		s.Vault.Detected, s.Vault.Recovered, s.Vault.Rejected = 1, 1, 0
		s.FellBack, s.Routed = 1, 0
		if a, _ := guideCounter(&s, tc.key); !strings.Contains(a.Answer, tc.phrase) {
			t.Errorf("%q: %+v", tc.key, a)
		}
	}
}

func TestGuideCounterUnavailable(t *testing.T) {
	for _, tc := range []struct {
		key    string
		change func(*StatusSnapshot)
	}{
		{"words checked", func(s *StatusSnapshot) { s.Vault.Valid = math.MaxInt64 }},
		{"routing decisions", func(s *StatusSnapshot) { s.Routed = math.MaxInt64 }},
		{"words checked", func(s *StatusSnapshot) { s.Checked = "" }},
		{"words damaged", func(s *StatusSnapshot) { s.Vault.Files = 0 }},
		{"words damaged", func(s *StatusSnapshot) { s.Vault.Detected = -1 }},
		{"words recovered", func(s *StatusSnapshot) { s.Vault.Recovered++ }},
		{"words rejected", func(s *StatusSnapshot) { s.Vault.Rejected-- }},
		{"words checked", func(s *StatusSnapshot) { s.Checking = true }},
		{"words checked", func(s *StatusSnapshot) { s.Problem = "private diagnosis" }},
		{"default path uses", func(s *StatusSnapshot) { s.FellBack = -1 }},
		{"routed decisions", func(s *StatusSnapshot) { s.Routed = -1 }},
		{"routed decisions", func(s *StatusSnapshot) { s.SwitchWarning = "hidden warning" }},
		{"valid certificates", func(s *StatusSnapshot) { s.CertWarning = "unknown certificates" }},
		{"valid certificates", func(s *StatusSnapshot) { s.Certificates = -1 }},
		{"model values", func(s *StatusSnapshot) { s.Agent.Valid-- }},
		{"model values", func(s *StatusSnapshot) { s.Agent.Rejected++ }},
		{"model values", func(s *StatusSnapshot) { s.Agent.Mode = ModeRuleFallback }},
		{"model values", func(s *StatusSnapshot) { s.ManagedMind = false }},
		{"model values", func(s *StatusSnapshot) { s.Off = true }},
	} {
		s := counterFixture()
		tc.change(&s)
		a, ok := guideCounter(&s, tc.key)
		if !ok || a.Mode != "abstain" || a.Topic != "unknown" || strings.ContainsAny(a.Answer, "0123456789") {
			t.Errorf("%q passed an unavailable reading: %+v", tc.key, a)
		}
	}
	s := counterFixture()
	for _, key := range []string{"routed", "zz words checked", "words recovered and rejected", "run model values", "model values??"} {
		if _, ok := guideCounter(&s, key); ok {
			t.Errorf("recognized a partial label: %q", key)
		}
	}
}

func TestGuideCounterScope(t *testing.T) {
	// A request outside the supported scope is declined before state access.
	var s *Service
	for _, q := range []string{
		"Which of my files has the most damaged words?",
		"How many values were in the model on my previous laptop?",
		"Words rejected on another PC?",
		"Show the filename with the highest error rate",
		"Rank my folders by speed",
		"Show the size of budget.csv",
		"Is the remote server running?", "Show the top machines", "Did yesterday’s model load?",
		"Can you show the count of words restored last month?", "How many file repairs?",
		"How many were fixed?", "Total daily default path uses", "Give me a number for recoveries",
		"Show C:\\Users\\demo\\repair",
	} {
		field, count := requestedCounter(q)
		if unsupportedScope(q) == "" && (!count || field != "") {
			t.Errorf("missing scope guard for %q", q)
			continue
		}
		a := s.ask(q)
		if a.Topic != "unknown" || a.Mode != "abstain" || strings.Contains(a.Answer, q) {
			t.Errorf("%q: %+v", q, a)
		}
	}
}

func TestGuideCounterFreshness(t *testing.T) {
	isolateDashboard(t)
	s, err := NewService(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	before := s.explainTopic("default path uses")
	if !strings.Contains(before.Answer, "0 times") {
		t.Fatalf("initial value: %+v", before)
	}
	if d := s.router.Decide("counter-test", "no-calibration"); d.Routed {
		t.Fatal("expected the default path")
	}
	after := s.explainTopic("default path uses")
	if !strings.Contains(after.Answer, "1 time this session") || after != s.ask("Default path uses?") {
		t.Fatalf("stale or inconsistent answer: %+v", after)
	}
	if a := s.ask("routed decisions"); !strings.Contains(a.Answer, "0 routed") {
		t.Fatal(a)
	}
	if err := writeOff(true); err != nil {
		t.Fatal(err)
	}
	if a := s.ask("default path uses"); a.Mode != "abstain" {
		t.Fatal(a)
	}
}
