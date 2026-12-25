package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBundleRuntime(t *testing.T) {
	dir := t.TempDir()
	if p, e := bundledRuntime(dir); p != "" || e != nil {
		t.Fatal("missing bundle should permit PATH fallback")
	}
	if e := os.Mkdir(filepath.Join(dir, "runtime"), 0700); e != nil {
		t.Fatal(e)
	}
	exe := filepath.Join(dir, "runtime", "zmath.exe")
	if e := os.WriteFile(exe, []byte("damaged"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, err := bundledRuntime(dir); err == nil {
		t.Fatal("damaged runtime accepted")
	}
	if e := os.Truncate(exe, 9727488); e != nil {
		t.Fatal(e)
	}
	if _, err := bundledRuntime(dir); err == nil {
		t.Fatal("same-size damaged runtime accepted")
	}
}
