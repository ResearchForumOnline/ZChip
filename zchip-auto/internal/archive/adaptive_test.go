//go:build windows && amd64

package archive

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestCapacityAccounting(t *testing.T) {
	a := counters{valid: true}
	cases := []struct {
		cores     int
		idle, own uint64
		want      int
	}{
		{4, 0, 4000, 0}, {4, 0, 2000, 500}, {4, 0, 0, 1000}, {4, 1600, 1400, 250},
		{8, 2000, 0, 0}, {8, 1000, 0, 500}, {8, 0, 500, 750}, {2, 1000, 1000, 500},
	}
	for _, v := range cases {
		b := counters{valid: true, system: 4000, idle: v.idle, own: v.own}
		if p, ok := outside(a, b, v.cores); !ok || p != v.want {
			t.Fatalf("%+v gave %d %v", v, p, ok)
		}
	}
	for _, b := range []counters{a, {valid: true, system: 2, idle: 3}, {valid: true, system: 4, own: 12}, {system: 4000}} {
		if _, ok := outside(a, b, 4); ok {
			t.Fatal("unsafe counter accepted")
		}
	}
	for i := 0; i <= 1000; i++ {
		word, err := checked("capacity_word", int64(i))
		require(t, err)
		if word < 0 || word >= 16384 {
			t.Fatal("v14 overflow")
		}
		if _, err := checked("choose_team", 0, 4, 2, int64(word^1), int64(word), 2, 32, 1, 0); err == nil {
			t.Fatal("damaged word")
		}
	}
}
func TestRecoveryAndHold(t *testing.T) {
	for p := range profileNames {
		at := time.Unix(20000, 0)
		c := controller{profile: p, cores: 4, prev: counters{when: at, ram: 4000, valid: true}}
		c.now = func() time.Time { return at }
		sample := func(other uint64, ram int64, advance int, ok bool) {
			at = at.Add(time.Duration(advance) * time.Millisecond)
			c.read = func() counters {
				return counters{when: at, ram: ram, system: c.prev.system + 4000, idle: c.prev.idle + 2000 - other, own: c.prev.own + 2000, valid: ok}
			}
			if !c.tick() {
				t.Fatal("no reading")
			}
		}
		want := func(limit, n int) {
			got, _, _, _, err := c.choose(limit, 128)
			require(t, err)
			if got != n {
				t.Fatalf("profile %d got %d != %d last %d avg %d valid %v", p, got, n, c.latest, c.avg, c.valid)
			}
		}
		want(4, 2)
		for range 3 {
			sample(0, 5000, 60, true)
		}
		want(1, 1)
		want(2, 2)
		want(4, 4)
		sample(2000, 5000, 60, true)
		want(4, 2)
		for range 2 {
			sample(0, 5000, 60, true)
			want(4, 2)
		}
		sample(0, 5000, 60, true)
		want(4, 4)
		sample(0, 500, 60, true)
		want(4, 2)
		sample(0, 5000, 60, false)
		want(4, 2)
		sample(0, 5000, 60, true)
		want(4, 2)
		sample(0, 5000, 3100, true)
		want(4, 2)
		if c.valid || c.tick() {
			t.Fatal("stale or redundant sample")
		}
	}
}
func TestSwitchInsideFile(t *testing.T) {
	if min(runtime.NumCPU(), runtime.GOMAXPROCS(0)) < 4 {
		t.Skip("needs 4 CPUs")
	}
	b := make([]byte, 64*131072+5)
	rng := rand.New(rand.NewSource(4207))
	rng.Read(b)
	for i := 0; i < 64; i += 2 {
		clear(b[i*131072 : (i+1)*131072])
	}
	path := filepath.Join(t.TempDir(), "ZChip test.bin")
	writeTest(t, path, b)
	meta, err := os.Stat(path)
	require(t, err)
	items := []entry{{"test.bin", path, meta}}
	for p, route := range []string{"orbit", "pinwheel", "paired", "mirror"} {
		cfg := standard()
		cfg.tuned = true
		cfg.route = route
		cfg.signal = "normal"
		cfg.block = 131072
		cfg.level = 1
		var reference, got bytes.Buffer
		_, err := pack(context.Background(), &reference, items, cfg)
		require(t, err)
		now := time.Unix(20000, 0)
		c := &controller{profile: p, cores: 4, prev: counters{when: now, ram: 4096, valid: true}}
		tick := 0
		c.now = func() time.Time { now = now.Add(70 * time.Millisecond); return now }
		c.read = func() counters {
			tick++
			v := c.prev
			v.when = now
			v.system += 4000
			v.own += 2000
			if tick%24 < 13 {
				v.idle += 2000
			}
			return v
		}
		cfg.control = c
		cfg.lanes = 4
		cfg.trace = true
		cfg.signal = "auto"
		r, err := pack(context.Background(), &got, items, cfg)
		require(t, err)
		if !bytes.Equal(got.Bytes(), reference.Bytes()) || r.Switches < 3 || r.Units != 4 || r.PeakQueue > 12 || r.Parts != 65 {
			t.Fatalf("data mismatch or insufficient switches %s %d", route, r.Switches)
		}
		n, n2, n4 := 0, 0, 0
		for i, u := range r.Chips {
			if i >= 2 && u.InTwo > 0 {
				t.Fatal("parked worker ran")
			}
			n += u.Parts
			n2 += u.InTwo
			n4 += u.InFour
		}
		if n != r.Parts || n2+n4 != n || n2 == 0 || n4 == 0 {
			t.Fatalf("bad accounting %d %d %d", n, n2, n4)
		}
		z, err := zip.NewReader(bytes.NewReader(got.Bytes()), int64(got.Len()))
		require(t, err)
		f, err := z.File[0].Open()
		require(t, err)
		result, err := io.ReadAll(f)
		require(t, err)
		require(t, f.Close())
		if !bytes.Equal(result, b) {
			t.Fatal("corrupt ZIP")
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := pack(ctx, io.Discard, items, cfg); err != context.Canceled {
			t.Fatal("cancellation lost")
		}
	}
}

func TestRequalifyAfterSmallInput(t *testing.T) {
	for _, maxUnits := range []int{1, 2} {
		at := time.Unix(12000, 0)
		c := controller{profile: 0, valid: true, team: 4, latest: 200, avg: 200, prev: counters{when: at, ram: 3000, valid: true}}
		want := func(limit, expected int) {
			count, _, _, _, e := c.choose(limit, 12)
			require(t, e)
			if count != expected {
				t.Fatalf("got %d after cap %d, want %d", count, limit, expected)
			}
		}
		want(4, 4)
		want(maxUnits, maxUnits)
		want(4, 2)
		if c.latest != 200 || c.avg != 200 {
			t.Fatal("lost pressure history")
		}
		c.latest, c.avg, c.calm = 40, 60, 2
		want(4, 4)
	}
}

type heldInput struct {
	started chan struct{}
	release chan struct{}
}

func (r *heldInput) Read(p []byte) (int, error) { close(r.started); <-r.release; return 0, io.EOF }
func TestCancelConsoleInput(t *testing.T) {
	r := &heldInput{make(chan struct{}), make(chan struct{})}
	defer close(r.release)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stopped := make(chan error, 1)
	go func() { _, err := waitSelection(ctx, r); stopped <- err }()
	select {
	case <-r.started:
	case <-time.After(time.Second):
		t.Fatal("reader did not start")
	}
	cancel()
	select {
	case e := <-stopped:
		if e != context.Canceled {
			t.Fatal("cancel lost")
		}
	case <-time.After(time.Second):
		t.Fatal("cancel blocked by console")
	}
}

func TestShortDecision(t *testing.T) {
	now := time.Unix(100, 0)
	for _, v := range []struct {
		n, cap, busy, ram, expected int
		measured, brief             bool
	}{
		{1, 1, 0, 8000, 1, false, true},
		{3, 2, 0, 8000, 2, false, true},
		{32, 4, 0, 8000, 4, true, true},
		{32, 4, 0, 8000, 2, false, false},
		{33, 4, 0, 8000, 2, false, false},
		{17, 4, 930, 8000, 2, true, true},
		{18, 4, 0, 761, 2, true, true},
		{6, 4, 0, -1, 2, false, true},
	} {
		c := &controller{cores: 4, latest: v.busy, valid: v.measured, team: 4, prev: counters{when: now, ram: int64(v.ram), valid: true}, now: func() time.Time { return now }}
		d := dispatcher{cfg: options{control: c, signal: "auto"}, ceiling: v.cap}
		r := report{Bytes: int64(v.n) << 20}
		require(t, d.adjust(&r, 0, v.n, now, true))
		if d.brief != v.brief || r.FirstUnits != v.expected || c.team != 2 {
			t.Fatalf("bad short job %+v result %+v", v, r)
		}
		if d.brief {
			c.now = func() time.Time { panic("short job resampled") }
			require(t, d.adjust(&r, 1, v.n-1, now, false))
		}
	}
}

func TestShortJobStartsLightUntilPressureIsKnown(t *testing.T) {
	for _, busy := range []bool{false, true} {
		now := time.Unix(1, 0)
		c := &controller{cores: 4, prev: counters{when: now, ram: 4096, valid: true}, now: func() time.Time { return now }}
		c.read = func() counters {
			idle := uint64(3000)
			if busy {
				idle = 0
			}
			return counters{when: now, ram: 4096, valid: true, system: c.prev.system + 4000, own: c.prev.own + 1000, idle: c.prev.idle + idle}
		}
		d := dispatcher{cfg: options{control: c, signal: "auto"}, ceiling: 4}
		r := report{Bytes: 24 << 20}
		start := now
		require(t, d.adjust(&r, 0, 24, start, true))
		if d.brief || r.FirstUnits != 2 || c.valid {
			t.Fatalf("unknown pressure treated as idle: %+v", r)
		}
		for i := 1; i <= 4; i++ {
			now = now.Add(sampleGap)
			require(t, d.adjust(&r, i, 24-i, start, false))
		}
		if !c.valid || busy && r.Units != 2 || !busy && r.FinalUnits != 4 {
			t.Fatalf("incorrect response after sampling (busy=%t): %+v", busy, r)
		}
	}
}
