package gguf

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func save(t *testing.T, p string, b []byte) {
	t.Helper()
	if err := os.WriteFile(p, b, 0600); err != nil {
		t.Fatal(err)
	}
}
func read(t *testing.T, p string) []byte {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
func absent(t *testing.T, p string) {
	t.Helper()
	if _, err := os.Lstat(p); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected output %s", p)
	}
}
func fixture(t *testing.T, size int) (string, string, []byte) {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(func() {
		if files, err := filepath.Glob(filepath.Join(dir, ".zchip-partial-*")); err != nil || len(files) > 0 {
			t.Errorf("leaked staging file %v, %v", files, err)
		}
	})
	path := filepath.Join(dir, "model with spaces.gguf")
	b := make([]byte, size)
	for i := range b {
		b[i] = byte(i ^ i>>7 ^ i>>16)
	}
	copy(b[:24], append([]byte("GGUF\x03"), make([]byte, 19)...))
	save(t, path, b)
	side := path + ".zcr"
	r, err := Protect(context.Background(), path, side, hash(b), false)
	if err != nil || r.SHA256 != hash(b) || r.Status != "protected" || !r.Pinned || r.RecoveryBytes != int64(len(read(t, side))) {
		t.Fatalf("protect %+v %v", r, err)
	}
	return path, side, b
}

func TestHealthyDoesNotStage(t *testing.T) {
	for _, size := range []int{24, block - 1, block, block + 1, 9*block + 37} {
		p, s, src := fixture(t, size)
		r, err := Verify(context.Background(), p, s, hash(src), filepath.Join(p, "impossible.gguf"))
		if err != nil || r.Status != "healthy" || r.DamagedBlocks != 0 || r.Output != "" || r.ActualSHA256 != hash(src) {
			t.Fatalf("healthy %+v %v", r, err)
		}
	}
}
func TestRecover(t *testing.T) {
	ctx := context.Background()
	p, s, src := fixture(t, 256*block+317)
	for i, edit := range []func([]byte) []byte{
		func(x []byte) []byte { x[0] ^= 1; return x },
		func(x []byte) []byte { clear(x[block-1 : 3*block]); return x },
		// Blocks 0, 2 and 256 occupy lanes 0, 2 and 1 respectively.
		func(x []byte) []byte { x[0] ^= 1; x[2*block+19] ^= 9; x[len(x)-1] ^= 4; return x },
		func(x []byte) []byte { return x[:len(x)-block-317] },
	} {
		bad := edit(bytes.Clone(src))
		save(t, p, bad)
		out := fmt.Sprintf("%s.%d", p, i)
		v, err := Verify(ctx, p, s, hash(src), "")
		if err != nil || v.Status != "recoverable" || v.DamagedBlocks < 1 || v.BlockedLanes != 0 || v.ActualSHA256 != hash(bad) {
			t.Fatalf("check %d %+v %v", i, v, err)
		}
		r, err := Verify(ctx, p, s, hash(src), out)
		if err != nil || r.Status != "repaired" || r.Output != out || r.ActualSHA256 != hash(bad) || r.SHA256 != hash(src) || !bytes.Equal(read(t, out), src) || !bytes.Equal(read(t, p), bad) {
			t.Fatalf("repair %d %+v %v", i, r, err)
		}
	}
}
func TestCollisionAndOverlong(t *testing.T) {
	ctx := context.Background()
	p, s, src := fixture(t, 2*block+123)
	out := p + ".repaired"
	b := bytes.Clone(src)
	b[0] ^= 1
	b[block] ^= 1
	save(t, p, b)
	r, err := Verify(ctx, p, s, "", out)
	if err != nil || r.Status != "unrecoverable" || r.BlockedLanes != 1 || r.DamagedBlocks != 2 || !bytes.Equal(read(t, p), b) {
		t.Fatalf("collision %+v %v", r, err)
	}
	absent(t, out)
	save(t, p, append(src, 1))
	if _, err = Verify(ctx, p, s, "", out); err == nil {
		t.Fatal("accepted excess data")
	}
	absent(t, out)
}

func TestInterleavedCollision(t *testing.T) {
	ctx := context.Background()
	p, s, b := fixture(t, 256*block+317)
	// In this three-lane group, blocks 1 and 256 use the same parity.
	b[0] ^= 1
	b[block+19] ^= 9
	b[len(b)-1] ^= 4
	save(t, p, b)
	out := p + ".new"
	r, err := Verify(ctx, p, s, "", out)
	if err != nil || r.Status != "unrecoverable" || r.DamagedBlocks != 3 || r.BlockedLanes != 1 {
		t.Fatalf("collision %+v %v", r, err)
	}
	absent(t, out)
}

func TestPinRejectsWrongOriginalAndUnusableRepair(t *testing.T) {
	ctx := context.Background()
	p, s, b := fixture(t, 2*block+413)
	b[0] ^= 1
	save(t, p, b)
	data := read(t, s)
	// A consistent sidecar checksum is not a substitute for a trusted
	// model digest. Simulate metadata belonging to the wrong original.
	data[len(data)-2*digest] ^= 1
	sum := sha256.Sum256(data[:len(data)-digest])
	copy(data[len(data)-digest:], sum[:])
	save(t, s, data)
	out := p + ".new"
	if _, err := Verify(ctx, p, s, "", out); err == nil {
		t.Fatal("failed to require whole-file readback")
	}
	absent(t, out)
}
func TestCorruptRecovery(t *testing.T) {
	ctx := context.Background()
	p, s, src := fixture(t, 2*block+9)
	side := read(t, s)
	out := p + ".out"
	for _, offset := range []int{0, 8, 15, header, header + 3*digest + 9, len(side) - 2*digest, len(side) - 1} {
		bad := bytes.Clone(side)
		bad[offset] ^= 1
		save(t, s, bad)
		if _, err := Verify(ctx, p, s, "", out); err == nil {
			t.Errorf("accepted recovery corruption at %d", offset)
		}
		absent(t, out)
	}
	for _, size := range []int{0, 7, 15, len(side) - 1, len(side) + 1} {
		b := append(bytes.Clone(side), 0)
		save(t, s, b[:size])
		if _, err := Verify(ctx, p, s, "", out); err == nil {
			t.Errorf("accepted recovery length %d", size)
		}
		absent(t, out)
	}
	if !bytes.Equal(src, read(t, p)) {
		t.Fatal("model changed")
	}
}
func TestNoClobberOrRebaseline(t *testing.T) {
	ctx := context.Background()
	p, s, src := fixture(t, block+1)
	before := read(t, s)
	if _, err := Protect(ctx, p, s, "", true); err == nil || !bytes.Equal(before, read(t, s)) {
		t.Fatal("overwrote existing protection")
	}
	out := p + ".new"
	for _, pin := range []string{"", "-", "1", hash([]byte("different"))} {
		if _, err := Protect(ctx, p, out, pin, false); err == nil {
			t.Fatal("accepted invalid or absent pin")
		}
		absent(t, out)
		if pin != "" {
			if _, err := Verify(ctx, p, s, pin, out); err == nil {
				t.Fatal("check accepted invalid or wrong pin")
			}
		}
	}
	bad := bytes.Clone(src)
	bad[1] ^= 1
	save(t, p, bad)
	if _, err := Protect(ctx, p, out, "", true); err == nil {
		t.Fatal("accepted bad magic")
	}
	absent(t, out)
	save(t, out, []byte("keep"))
	for _, dest := range []string{out, p, s} {
		if _, err := Verify(ctx, p, s, hash(src), dest); err == nil {
			t.Fatal("existing file accepted")
		}
	}
	if !bytes.Equal(read(t, out), []byte("keep")) || !bytes.Equal(read(t, p), bad) || !bytes.Equal(read(t, s), before) {
		t.Fatal("changed existing files")
	}
}
func TestCancelAndChangedSource(t *testing.T) {
	p, s, src := fixture(t, block+2)
	f, info, err := openInput(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = Verify(ctx, p, s, "", p+".out"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err = Protect(ctx, p, p+".new", "", true); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err = hashFile(ctx, f); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	save(t, p, src[:block])
	if unchanged(f, info) == nil {
		t.Fatal("missed source change")
	}
}
func TestGeometryAndLimits(t *testing.T) {
	for _, n := range []int64{-1, 0, 23, maxBytes + 1} {
		if _, e := plan(n); e == nil {
			t.Fatal("bad size accepted", n)
		}
	}
	for _, n := range []int64{24, block, 128 * block, 1 << 30, (1 << 30) + 1, 30130932032, 5629109120, maxBytes} {
		l, e := plan(n)
		if e != nil {
			t.Fatal(e)
		}
		var blocks int64
		for first := int64(0); first < l.blocks; first += l.perGroup {
			k, m := l.group(first)
			if m > maxLanes || k <= 0 || k > m*depth {
				t.Fatal(k, m)
			}
			blocks += int64(k)
		}
		if blocks != l.blocks || (blocks-1)*block+int64(l.length(blocks-1)) != n {
			t.Fatal("bad layout", n)
		}
		if n > 1<<28 && l.bytes()*100 > n {
			t.Fatal("above 1% overhead", n)
		}
		if n == 30130932032 && l.bytes() != 250379920 {
			t.Fatal("Fit 3 recovery size", l.bytes())
		}
	}
}
func TestRejectOverflow(t *testing.T) {
	p, s, _ := fixture(t, block)
	data := read(t, s)
	binary.LittleEndian.PutUint64(data[8:], ^uint64(0))
	save(t, s, data)
	if _, err := Verify(context.Background(), p, s, "", ""); err == nil {
		t.Fatal("bad header accepted")
	}
}

func TestProgressStopAndReadback(t *testing.T) {
	p, s, b := fixture(t, block*19+47)
	b[2] ^= 1
	save(t, p, b)
	for _, phase := range []string{"check", "repair", "readback"} {
		ctx, cancel := context.WithCancel(context.Background())
		out := p + "." + phase
		progress := WithProgress(ctx, func(step string, n, total int64) {
			if total != int64(len(b)) || n > total {
				t.Fatal(step, n, total)
			}
			if step == phase && n > 0 {
				cancel()
			}
		})
		_, err := Verify(progress, p, s, "", out)
		cancel()
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected clean %s cancellation, got %v", phase, err)
		}
		absent(t, out)
	}
	var steps []string
	final := map[string]int64{}
	monitor := WithProgress(context.Background(), func(step string, n, total int64) {
		if n == 0 {
			steps = append(steps, step)
		}
		if n < final[step] || n > total {
			t.Fatalf("invalid progress %s %d/%d", step, n, total)
		}
		final[step] = n
	})
	r, err := Verify(monitor, p, s, "", p+".done")
	if err != nil || r.Status != "repaired" || fmt.Sprint(steps) != "[check repair readback]" {
		t.Fatal(steps, r, err)
	}
	for _, k := range steps {
		if final[k] != int64(len(b)) {
			t.Fatal(k, final[k])
		}
	}
}
