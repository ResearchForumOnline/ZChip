//go:build windows && amd64

package archive

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func TestQueueRequiresExplicitReuse(t *testing.T) {
	oldEvents, oldStats, oldFast, oldNative, oldStream := events, printStats, fastReader, nativeCheck, nativeStream
	defer func() {
		events, printStats, fastReader, nativeCheck, nativeStream = oldEvents, oldStats, oldFast, oldNative, oldStream
	}()
	first, _ := queueSample(t, 0, 130002)
	second, _ := queueSample(t, 2, 262175)
	for _, args := range [][]string{{"-reuse", first.src}, {"-reuse", "-low-memory", first.src, second.src}} {
		if rc := Run(context.Background(), args); rc != 2 {
			t.Fatalf("invalid reuse options accepted: %d", rc)
		}
	}
	for _, tc := range []struct {
		flag      string
		requested bool
	}{
		{"", false}, {"-low-memory", false}, {"-reuse", true},
	} {
		dir := t.TempDir()
		file, err := os.CreateTemp(t.TempDir(), "capture")
		require(t, err)
		args := []string{"-o", dir, "-stats"}
		if tc.flag != "" {
			args = append(args, tc.flag)
		}
		args = append(args, "--", first.src, second.src)
		before := availableRAM()
		func() {
			old := os.Stdout
			os.Stdout = file
			defer func() { os.Stdout = old }()
			if rc := Run(context.Background(), args); rc != 0 {
				t.Fatalf("exit code %d", rc)
			}
		}()
		require(t, file.Close())
		body, err := os.ReadFile(file.Name())
		require(t, err)
		n := 0
		for _, line := range bytes.Split(body, []byte{'\n'}) {
			if !bytes.HasPrefix(line, []byte("{")) {
				continue
			}
			var r report
			require(t, json.Unmarshal(line, &r))
			if r.Entries != 1 || (!tc.requested && r.ReuseEnabled) {
				t.Fatal("incorrect default behavior")
			}
			if tc.requested && before > 2*minMemory && availableRAM() > 2*minMemory && !r.ReuseEnabled {
				t.Fatal("reuse option ignored")
			}
			n++
		}
		if n != 2 {
			t.Fatal("missing verification records")
		}
	}
}

func TestQueueScratchBounds(t *testing.T) {
	for _, tc := range []struct {
		files int
		ram   int64
		low   bool
		want  int
	}{
		{0, 8192, false, 0}, {1, 8192, false, 0}, {2, -1, false, 0}, {8, minMemory - 1, false, 0},
		{2, minMemory, false, 2}, {8, 8192, false, 2}, {8, 8192, true, 0}, {9, 8192, false, 0},
	} {
		q := newQueueScratch(tc.files, tc.ram, tc.low)
		got := 0
		if q != nil {
			got = len(q.work)
		}
		if got != tc.want {
			t.Fatalf("policy %+v: got %d", tc, got)
		}
	}
	q := newQueueScratch(2, minMemory, false)
	// A smaller queue must still receive the first (last-in) spare slot.
	before := make([]block, 6)
	before[5].data = make([]byte, 100)
	before[5].out.WriteString("old output")
	before[4].data = make([]byte, 2*normalBlock+1)
	before[4].out.Grow(2*normalBlock + 1)
	q.put(before)
	if len(q.work[0].input) != 0 || cap(q.work[0].input) != 100 || q.work[1].input != nil || q.work[1].output != nil {
		t.Fatal("incorrect memory retention limit")
	}
	next := make([]block, 1)
	q.take(next, 100)
	if &next[0].data[:1][0] != &before[5].data[0] || next[0].out.Len() != 0 || next[0].out.Cap() == 0 {
		t.Fatal("worker buffer was not reused at empty length")
	}
	a, b := q.readback(normalBlock+1, normalBlock+99)
	if cap(a) != len(a) || cap(b) != len(b) {
		t.Fatal("readback regions can overlap")
	}
	b[0] = 73
	_ = append(a, 42)
	if b[0] != 73 {
		t.Fatal("encoded data extends into decoded data")
	}
	c, d := q.readback(31, normalBlock)
	if &c[0] != &a[0] || len(c) != 31 || len(d) != normalBlock {
		t.Fatal("readback not reused")
	}
	e, _ := q.readback(128, 4*normalBlock)
	if cap(q.work[0].input) > 2*normalBlock || &e[0] == &a[0] {
		t.Fatal("oversized readback retained")
	}
	slots := make([]block, 2)
	q.take(slots, 16)
	if &slots[1].data[:1][0] != &b[0] || &slots[0].data[:1][0] != &a[0] {
		t.Fatal("readback memory unavailable to the next writer")
	}
}

func queueSample(t testing.TB, i int, n int) (entry, []byte) {
	t.Helper()
	b := make([]byte, n)
	_, _ = rand.New(rand.NewSource(int64(i + 113))).Read(b)
	switch i % 3 {
	case 0:
		for j := range b {
			b[j] = byte(j % 47)
		}
	case 1:
		for j := range b {
			if j%normalBlock > 300001 {
				b[j] = byte(i)
			}
		}
	}
	name := fmt.Sprintf("input-%d.dat", i)
	src := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(src, b, 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(src)
	if err != nil {
		t.Fatal(err)
	}
	return entry{name: name, src: src, info: info}, b
}

func TestScratchProducesIndependentIdenticalArchives(t *testing.T) {
	cfg := standard()
	cfg.tuned, cfg.route, cfg.signal = true, "orbit", "normal"
	q := newQueueScratch(8, minMemory, false)
	sizes := []int{2*normalBlock + 11, normalBlock + 900000, normalBlock, 0, 4*normalBlock + 5, 65535, 135012, 37}
	for i, n := range sizes {
		item, plain := queueSample(t, i, n)
		var fresh, warm bytes.Buffer
		cfg.scratch = nil
		expected, err := pack(context.Background(), &fresh, []entry{item}, cfg)
		require(t, err)
		cfg.scratch = q
		got, err := pack(context.Background(), &warm, []entry{item}, cfg)
		require(t, err)
		if !bytes.Equal(fresh.Bytes(), warm.Bytes()) || got.Parts != expected.Parts || got.Plain != expected.Plain || got.Bytes != expected.Bytes {
			t.Fatalf("changed payload or counters at file %d", i)
		}
		z, err := zip.NewReader(bytes.NewReader(warm.Bytes()), int64(warm.Len()))
		require(t, err)
		if len(z.File) != 1 || z.File[0].Name != item.name {
			t.Fatal("stale entry name")
		}
		r, err := z.File[0].Open()
		require(t, err)
		decoded, err := io.ReadAll(r)
		require(t, err)
		require(t, r.Close())
		if !bytes.Equal(plain, decoded) {
			t.Fatal("stale bytes")
		}
	}
}

type cancelDuringOutput struct{ cancel context.CancelFunc }

func (w cancelDuringOutput) Write(p []byte) (int, error) {
	w.cancel()
	return len(p), nil
}

func TestScratchStopsAndJoinsOnInterruptedOutput(t *testing.T) {
	item, _ := queueSample(t, 1, 6*normalBlock+31)
	for _, limit := range []int{1, 2, 4} {
		cfg := standard()
		cfg.tuned, cfg.route, cfg.signal, cfg.lanes = true, "orbit", "normal", limit
		cfg.scratch = newQueueScratch(8, minMemory, false)
		// Prime the compressors, then interrupt the writer with work pending.
		var before, after bytes.Buffer
		_, err := pack(context.Background(), &before, []entry{item}, cfg)
		require(t, err)
		_, err = pack(context.Background(), failWriter{}, []entry{item}, cfg)
		if !errors.Is(err, io.ErrClosedPipe) {
			t.Fatalf("limit %d: lost write failure: %v", limit, err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		_, err = pack(ctx, cancelDuringOutput{cancel}, []entry{item}, cfg)
		cancel()
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("limit %d: lost cancellation: %v", limit, err)
		}
		// The CLI stops the queue on either error. Exercise a fresh pack
		// with the same storage here to catch incomplete worker shutdown.
		_, err = pack(context.Background(), &after, []entry{item}, cfg)
		require(t, err)
		if !bytes.Equal(before.Bytes(), after.Bytes()) {
			t.Fatalf("limit %d: stale result after interruption", limit)
		}
	}
}

func TestNativeScratchRejectsDamagedSecondFile(t *testing.T) {
	proc, err := verifiedReader()
	require(t, err)
	if proc == nil || availableRAM() < minMemory {
		t.Skip("requires pinned native reader and sufficient RAM")
	}
	require(t, proc.Dll.Release())
	oldFast, oldCheck, oldStream := fastReader, nativeCheck, nativeStream
	defer func() { fastReader, nativeCheck, nativeStream = oldFast, oldCheck, oldStream }()
	fastReader, nativeCheck, nativeStream = true, true, true
	cfg := standard()
	cfg.tuned, cfg.route, cfg.signal = true, "orbit", "normal"
	cfg.scratch = newQueueScratch(2, minMemory, false)
	for i, n := range []int{normalBlock + 300000, normalBlock + 1} {
		item, _ := queueSample(t, i, n)
		out := filepath.Join(t.TempDir(), "output.zip")
		r, err := publishLocal(context.Background(), []string{item.src}, out, cfg, true)
		require(t, err)
		if r.NativeVerified != 1 || cap(cfg.scratch.work[0].input) < n {
			t.Fatal("did not check bounded native output")
		}
		if i == 0 {
			continue
		}
		raw, err := os.ReadFile(out)
		require(t, err)
		z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		require(t, err)
		off, err := z.File[0].DataOffset()
		require(t, err)
		raw[off+32] ^= 0x11
		bad := filepath.Join(t.TempDir(), "damaged.zip")
		writeTest(t, bad, raw)
		if err := verifyWithScratch(context.Background(), bad, []entry{item}, cfg.scratch); err == nil {
			t.Fatal("a previously verified buffer masked a damaged archive")
		}
	}
}

// Keep the same data, worker policy and compression level in both cases.
// Measure encoder allocations separately from CLI launch and ZIP readback.
func BenchmarkMixedQueueScratch(b *testing.B) {
	var items []entry
	for i := 0; i < 8; i++ {
		x, _ := queueSample(b, i, normalBlock+23011*i)
		items = append(items, x)
	}
	for _, reuse := range []bool{false, true} {
		b.Run(fmt.Sprintf("reuse=%t", reuse), func(b *testing.B) {
			b.ReportAllocs()
			cfg := standard()
			cfg.tuned, cfg.route, cfg.signal = true, "orbit", "normal"
			for i := 0; i < b.N; i++ {
				if reuse {
					cfg.scratch = newQueueScratch(8, minMemory, false)
				}
				for _, x := range items {
					if _, err := pack(context.Background(), io.Discard, []entry{x}, cfg); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}
