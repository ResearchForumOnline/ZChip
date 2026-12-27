package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"zchip-code/gguf"
)

func TestGGUFAutoLifecycle(t *testing.T) {
	dir := t.TempDir()
	model := filepath.Join(dir, "my model.gguf")
	side := filepath.Join(dir, "recovery.zcr")
	orig := append([]byte("GGUF\x03\x00\x00\x00"), make([]byte, 200000)...)
	pin := fmt.Sprintf("%x", sha256.Sum256(orig))
	write := func(b []byte) {
		t.Helper()
		if e := os.WriteFile(model, b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	call := func(op string, want string, success bool) gguf.Report {
		t.Helper()
		var buf bytes.Buffer
		err := runGGUF([]string{op, "-sha256", pin, "-recovery", side, "-json", model}, &buf)
		var r gguf.Report
		if (err == nil) != success || json.Unmarshal(buf.Bytes(), &r) != nil || r.Status != want || r.SHA256 != pin || !r.Pinned {
			t.Fatalf("got %q, err %v, want %s", buf.String(), err, want)
		}
		return r
	}
	write(orig)
	call("auto", "protected", true)
	call("auto", "healthy", true)
	out := model + ".recovered.gguf"
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("created output for clean file")
	}
	bad := bytes.Clone(orig)
	bad[0] ^= 1
	write(bad)
	check := call("check", "recoverable", false)
	if check.DamagedBlocks != 1 || check.ActualSHA256 == pin || check.ActualSHA256 != fmt.Sprintf("%x", sha256.Sum256(bad)) {
		t.Fatal("wrong fault report")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("check wrote a model")
	}
	call("auto", "repaired", true)
	var buf bytes.Buffer
	if err := runGGUF([]string{"auto", "-sha256", pin, "-recovery", side, model}, &buf); err == nil {
		t.Fatal("overwrote repair")
	}
	for p, expect := range map[string][]byte{model: bad, out: orig} {
		result, err := os.ReadFile(p)
		if err != nil || !bytes.Equal(result, expect) {
			t.Fatal("unexpected file change", p, err)
		}
	}
}
func TestGGUFRejectsUnclearCommands(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.gguf")
	for _, cmd := range [][]string{
		{"auto", path}, {"auto", "-trust-local", path}, {"repair", path}, {"check", "-out", path, path},
		{"protect", path}, {"check", "-trust-local", path}, {"delete", path}, {"protect", "-sha256", "invalid", path},
		{"auto", "-sha256", fmt.Sprintf("%064x", 1), path, "extra"},
	} {
		var buf bytes.Buffer
		if err := runGGUF(cmd, &buf); err == nil || buf.Len() != 0 {
			t.Fatal(cmd, "unexpected success")
		}
	}
}
