//go:build windows

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"zchip-code/gguf"
)

// Use only a disposable synthetic model. The production catalogue and
// Windows path checks stay in use. No test examines the account's models.
func testWatch(t *testing.T, n int, blob bool) (*modelWatch, modelTarget, []byte) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, gguf.ModelNames()[0])
	if blob {
		if err := os.Mkdir(filepath.Join(dir, "blobs"), 0700); err != nil {
			t.Fatal(err)
		}
		path = filepath.Join(dir, "blobs", ollamaModelNames()[1])
	}
	target, ok := targetFor(path)
	if !ok {
		t.Fatal("missing catalogue entry")
	}
	data := make([]byte, n)
	for i := range data {
		data[i] = byte(i*17 + i/239)
	}
	copy(data, "GGUF\x03\x00\x00\x00")
	digest := sha256.Sum256(data)
	target.pin = hex.EncodeToString(digest[:])
	target.size = int64(len(data))
	writeModelFixture(t, path, data)
	w := &modelWatch{
		cache: filepath.Join(dir, "receipts.json"), wake: make(chan bool, 1),
		discover: func(context.Context) ([]string, error) { return []string{path, path}, nil },
		lookup:   func(p string) (modelTarget, bool) { return target, p == path },
		guard:    func(context.Context, string) error { return nil },
		room: func(p string, n int64, record bool, reserve int64) error {
			if n != target.size || reserve != 5<<30 || (record && p != target.record) || (!record && p != target.out) {
				t.Error("incorrect preflight")
			}
			return nil
		},
		// The test's simulated idle PC must not depend on unrelated host load.
		newProbe: func() func() int { return func() int { return 0 } },
		idle:     func() bool { return true }, pause: func() PauseReason { return PauseNone }, now: time.Now,
	}
	return w, target, data
}

func writeModelFixture(t *testing.T, p string, b []byte) {
	t.Helper()
	if err := os.WriteFile(p, b, 0600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-3 * time.Minute)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
}
func checkModelBytes(t *testing.T, p string, b []byte) {
	t.Helper()
	got, err := os.ReadFile(p)
	if err != nil || !bytes.Equal(got, b) {
		t.Fatalf("wrong bytes in %s: %v", filepath.Base(p), err)
	}
}
func checkModelAbsent(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if _, err := os.Lstat(p); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unexpected file %s, %v", p, err)
		}
	}
}
func watchPass(t *testing.T, w *modelWatch, manual bool, state string) modelResult {
	t.Helper()
	w.scan(context.Background(), manual, func() bool { return false })
	s := w.snapshot()
	if s.State != "ready" || s.Active || s.Incomplete || len(s.Items) != 1 || s.Items[0].State != state {
		t.Fatalf("wanted %s, got %+v", state, s)
	}
	return s.Items[0]
}
func TestWatchRoundTrip(t *testing.T) {
	// 513 blocks, five lanes. Damage the header, another block and the tail.
	w, m, good := testWatch(t, 32<<20+37, false)
	first := watchPass(t, w, false, "protected")
	if first.Checked == "" || first.RecordBytes < 1 {
		t.Fatal(first)
	}
	b, err := os.ReadFile(w.cache)
	if err != nil || strings.Contains(strings.ToLower(string(b)), strings.ToLower(filepath.Base(m.path))) || bytes.Contains(b, []byte(m.pin)) {
		t.Fatal("unexpected path or digest in receipt", err)
	}
	w.idle = func() bool { return false }
	watchPass(t, w, false, "protected")
	watchPass(t, w, true, "healthy")
	w.idle = func() bool { return true }
	damaged := bytes.Clone(good[:len(good)-13])
	damaged[0] ^= 1
	damaged[65540] ^= 4
	writeModelFixture(t, m.path, damaged)
	r := watchPass(t, w, false, "repaired")
	if r.Output != m.out || r.Blocks != 3 || r.Checked == "" {
		t.Fatal(r)
	}
	checkModelBytes(t, m.path, damaged)
	checkModelBytes(t, m.out, good)
	watchPass(t, w, true, "repaired")
	// An existing different file of exactly the same length is not ours.
	other := bytes.Clone(good)
	other[88] ^= 1
	writeModelFixture(t, m.out, other)
	watchPass(t, w, true, "existing")
	checkModelBytes(t, m.out, other)
	checkModelBytes(t, m.path, damaged)
}
func TestWatchRefusals(t *testing.T) {
	w, m, good := testWatch(t, 2<<20+37, true)
	writeModelFixture(t, m.path, good[:len(good)-1])
	if r := watchPass(t, w, false, "incomplete"); !strings.Contains(r.Detail, "1 byte short") {
		t.Fatal(r.Detail)
	}
	writeModelFixture(t, m.path, append(bytes.Clone(good), 1, 2, 3))
	if r := watchPass(t, w, true, "oversized"); !strings.Contains(r.Detail, "3 bytes larger") {
		t.Fatal(r.Detail)
	}
	checkModelAbsent(t, m.record, m.out, w.cache)
	broken := bytes.Clone(good)
	broken[25] ^= 4
	writeModelFixture(t, m.path, broken)
	watchPass(t, w, false, "untrusted")
	checkModelAbsent(t, m.record, m.out)
	writeModelFixture(t, m.path, good)
	watchPass(t, w, true, "protected")
	broken[65552] ^= 1 // same lane in this small file
	writeModelFixture(t, m.path, broken)
	watchPass(t, w, true, "collision")
	checkModelAbsent(t, m.out)
	checkModelBytes(t, m.path, broken)
	writeModelFixture(t, m.record, []byte("bad record"))
	watchPass(t, w, true, "attention")
	checkModelAbsent(t, m.out)
	checkModelBytes(t, m.record, []byte("bad record"))
}
func TestWatchSchedulingAndSpace(t *testing.T) {
	w, m, b := testWatch(t, 1<<20, false)
	w.scan(context.Background(), true, func() bool { return true })
	if w.snapshot().State != "stopped" {
		t.Fatal(w.snapshot())
	}
	guard := w.guard
	w.guard = func(context.Context, string) error { return errors.New("retry") }
	watchPass(t, w, true, "disk")
	w.guard = guard
	w.idle = func() bool { return false }
	watchPass(t, w, false, "idle")
	for _, reason := range []PauseReason{PauseBattery, PauseLoad} {
		w.pause = func() PauseReason { return reason }
		watchPass(t, w, true, "busy")
	}
	w.pause = func() PauseReason { return PauseNone }
	room := w.room
	deny := func(string, int64, bool, int64) error { return errors.New("space") }
	w.room = deny
	watchPass(t, w, true, "space")
	checkModelAbsent(t, m.record, m.out, w.cache)
	w.room = room
	watchPass(t, w, true, "protected")
	future := time.Now().Add(nextFullCheck + time.Minute)
	w.now = func() time.Time { return future }
	watchPass(t, w, false, "idle")
	w.idle = func() bool { return true }
	w.room = deny
	watchPass(t, w, false, "healthy") // no write required
	b[100] ^= 16
	writeModelFixture(t, m.path, b)
	watchPass(t, w, true, "space")
	checkModelAbsent(t, m.out)
	checkModelBytes(t, m.path, b)
	w.room = room
	watchPass(t, w, false, "repaired")
}
func TestWatchInterruptedStage(t *testing.T) {
	for _, duringRepair := range []bool{false, true} {
		w, m, b := testWatch(t, 1<<20, false)
		if duringRepair {
			watchPass(t, w, false, "protected")
			b[78] ^= 4
			writeModelFixture(t, m.path, b)
		}
		// Simulate user input in the middle of a stage, then the Off switch.
		w.idle = func() bool {
			s := w.snapshot()
			if duringRepair {
				return s.Phase != "repair"
			}
			return s.Phase != "protect"
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		done := make(chan struct{})
		go func() { defer close(done); w.scan(ctx, false, func() bool { return false }) }()
		for w.snapshot().State != "paused" && ctx.Err() == nil {
			select {
			case <-done:
				cancel()
				t.Fatal("ended before pause", w.snapshot())
			case <-time.After(time.Millisecond):
			}
		}
		if ctx.Err() != nil || w.request(true) {
			cancel()
			<-done
			t.Fatal("did not pause exclusively")
		}
		w.stop()
		<-done
		cancel()
		if w.snapshot().State != "stopped" {
			t.Fatal(w.snapshot())
		}
		checkModelBytes(t, m.path, b)
		checkModelAbsent(t, m.out)
		names, err := os.ReadDir(filepath.Dir(m.path))
		want := 1
		if duringRepair {
			want = 3
		}
		if err != nil || len(names) != want {
			t.Fatalf("stage not discarded %v %v", names, err)
		}
	}
}
