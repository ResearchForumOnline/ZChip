package gguf

import (
	"encoding/json"
	"os"
	"testing"
)

// A second record, captured from the public Hub LFS metadata at two
// immutable revisions. Verify individual names, including transpositions
// which an aggregate byte count cannot detect. No network in the tests.
func TestPublishedCatalogue(t *testing.T) {
	evidence, err := os.ReadFile("testdata/releases.json")
	if err != nil {
		t.Fatal(err)
	}
	var records []struct {
		Repository, Revision string
		Files                map[string]struct {
			Bytes  int64
			SHA256 string
		}
	}
	if err := json.Unmarshal(evidence, &records); err != nil {
		t.Fatal(err)
	}
	seen := make(map[string]bool)
	if len(records) != 2 {
		t.Fatal("need both release manifests")
	}
	for _, family := range records {
		if len(family.Revision) != 40 || family.Repository == "" || len(family.Files) != 8 {
			t.Fatalf("incomplete release %s", family.Repository)
		}
		for name, file := range family.Files {
			expected := release{bytes: file.Bytes, hash: file.SHA256}
			if actual, ok := known(name); !ok || actual != expected || seen[name] {
				t.Fatalf("release mismatch %s at %s", name, family.Revision)
			}
			seen[name] = true
		}
	}
	if len(seen) != len(releases) {
		t.Fatal("unverified catalogue entries")
	}
}
