package gguf

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKnownReleases(t *testing.T) {
	if len(releases) != 16 {
		t.Fatal("models missing")
	}
	var total int64
	var pins = map[string]bool{}
	for name, r := range releases {
		if validatePin(r.hash) != nil || r.hash == "" || pins[r.hash] || r.bytes <= 0 {
			t.Error(name)
		}
		pins[r.hash] = true
		total += r.bytes
		if v, ok := known(filepath.Join("with spaces", strings.ToLower(name))); !ok || v != r {
			t.Error(name)
		}
		for _, bad := range []string{"x" + name, name + ".part", strings.Replace(name, "-", "–", 1)} {
			if _, ok := known(bad); ok {
				t.Fatal("accepted", bad)
			}
		}
	}
	if total != 461486081088 {
		t.Fatalf("unexpected total %d", total)
	}
}
func TestAutoReleaseLifecycle(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test model.gguf")
	orig := append([]byte("GGUF\x03\x00\x00\x00"), make([]byte, 65536)...)
	hash := fmt.Sprintf("%x", sha256.Sum256(orig))
	act := func() (Report, error) {
		return autoWith(ctx, path, "", "", func(name string) (release, bool) { return release{int64(len(orig)), hash}, name == path })
	}
	write := func(b []byte) {
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(orig[:64])
	if _, err := act(); err == nil {
		t.Fatal("short first protection")
	}
	bad := bytes.Clone(orig)
	bad[60] = 1
	write(bad)
	if _, err := act(); err == nil {
		t.Fatal("wrong bytes enrolled by name")
	}
	if _, err := os.Stat(path + ".zcr"); !os.IsNotExist(err) {
		t.Fatal("created invalid recovery file")
	}
	write(orig)
	for _, s := range []string{"protected", "healthy", "repaired"} {
		if s == "repaired" {
			write(bad)
		}
		r, e := act()
		if e != nil || r.Status != s || r.SHA256 != hash || !r.Pinned {
			t.Fatalf("%s failed %v %+v", s, e, r)
		}
	}
	for p, b := range map[string][]byte{path: bad, path + ".recovered.gguf": orig} {
		got, err := os.ReadFile(p)
		if err != nil || !bytes.Equal(got, b) {
			t.Error(p)
		}
	}
}
