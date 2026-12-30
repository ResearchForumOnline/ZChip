//go:build windows

package main

import (
	"syscall"
	"testing"
)

// Pure ownership tests. Never open the runner's real Run key.
func TestRunEntryOwnership(t *testing.T) {
	expected := "\"F:\\A B\\ZChip Auto.exe\" run"
	raw, _ := syscall.UTF16FromString(expected)
	if !ownsRunEntry(syscall.REG_SZ, raw, expected) {
		t.Fatal("setup launcher not recognized")
	}
	for _, s := range []string{"", "\"F:\\Other\\ZChip Auto.exe\" run", expected + " --different", expected + " extra"} {
		words, _ := syscall.UTF16FromString(s)
		if ownsRunEntry(syscall.REG_SZ, words, expected) {
			t.Fatalf("accepted unrelated entry %q", s)
		}
	}
	if ownsRunEntry(syscall.REG_EXPAND_SZ, raw, expected) || ownsRunEntry(syscall.REG_SZ, raw[:len(raw)-1], expected) || ownsRunEntry(syscall.REG_SZ, append(raw, 65, 0), expected) {
		t.Fatal("accepted foreign type or malformed payload")
	}
}
