package main

import (
	"strings"
	"testing"
)

func TestNamedReadings(t *testing.T) {
	items := map[string][]string{
		"words checked":      {"How many V14 words did you scan?", "What is the checked word count?"},
		"valid words":        {"Tell me the number of valid words.", "How many words were clean?"},
		"words damaged":      {"How many corrupted words were detected?", "How many V14 words were damaged this run?"},
		"words recovered":    {"How many words did ZChip recover in memory?", "Can you tell me the restored word count?", "Can you show the count of words restored so far?"},
		"words rejected":     {"What’s the total for rejected words?", "How many words did it reject?"},
		"routing decisions":  {"Number of routing decisions made?", "How many routing decisions were there?"},
		"routed decisions":   {"How many decisions did you route?", "Routed decision count."},
		"default path uses":  {"How many times did ZChip use the default path?", "How many decisions fell back?"},
		"valid certificates": {"How many valid research certificates are there?", "Give me the research certificate count."},
		"model values":       {"How many values are in the loaded model?", "How many values did the ZChip Mind model load?"},
	}
	for key, qs := range items {
		for _, q := range append(qs, key, strings.ToUpper(key)+"?") {
			k, asked := requestedCounter(q)
			if !asked || k != key || unsupportedScope(q) != "" {
				t.Errorf("%q gave %q, expected %q", q, k, key)
			}
		}
	}
}

// Qualifiers constrain the scope. Adding one must not broaden a request
// into an answer using an unrelated session total.
func TestCounterQualifiers(t *testing.T) {
	for _, subject := range []string{"rejected words", "routing decisions", "model values", "valid certificates"} {
		for _, qualifier := range []string{
			"from a laptop", "on my mainframe", "from today", "for other accounts",
			"were expected", "will there be", "in a single file", "in the last hour",
			"at the highest speed", "before restarting", "without failures", "by a specific model",
			"per minute", "and damaged words", "during the benchmark", "should there be",
		} {
			q := "How many " + subject + " " + qualifier + "?"
			if name, asked := requestedCounter(q); unsupportedScope(q) == "" && (name != "" || !asked) {
				t.Errorf("unverified qualifier allowed in %q", q)
			}
		}
	}
	for _, q := range []string{
		"How many?", "Number of words?", "How many can you recover?", "How many words should be checked?",
		"Number of files restored", "How many words might it fix?", "How many times did it reject a file?",
		"How many routed decisions were rejected?", "Clear the fallback count", "How many backups do I have?",
		"Total bytes scanned", "How many model values are corrupt?", "How many words did the other computer recover?",
		"How many model values will you load?", "How many words were not rejected?", "Count of invalid certificates",
		"How many words did you check or recover?", "Number of model values in a file named demo.v14",
	} {
		if name, asked := requestedCounter(q); unsupportedScope(q) == "" && (name != "" || !asked) {
			t.Errorf("unsupported request matched %q in %q", name, q)
		}
	}
}
