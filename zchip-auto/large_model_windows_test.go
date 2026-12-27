//go:build windows

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
	"zchip-code/gguf"
)

// TestRealQwenManagedLarge reads an explicitly supplied reference and damages
// only an exclusively created scratch file. The service never reads this variable.
func TestRealQwenManagedLarge(t *testing.T) {
	orig := os.Getenv("ZCHIP_TEST_QWEN_COPY")
	if orig == "" {
		t.Skip("optional large-file test requires a verified offline copy")
	}
	if !filepath.IsAbs(orig) || ensureLocalPath(orig) != nil {
		t.Fatal("supply an ordinary local source on healthy storage")
	}
	info, err := os.Lstat(orig)
	if err != nil || !info.Mode().IsRegular() || info.Size() != 5629109120 {
		t.Fatal("wrong input size")
	}
	root := t.TempDir()
	if gguf.CanStage(filepath.Join(root, "scratch"), 5629109120, false, 5629109120+diskReserve+(64<<20)) != nil {
		t.Fatal("allow space for two copies, recovery and reserve")
	}
	dir := filepath.Join(root, "blobs")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, ollamaModelNames()[1])
	m, ok := targetFor(p)
	if !ok || m.pin != qwenPin {
		t.Fatal("pin")
	}
	in, err := os.Open(orig)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	temp, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(temp, h), in)
	if temp.Close() != nil || e != nil || n != m.size || hex.EncodeToString(h.Sum(nil)) != m.pin {
		t.Fatal("copy", n, e)
	}
	t.Log("pinned copy", n)
	loc := modelLocations{ollama: root}
	w := &modelWatch{cache: filepath.Join(root, "receipts.json"), discover: func(ctx context.Context) ([]string, error) { return discoverAtModelLocations(ctx, loc) }, lookup: targetFor, guard: diskCheckAllowed, room: gguf.CanStage, idle: func() bool { return true }, pause: func() PauseReason { return PauseNone }, now: time.Now}
	pass := func(state string, manual bool) {
		start := time.Now()
		r := watchPass(t, w, manual, state)
		if state == "repaired" && r.Blocks != 5 {
			t.Fatal("expected five damaged blocks", r.Blocks)
		}
		t.Logf("state=%s blocks=%d record=%d elapsed=%.3f seconds", r.State, r.Blocks, r.RecordBytes, time.Since(start).Seconds())
	}
	old := time.Now().Add(-5 * time.Minute)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	pass("protected", false)
	pass("protected", false)
	pass("healthy", true)
	f, err := os.OpenFile(p, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, pos := range []int64{0, 65550, 1<<30 + 37, 4<<30 + 41} {
		var b [1]byte
		if _, err := f.ReadAt(b[:], pos); err != nil {
			t.Fatal(err)
		}
		b[0] ^= 4
		if _, err := f.WriteAt(b[:], pos); err != nil {
			t.Fatal(err)
		}
	}
	if f.Truncate(m.size-13) != nil || f.Close() != nil {
		t.Fatal("failed injection")
	}
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	pass("repaired", false)
	after, err := os.Stat(p)
	if err != nil || after.Size() != m.size-13 {
		t.Fatal("source touched")
	}
	out, err := os.Open(m.out)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	h.Reset()
	n, e = io.Copy(h, out)
	if n != m.size || e != nil || fmt.Sprintf("%x", h.Sum(nil)) != m.pin {
		t.Fatal("mismatch")
	}
	t.Logf("source remained truncated. Output %d bytes SHA-256 %x", n, h.Sum(nil))
}
