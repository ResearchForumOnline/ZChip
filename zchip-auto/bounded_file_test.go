package main

import (
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func oversizeFixture(t *testing.T, path string, limit int64) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, limit+1); err != nil {
		t.Fatal(err)
	}
}

func TestBoundedReads(t *testing.T) {
	path := vaultFixture(t, []byte("test"))
	if b, err := readBoundedFile(path, 4); err != nil || string(b) != "test" {
		t.Fatalf("exactly at limit: %q, %v", b, err)
	}
	if b, err := readBoundedFile(path, 3); b != nil || !errors.Is(err, errFileLimit) {
		t.Fatalf("past limit: %q, %v", b, err)
	}
	if _, err := readBoundedFile(filepath.Dir(path), 4); err == nil {
		t.Fatal("directory accepted as a regular file")
	}
	if _, err := readBoundedFile(path+".missing", 4); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing file: %v", err)
	}
}

func TestOversizedMetadataIsPreserved(t *testing.T) {
	old := dataDirOverride
	dir := t.TempDir()
	dataDirOverride = dir
	t.Cleanup(func() { dataDirOverride = old })
	config := filepath.Join(dir, "config.json")
	oversizeFixture(t, config, maxConfigBytes)
	if _, _, err := LoadConfig(); !errors.Is(err, errFileLimit) {
		t.Fatalf("config: %v", err)
	}
	certs := filepath.Join(dir, "certificates.json")
	oversizeFixture(t, certs, maxCertificateBytes)
	if _, err := LoadCertStore(Config{CertificatesPath: certs}); !errors.Is(err, errFileLimit) {
		t.Fatalf("certificates: %v", err)
	}
	path := filepath.Join(dir, "calibration.json")
	oversizeFixture(t, path, maxCalibrationBytes)
	if _, err := LoadCalibration(); !errors.Is(err, errFileLimit) {
		t.Fatalf("calibration: %v", err)
	}
	if _, err := safeCalibration(&Health{}); !errors.Is(err, errFileLimit) {
		t.Fatalf("oversized calibration: %v", err)
	}
	if err := SaveCalibration(&Calibration{Date: strings.Repeat("a", maxCalibrationBytes)}); !errors.Is(err, errFileLimit) {
		t.Fatalf("saved unreadable calibration: %v", err)
	}
	for path, limit := range map[string]int64{config: maxConfigBytes, certs: maxCertificateBytes, path: maxCalibrationBytes} {
		if info, err := os.Stat(path); err != nil || info.Size() != limit+1 {
			t.Fatalf("changed oversized file %s: %v, %v", path, info, err)
		}
	}
	requireVaultEntries(t, path, 3)
}

func TestBoundedLegacyAdoption(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	oversizeFixture(t, filepath.Join(src, "config.json"), maxConfigBytes)
	oversizeFixture(t, filepath.Join(src, "decisions.jsonl"), maxLegacyLogBytes)
	data := []byte(`{"wins":{}}`)
	if err := os.WriteFile(filepath.Join(src, "calibration.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if names := adoptLegacyStateFrom(dst, []string{src}); len(names) != 1 || names[0] != "calibration.json" {
		t.Fatalf("adopted %v", names)
	}
	path := filepath.Join(dst, "calibration.json")
	if err := writeLegacyCopy(path, []byte("later launch")); !errors.Is(err, os.ErrExist) {
		t.Fatalf("overwrote existing file: %v", err)
	}
	requireVaultBytes(t, path, data)
	requireVaultEntries(t, path, 2) // calibration and marker
}

func TestMindLimits(t *testing.T) {
	path := vaultFixture(t, binary.LittleEndian.AppendUint32([]byte(agentMagic), maxMindHeaderBytes+1))
	for _, test := range []string{"header", "file"} {
		if test == "file" {
			oversizeFixture(t, path, maxMindBytes)
		}
		if model, status, err := LoadAgentWeights(path); model != nil || err != nil || status.Mode != ModeRuleFallback || !strings.Contains(status.Reason, errFileLimit.Error()) {
			t.Fatalf("oversized %s: %+v, %v", test, status, err)
		}
		if _, err := ScrubAgentWeights(path); !errors.Is(err, errFileLimit) {
			t.Fatalf("oversized %s: %v", test, err)
		}
	}
	if info, err := os.Stat(path); err != nil || info.Size() != maxMindBytes+1 {
		t.Fatalf("modified oversized sidecar: %v, %v", info, err)
	}
}

func TestInvalidMindTables(t *testing.T) {
	valid := mindTensorEntry{Name: "a", Rows: 2, Count: 4, Shape: []int{2, 2}}
	for name, entries := range map[string][]mindTensorEntry{
		"empty":            nil,
		"duplicate":        {valid, valid},
		"blank":            {{Name: " ", Rows: 1, Count: 1}},
		"no values":        {{Name: "a", Rows: 1}},
		"negative shape":   {{Name: "a", Rows: 1, Count: 4, Shape: []int{1, -4}}},
		"zero shape":       {{Name: "a", Rows: 1, Count: 4, Shape: []int{1, 0}}},
		"overflow":         {{Name: "a", Rows: 2, Count: 4, Shape: []int{2, math.MaxInt, math.MaxInt, 2}}},
		"product mismatch": {{Name: "a", Rows: 2, Count: 4, Shape: []int{2, 1}}},
		"row mismatch":     {{Name: "a", Rows: 2, Count: 4, Shape: []int{1, 4}}},
	} {
		if err := validateMindHeader(mindHeader{Format: 1, Tensors: entries}); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestMixedMindShapesAndScales(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mind.v14")
	tensors := []fixtureTensor{
		{name: "legacy", scales: []float32{1}, ints: []int8{0}},
		{name: "vector", shape: []int{3}, scales: []float32{1}, ints: []int8{2, 0, -2}},
		{name: "matrix", shape: []int{2, 2}, scales: []float32{1, 2}, ints: []int8{1, 2, 3, 4}},
	}
	if err := WriteAgentWeights(path, tensors); err != nil {
		t.Fatal(err)
	}
	if model, status, err := LoadAgentWeights(path); err != nil || model == nil || status.Valid != 8 || status.Tensors != 3 {
		t.Fatalf("valid shapes failed: %+v, %v", status, err)
	}
	if counts, err := ScrubAgentWeights(path); err != nil || counts.Valid != 8 {
		t.Fatalf("scrub: %+v, %v", counts, err)
	}
	for _, scale := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		tensors[2].scales[1] = float32(scale)
		if err := WriteAgentWeights(path, tensors); err != nil {
			t.Fatal(err)
		}
		if model, status, err := LoadAgentWeights(path); err != nil || model != nil || status.Mode != ModeRuleFallback {
			t.Fatalf("scale %g accepted: %+v, %v", scale, status, err)
		}
		if _, err := ScrubAgentWeights(path); err == nil {
			t.Fatalf("scrub accepted scale %g", scale)
		}
	}
}
