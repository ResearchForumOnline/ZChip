package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMindReadOnlyAnswers(t *testing.T) {
	dir := isolateDashboard(t)
	s, err := NewService(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if !s.managed || s.guide == nil {
		t.Fatal("missing verified topic index")
	}
	for question, want := range map[string]string{
		"Is ZChip running right now?": "status",
		"What does V14 check?":        "integrity",
		"Show me the repair log":      "repair",
		"How fast was my benchmark?":  "bench",
		"What are the certificates?":  "research",
		"What does the router do?":    "routing",
		"Does ZChip use telemetry?":   "privacy",
		"Which model is loaded?":      "mind",
	} {
		got := s.ask(question)
		if got.Topic != want || got.Mode != "mind" || got.Answer == "" {
			t.Errorf("%q: got %+v, want %s via embeddings", question, got, want)
		}
		if got != s.ask(question) {
			t.Errorf("inconsistent result for %q", question)
		}
		if direct := s.explainTopic(want); direct.Mode != "rules" || direct.Topic != want {
			t.Errorf("invalid direct topic %s: %+v", want, direct)
		}
	}
	for _, q := range []string{"", "turn off", "run benchmarks", "delete my files", "How is the weather?",
		"routing and privacy", "Can benchmarks detect corruption?", "What's the local time?", "Pause the service please.",
		"start a benchmark", "how is the network speed in my city", "backup" + strings.Repeat(" ", 181),
		"switch ZChip off", "<script>test</script>", "tell me a joke"} {
		if a := s.ask(q); a.Mode != "abstain" || a.Topic != "unknown" {
			t.Errorf("expected abstention for %q, got %+v", q, a)
		}
	}
	for _, name := range []string{"decisions.jsonl", "state.json", "calibration.json"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("questions unexpectedly wrote %s", name)
		}
	}
	if err := writeOff(true); err != nil {
		t.Fatal(err)
	}
	if a := s.ask("status"); a.Mode != "rules" || !strings.Contains(a.Answer, "off") {
		t.Errorf("expected off answer, got %+v", a)
	}
	if err := writeOff(false); err != nil {
		t.Fatal(err)
	}
	s.health.Problem = "test problem"
	if a := s.ask("status"); a.Mode != "rules" {
		t.Errorf("failed health check did not disable model: %+v", a)
	}
	s.health.Problem = ""
	s.managed = false
	if a := s.ask("mind"); a.Mode != "rules" {
		t.Errorf("custom model used for topic inference: %+v", a)
	}
}

func TestMindDeclinesInvalidModel(t *testing.T) {
	if newMindGuide(nil) != nil {
		t.Fatal("nil model accepted")
	}
	if a := (*mindGuide)(nil).classify("privacy"); a.Topic != "" {
		t.Fatal("nil model classified a request")
	}
	isolateDashboard(t)
	s, err := NewService(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	m := s.agentModel
	if m == nil || s.guide == nil {
		t.Fatal("no stock model")
	}
	m.Values["tok.weight"] = make([]float32, 1600*mindWidth)
	if newMindGuide(m) != nil {
		t.Fatal("zero embeddings cannot authorize a model answer")
	}
	delete(m.Header.Tokenizer, "merges")
	if newMindGuide(m) != nil {
		t.Fatal("invalid tokenizer accepted")
	}
}

func TestMindUsesObservedState(t *testing.T) {
	s := StatusSnapshot{Routed: 7, FellBack: 9, Certificates: 4, Vault: VaultCounters{Valid: 41, Detected: 3, Recovered: 2, Rejected: 1}}
	s.Results = []BenchResult{{Workload: "zdot", ZChipMs: 1.25, ControlMs: 0.75, Detail: "secret"}}
	s.Notes = []RepairNote{{Text: "do not reflect arbitrary local log text"}}
	for k, expected := range map[string][]string{
		"integrity": {"41 valid", "3 detected", "1 rejected"},
		"bench":     {"1.25 ms", "0.75 ms"},
		"research":  {"4 valid"},
		"routing":   {"7 routed", "9 uses"},
		"repair":    {"2 words", "repair log"},
	} {
		a := explainSnapshot(s, k, "rules").Answer
		for _, p := range expected {
			if !strings.Contains(a, p) {
				t.Errorf("%s missing %q in %q", k, p, a)
			}
		}
		if strings.Contains(a, "arbitrary") || strings.Contains(a, "secret") {
			t.Errorf("untrusted text reflected: %q", a)
		}
	}
	s.Results[0].ZChipMs = math.NaN()
	if !strings.Contains(explainTiming(s), "no local timings") {
		t.Error("invalid timing reported")
	}
}

// Benchmark the model's topic selection against cosine similarity over
// normalized whole words. Same anchors, input filter, margin and veto.
// This test measures selection only, not the accuracy of template text.
func TestMindTopicAudit(t *testing.T) {
	isolateDashboard(t)
	s, err := NewService(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	g := s.guide
	if g == nil {
		t.Fatal("no guide")
	}
	type sample struct {
		topic string
		words []string
	}
	var anchors []sample
	for _, line := range strings.Split(strings.TrimSpace(mindExamples), "\n") {
		fields := strings.Split(strings.TrimSpace(line), "|")
		for _, text := range fields[1:] {
			ws := mindTokens(text)
			if len(ws) > 0 {
				anchors = append(anchors, sample{fields[0], ws})
			}
		}
	}
	wordMatch := func(q string) guideMatch {
		ws := mindQuestion(q)
		if _, ok := g.pool(ws); !ok {
			return guideMatch{}
		}
		scores := map[string]float64{}
		dot := func(a, b []string) float64 {
			sum := 0.0
			for _, u := range a {
				for _, v := range b {
					if u == v {
						sum++
					}
				}
			}
			return sum
		}
		for _, a := range anchors {
			val := dot(ws, a.words) / math.Sqrt(dot(ws, ws)*dot(a.words, a.words))
			if val > scores[a.topic] {
				scores[a.topic] = val
			}
		}
		return g.pickTopic(ws, scores)
	}
	bank, err := os.ReadFile(filepath.Join("testdata", "ask-audit.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for name, classify := range map[string]func(string) guideMatch{"mind": g.classify, "words": wordMatch} {
		hit, wrong, abstain, decline, over := 0, 0, 0, 0, 0
		for _, line := range strings.Split(strings.TrimSpace(string(bank)), "\n") {
			p := strings.Split(strings.TrimSpace(line), "|")
			for _, q := range p[1:] {
				answer := classify(q).Topic
				switch {
				case p[0] == "unknown" && answer == "":
					decline++
				case p[0] == "unknown":
					over++
					t.Logf("%s accepted %q as %s", name, q, answer)
				case p[0] == answer:
					hit++
				case answer == "":
					abstain++
				default:
					wrong++
					t.Logf("%s matched %q to %s instead of %s", name, q, answer, p[0])
				}
			}
		}
		if hit+wrong+abstain != 48 || decline+over != 30 {
			t.Errorf("incomplete question bank")
		}
		t.Logf("%s: %d correct, %d wrong, %d abstained. Unsupported: %d declined, %d accepted.", name, hit, wrong, abstain, decline, over)
	}
}
