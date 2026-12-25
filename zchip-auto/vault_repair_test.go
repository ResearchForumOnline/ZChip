package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func vaultFixture(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "weights.v14")
	if err := os.WriteFile(path, data, 0640); err != nil {
		t.Fatal(err)
	}
	return path
}

func requireVaultBytes(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("%s: got %x (%v), want %x", path, got, err, want)
	}
}

func requireVaultEntries(t *testing.T, path string, count int) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != count {
		t.Fatalf("expected %d files, got %v (%v)", count, entries, err)
	}
}

func TestVaultRepairAndBackup(t *testing.T) {
	for _, tc := range []struct {
		name string
		last uint16
		run  func(string, int) (VaultCounters, error)
	}{
		{"V14", Codewords[5], ScrubPackedFile},
		{"mixed", CodewordsFp[5], func(path string, n int) (VaultCounters, error) {
			return ScrubPackedFileV2(path, n, []int{2, 1}, []byte{2})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clean := PackWords([]uint16{Codewords[0], Codewords[1], tc.last})
			damaged := PackWords([]uint16{Codewords[0] ^ 3, Codewords[1], tc.last ^ 1})
			path := vaultFixture(t, damaged)
			before, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			c, err := tc.run(path, 3)
			if err != nil || c.Valid != 1 || c.Recovered != 2 || c.Rejected != 0 || c.Detected != 2 {
				t.Fatalf("repair: %+v (%v)", c, err)
			}
			after, err := os.Stat(path)
			if err != nil || before.Mode().Perm() != after.Mode().Perm() {
				t.Fatalf("permissions changed: %v -> %v (%v)", before, after, err)
			}
			requireVaultBytes(t, path, clean)
			backups, err := filepath.Glob(path + ".bak-*")
			if err != nil || len(backups) != 1 {
				t.Fatalf("backups: %v (%v)", backups, err)
			}
			requireVaultBytes(t, backups[0], damaged)
			c, err = tc.run(path, 3)
			if err != nil || c.Valid != 3 || c.Detected != 0 {
				t.Fatalf("rescan: %+v (%v)", c, err)
			}
			requireVaultEntries(t, path, 2)
			if err := os.WriteFile(path, damaged, 0640); err != nil {
				t.Fatal(err)
			}
			if _, err := tc.run(path, 3); err != nil {
				t.Fatal(err)
			}
			requireVaultEntries(t, path, 3)
			requireVaultBytes(t, backups[0], damaged)
		})
	}
}

func TestVaultInvalidStreams(t *testing.T) {
	damaged := PackWords([]uint16{Codewords[1] ^ 1, Codewords[2]})
	path := vaultFixture(t, damaged)
	for _, n := range []int{-1, 0, 1, 3, math.MaxInt} {
		if _, err := ScrubPackedFile(path, n); err == nil {
			t.Fatalf("accepted n=%d", n)
		}
	}
	for _, rows := range [][]int{{-1, 3}, {1}, {math.MaxInt, math.MaxInt, 4}} {
		if _, err := ScrubPackedFileV2(path, 2, rows, []byte{0}); err == nil {
			t.Fatalf("accepted rows %v", rows)
		}
	}
	if _, err := ScrubPackedFileV2(path, 2, []int{2}, nil); err == nil {
		t.Fatal("accepted missing role map")
	}
	requireVaultBytes(t, path, damaged)
	requireVaultEntries(t, path, 1)
	damaged[len(damaged)-1] |= 0x80
	padded := vaultFixture(t, damaged)
	if _, err := ScrubPackedFile(padded, 2); err == nil {
		t.Fatal("accepted nonzero padding")
	}
	requireVaultBytes(t, padded, damaged)
}

func TestVaultRejectPreventsPartialRepair(t *testing.T) {
	data := PackWords([]uint16{Codewords[0] ^ 1, Codewords[1] ^ 7})
	path := vaultFixture(t, data)
	c, err := ScrubPackedFile(path, 2)
	if err != nil || c.Recovered != 1 || c.Rejected != 1 {
		t.Fatalf("got %+v (%v)", c, err)
	}
	requireVaultBytes(t, path, data)
	requireVaultEntries(t, path, 1)
}

func TestVaultStaleAndReadOnly(t *testing.T) {
	data := PackWords([]uint16{Codewords[0] ^ 1})
	path := vaultFixture(t, data)
	original, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	newer := PackWords([]uint16{Codewords[1] ^ 1})
	if err := os.WriteFile(path, newer, 0640); err != nil {
		t.Fatal(err)
	}
	if err := replacePacked(path, original, data, PackWords([]uint16{Codewords[0]})); err == nil {
		t.Fatal("overwrote a same-size edit")
	}
	if err := os.Chmod(path, 0444); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(path, 0640)
	if _, err := ScrubPackedFile(path, 1); err == nil {
		t.Fatal("replaced read-only file")
	}
	requireVaultBytes(t, path, newer)
	requireVaultEntries(t, path, 1)
}

func TestMindMalformedDimensions(t *testing.T) {
	for _, tc := range []struct{ format, rows, count int }{
		{1, 2, 3}, {1, math.MaxInt, 0}, {1, 0, 3}, {1, 1, math.MaxInt}, {2, 1, 3},
	} {
		header, err := json.Marshal(mindHeader{Format: tc.format, Tensors: []mindTensorEntry{{Name: "t", Rows: tc.rows, Count: tc.count}}})
		if err != nil {
			t.Fatal(err)
		}
		data := binary.LittleEndian.AppendUint32([]byte(agentMagic), uint32(len(header)))
		data = append(data, header...)
		data = append(data, make([]byte, 8)...)
		data = append(data, PackWords(Codewords[:3])...)
		path := vaultFixture(t, data)
		if model, status, err := LoadAgentWeights(path); err != nil || model != nil || status.Mode != ModeRuleFallback {
			t.Fatalf("loader accepted %+v: %+v (%v)", tc, status, err)
		}
		if _, err := ScrubAgentWeights(path); err == nil {
			t.Fatalf("scrubber accepted %+v", tc)
		}
		requireVaultBytes(t, path, data)
	}
}
