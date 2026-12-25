package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRepairPreservesIndependentBackup(t *testing.T) {
	original := PackWords([]uint16{Codewords[1] ^ 3})
	path := vaultFixture(t, original)
	alias := path + ".alias"
	if err := os.Link(path, alias); err != nil {
		t.Skip(err)
	}
	if _, err := ScrubPackedFile(path, 1); err != nil {
		t.Fatal(err)
	}
	backups, _ := filepath.Glob(path + ".bak-*")
	if len(backups) != 1 {
		t.Fatal("missing backup")
	}
	if err := os.WriteFile(alias, []byte("later edit"), 0600); err != nil {
		t.Fatal(err)
	}
	requireVaultBytes(t, backups[0], original)
	requireVaultBytes(t, path, PackWords([]uint16{Codewords[1]}))
}
