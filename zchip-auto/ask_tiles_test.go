package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Reconstruct the original scalar anchors from phrases, independently
// of their positions in the packed layout. Preserve duplicate vectors.
func TestMindGuideExactScores(t *testing.T) {
	isolateDashboard(t)
	s, err := NewService(DefaultConfig())
	if err != nil || s.guide == nil {
		t.Fatalf("missing guide: %v", err)
	}
	g := s.guide
	bank, err := os.ReadFile(filepath.Join("testdata", "ask-audit.txt"))
	if err != nil {
		t.Fatal(err)
	}
	questions := strings.Fields(mindExtras)
	for _, line := range strings.Split(strings.TrimSpace(string(bank)), "\n") {
		questions = append(questions, strings.Split(strings.TrimSpace(line), "|")[1:]...)
	}
	expected := map[string]map[mindVec]int{}
	for _, line := range strings.Split(strings.TrimSpace(mindExamples), "\n") {
		parts := strings.Split(strings.TrimSpace(line), "|")
		questions = append(questions, parts[1:]...)
		expected[parts[0]] = map[mindVec]int{}
		seen := map[string]bool{}
		for _, phrase := range parts[1:] {
			words := mindTokens(phrase)
			key := strings.Join(words, " ")
			if len(words) == 0 || seen[key] {
				continue
			}
			seen[key] = true
			v, ok := g.pool(words)
			if !ok {
				t.Fatalf("unusable anchor %q", phrase)
			}
			expected[parts[0]][v]++
		}
	}
	var refs []mindVec
	for _, topic := range g.topics {
		if len(topic.tiles) != (topic.count+3)/4 {
			t.Fatal("incorrect tile count", topic.name)
		}
		for i := 0; i < topic.count; i++ {
			var ref mindVec
			for j := range ref {
				ref[j] = topic.tiles[i/4][j][i%4]
			}
			if expected[topic.name][ref] == 0 {
				t.Fatalf("unknown or repeated vector %s %d", topic.name, i)
			}
			expected[topic.name][ref]--
			refs = append(refs, ref)
		}
	}
	for topic, original := range expected {
		for _, n := range original {
			if n != 0 {
				t.Fatal("missing anchors", topic)
			}
		}
	}
	for _, q := range questions {
		ws := mindQuestion(q)
		v, ok := g.pool(ws)
		var want guideMatch
		if ok {
			byTopic := map[string]float64{}
			index := 0
			for _, topic := range g.topics {
				for i := range topic.tiles {
					got := topic.tiles[i].dots(&v)
					for lane := 0; lane < min(4, topic.count-i*4); lane++ {
						var d float64
						for j, x := range v {
							d += float64(x) * float64(refs[index][j])
						}
						if math.Float64bits(got[lane]) != math.Float64bits(d) {
							t.Fatalf("score changed at %d for %q", index, q)
						}
						if d > byTopic[topic.name] {
							byTopic[topic.name] = d
						}
						index++
					}
				}
			}
			want = g.pickTopic(ws, byTopic)
		}
		got := g.classify(q)
		if got.Topic != want.Topic || math.Float64bits(got.similarity) != math.Float64bits(want.similarity) || math.Float64bits(got.margin) != math.Float64bits(want.margin) {
			t.Fatalf("changed match for %q: %+v vs %+v", q, got, want)
		}
	}
}

func TestMindGuidePartialTile(t *testing.T) {
	q := mindVec{1}
	for n := 1; n <= 11; n++ {
		topic := mindTopic{tiles: make([]mindTile, (n+3)/4), count: n}
		for i := 0; i < len(topic.tiles)*4; i++ {
			// The highest values fall in unused lanes of a partial tile.
			topic.tiles[i/4][0][i%4] = float32(i + 1)
		}
		if topic.best(&q, 0) != float64(n) {
			t.Fatal("invalid tail", n)
		}
	}
}
