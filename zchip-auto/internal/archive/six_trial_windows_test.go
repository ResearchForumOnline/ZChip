//go:build windows && amd64

package archive

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"hash/crc32"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestSixLimits(t *testing.T) {
	for _, c := range []struct{ cores, system, idle, own, ram, four, ok int64 }{
		{4, 4000, 0, 4000, 4096, 0, 0}, {4, 4000, 0, 4000, 4096, 1, 1},
		{4, 4000, 0, 3400, 4096, 1, 1}, {4, 4000, 0, 3100, 4096, 1, 0}, {6, 6000, 0, 5700, 4096, 0, 1}, {6, 6000, 0, 5500, 4096, 0, 0},
		{8, 8000, 2200, 4000, 4096, 0, 1}, {8, 8000, 1200, 4000, 4096, 0, 0}, {8, 8000, 4000, 4000, 1100, 0, 0},
	} {
		got, e := checked("spare_six", c.cores, c.system, c.idle, c.own, c.ram, c.four)
		require(t, e)
		if int64(got) != c.ok {
			t.Fatalf("capacity %+v = %d", c, got)
		}
	}
	for _, n := range []int{1, 2, 3, 4, 6} {
		_, p, err := admissionPlan(n, "normal")
		require(t, err)
		if p != n*2 {
			t.Fatal("bad admission")
		}
	}
	for _, n := range []int{0, 5, 7} {
		if _, _, err := admissionPlan(n, "normal"); err == nil {
			t.Fatal("invalid unit count", n)
		}
	}
}
func TestSixKeepOrDrop(t *testing.T) {
	base := sampleWindow{Workers: 4, Blocks: 24, Literal: 0, TimeUS: 120000, CPUUS: 450000, GapUS: 12000, Input: 24 * normalBlock, Output: 12500000}
	six := base
	six.Workers = 6
	six.TimeUS = 101000
	six.CPUUS = 470000
	if !six.beats(base) {
		t.Fatal("clear improvement missed")
	}
	for i := 0; i < 7; i++ {
		n := six
		switch i {
		case 0:
			n.TimeUS = 112000
		case 1:
			n.CPUUS = 490000
		case 2:
			n.GapUS = 22000
		case 3:
			n.Output = 14500000
		case 4:
			n.Literal = 3
		case 5:
			n.Blocks = 21
		case 6:
			n.TimeUS = 19000
		}
		if n.beats(base) {
			t.Fatal("inconclusive improvement accepted", i)
		}
	}
	for _, accept := range []bool{true, false} {
		a := base
		if !accept {
			a.TimeUS = 104000
		}
		trial := comparison{result: &comparisonReport{Windows: [3]sampleWindow{base, six, a}}, phase: 3, start: counters{when: time.Unix(0, 0), valid: true, ram: 3000}}
		c := &controller{valid: true, still: 4, read: func() counters {
			return counters{valid: true, ram: 3000, when: time.Unix(0, a.TimeUS*1000), own: uint64(a.CPUUS) * 10}
		}}
		trial.step(c, 90)
		choice, _, _ := trial.plan(c, 4, "normal", "")
		if (choice == 6) != accept {
			t.Fatal(choice, accept)
		}
		c.still = 0
		after, _, _ := trial.plan(c, 2, "low", "")
		if after != 2 || trial.phase != 5 {
			t.Fatal("pressure ignored")
		}
		c.still = 8
		if trial.boundary(c, 4, 132, 200) {
			t.Fatal("trial repeated after exit")
		}
	}
}

// The scheduler can give multiple ready items to the same goroutine. Give
// every promoted worker exactly one turn here, independent of timing.
func TestPoolPromotedWorkerIDs(t *testing.T) {
	p := makePool(6, 2)
	defer p.stop()
	for id := range 6 {
		p.add(&block{seq: id})
	}
	p.set(6)
	type result struct{ id, seq, limit int }
	results := make(chan result, 6)
	for id := range 6 {
		go func() {
			b, limit := p.next(id)
			if b != nil {
				results <- result{id, b.seq, limit}
			}
		}()
	}
	var workers, blocks [6]bool
	for range 6 {
		select {
		case r := <-results:
			if r.limit != 6 || workers[r.id] || blocks[r.seq] {
				t.Fatalf("incorrect admission: %+v", r)
			}
			workers[r.id], blocks[r.seq] = true, true
		case <-time.After(5 * time.Second):
			t.Fatalf("missing worker: %v", workers)
		}
	}
}

func TestRealPoolForcedSequence(t *testing.T) {
	if min(runtime.NumCPU(), runtime.GOMAXPROCS(0)) < 4 {
		t.Skip("four workers unavailable")
	}
	// A real file, worker pool, simulation, ZIP writer and extraction.
	// Inject only aggregate CPU/time readings. These are not timings.
	p := filepath.Join(t.TempDir(), "control-input.bin")
	f, e := os.Create(p)
	require(t, e)
	b := make([]byte, normalBlock)
	_, e = rand.New(rand.NewSource(8191)).Read(b[:32768])
	require(t, e)
	for i := 32768; i < len(b); i += 32768 {
		copy(b[i:], b[:32768])
	}
	check := crc32.NewIEEE()
	for range 144 {
		_, e = f.Write(b)
		require(t, e)
		check.Write(b)
	}
	require(t, f.Close())
	meta, e := os.Stat(p)
	require(t, e)
	now := time.Unix(1234, 0)
	start := now
	read := func() counters {
		u := uint64(now.Sub(start) / 100)
		return counters{valid: true, ram: 3200, when: now, system: 8 * u, idle: 4 * u, own: 4 * u}
	}
	c := &controller{cores: 8, sixOK: true, now: func() time.Time { now = now.Add(8 * time.Millisecond); return now }, read: read, prev: read()}
	cfg := standard()
	cfg.control = c
	cfg.lanes = 4
	cfg.signal = "auto"
	cfg.tuned = true
	cfg.route = "orbit"
	cfg.level = 1
	cfg.trace = true
	var dst bytes.Buffer
	r, e := pack(context.Background(), &dst, []entry{{"control-input.bin", p, meta}}, cfg)
	require(t, e)
	if r.Wide == nil || r.Units != 6 || r.PeakQueue > 12 || r.Switches < 3 {
		t.Fatalf("failed full sequence %+v", r.Wide)
	}
	n, total := 0, 0
	for i, a := range r.Chips {
		n += a.InSix
		total += a.Parts
		if i >= 2 && a.InTwo != 0 || i >= 4 && a.InFour != 0 || a.Parts != a.InTwo+a.InFour+a.InSix {
			t.Fatalf("wrong work ID %d %+v", i, a)
		}
	}
	if n < cohort || total != r.Parts {
		t.Fatal("incomplete work accounting", n, total, r.Parts)
	}
	for i, a := range r.Wide.Windows {
		if a.Blocks != 24 {
			t.Fatal(i, a)
		}
	}
	z, e := zip.NewReader(bytes.NewReader(dst.Bytes()), int64(dst.Len()))
	require(t, e)
	s, e := z.File[0].Open()
	require(t, e)
	h := crc32.NewIEEE()
	nread, e := io.Copy(h, s)
	require(t, e)
	require(t, s.Close())
	if nread != meta.Size() || h.Sum32() != check.Sum32() {
		t.Fatal("wrong data")
	}
	fmt.Println("Injected counter test. Six-stage blocks", n, "worker 5", r.Chips[4].InSix, "worker 6", r.Chips[5].InSix, "bytes", nread, "switches", r.Switches)
}
