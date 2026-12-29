package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestManagedSnapshotIsFreshAndNeverReusedAfterRepair(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "managed.v14")
	previous := []byte("stale")
	if msg, err := ensureMindSnapshot(path, &previous); err != nil || msg != "" || previous != nil {
		t.Fatalf("installation needs an independent readback: %q %v", msg, err)
	}
	var snapshot []byte
	if msg, err := ensureMindSnapshot(path, &snapshot); err != nil || msg != "" || !bytes.Equal(snapshot, stockMind) || &snapshot[0] == &stockMind[0] {
		t.Fatalf("healthy snapshot: %q %v", msg, err)
	}
	want, err := ScrubAgentWeights(path)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := localFileScans.scrubMindSnapshot(path, snapshot)
	if err != nil || actual != want || actual.Valid != 5623808 || actual.Detected != 0 {
		t.Fatalf("scrub mismatch: %+v %+v %v", actual, want, err)
	}
	for _, bad := range []int{0, len(snapshot) / 2, len(snapshot) - 1} {
		damaged := bytes.Clone(stockMind)
		damaged[bad] ^= 1
		if err := os.WriteFile(path, damaged, 0600); err != nil {
			t.Fatal(err)
		}
		if msg, err := ensureMindSnapshot(path, &snapshot); err != nil || msg == "" || snapshot != nil {
			t.Fatalf("repair at %d: %q %v", bad, msg, err)
		}
		if err := verifyPackedCopy(path, stockMind); err != nil {
			t.Fatal(err)
		}
		if _, err = ensureMindSnapshot(path, &snapshot); err != nil || !bytes.Equal(snapshot, stockMind) {
			t.Fatal("fresh check failed")
		}
	}
}

func TestManagedSnapshotClearsBeforeFailure(t *testing.T) {
	data := []byte("stale")
	if _, err := ensureMindSnapshot(t.TempDir(), &data); err == nil || data != nil {
		t.Fatal("non-file accepted")
	}
}

func TestRepeatedGuideChecksValidateExactContents(t *testing.T) {
	old := dataDirOverride
	dataDirOverride = t.TempDir()
	defer func() { dataDirOverride = old }()
	svc, err := NewService(DefaultConfig())
	if err != nil || !svc.managed {
		t.Fatalf("managed fixture unavailable: %v", err)
	}
	counts := svc.vault.Counters()
	for i := 0; i < 4; i++ {
		if i == 2 {
			st, err := os.Stat(svc.agentPath)
			if err != nil {
				t.Fatal(err)
			}
			damaged := bytes.Clone(stockMind)
			damaged[len(damaged)-2] ^= 15
			if err = os.WriteFile(svc.agentPath, damaged, 0600); err != nil {
				t.Fatal(err)
			}
			if err = os.Chtimes(svc.agentPath, st.ModTime(), st.ModTime()); err != nil {
				t.Fatal(err)
			}
		}
		svc.finishCheck()
		if svc.health.Problem != "" || svc.verifiedMind == nil {
			t.Fatalf("check %d: %+v", i, svc.health)
		}
		if err = verifyPackedCopy(svc.agentPath, stockMind); err != nil {
			t.Fatal(err)
		}
		want, err := ScrubAgentWeights(svc.agentPath)
		if err != nil {
			t.Fatal(err)
		}
		counts.add(want)
		if got := svc.vault.Counters(); got != counts {
			t.Fatalf("check %d: got %+v want %+v", i, got, counts)
		}
		if i == 2 && len(svc.health.Notes) == 0 {
			t.Fatal("missed same-size, same-time replacement")
		}
	}
}
