//go:build windows && amd64

package archive

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestShortOutputPreflight(t *testing.T) {
	// collect only enumerates inputs. Never write to a system folder.
	input := filepath.Join(t.TempDir(), "input.bin")
	if err := os.WriteFile(input, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{t.TempDir(), os.Getenv("ProgramFiles")} {
		if dir == "" {
			continue
		}
		name, err := syscall.UTF16PtrFromString(dir)
		if err != nil {
			continue
		}
		buf := make([]uint16, 32768)
		n, err := syscall.GetShortPathName(name, &buf[0], uint32(len(buf)))
		if err != nil || n == 0 || n >= uint32(len(buf)) {
			continue
		}
		alias := syscall.UTF16ToString(buf[:n])
		resolved, err := filepath.EvalSymlinks(alias)
		if err != nil || alias == resolved {
			continue
		}
		if _, err = collect(context.Background(), []string{input}, filepath.Join(alias, "unused.zip")); err != nil {
			t.Fatal(err)
		}
		if ordinarySpelling(alias, filepath.Dir(input)) {
			t.Fatal("unrelated path accepted as an alias")
		}
		t.Log("ordinary short alias accepted during read-only preflight")
		return
	}
	t.Skip("no ordinary short directory alias available")
}

func TestRejectRedirectedOutputPreflight(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real")
	link := filepath.Join(root, "link~1")
	if err := os.Mkdir(real, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if ordinarySpelling(link, real) {
		t.Fatal("symlink accepted")
	}
	if _, err := collect(context.Background(), []string{real}, filepath.Join(link, "unused.zip")); err == nil {
		t.Fatal("redirected folder accepted")
	}
}
