//go:build windows && amd64

package archive

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCapacityAndCadence(t *testing.T) {
	t.Setenv("ZCHIP_COMPARE_SIX", "")
	for _, v := range []struct {
		logical, physical, runtime int
		eligible, small            bool
	}{
		{4, 4, 4, true, true}, {4, 2, 4, false, false}, {8, 4, 8, true, true},
		{8, 8, 8, true, false}, {8, 8, 4, false, false}, {4, 4, 3, false, false},
		{8, 0, 8, false, false}, {2, 2, 2, false, false}, {65, 32, 12, false, false},
	} {
		c := controller{cores: v.logical}
		c.configureCapacity(v.physical, v.runtime)
		if c.sixOK != v.eligible || c.fourCore != v.small {
			t.Fatalf("unexpected eligibility %+v", v)
		}
	}
	// A verified four-core machine requires two complete 110 ms samples.
	at := time.Unix(12000, 0)
	c := controller{cores: 4, prev: counters{when: at, valid: true, ram: 4096}}
	c.configureCapacity(4, 4)
	c.now = func() time.Time { return at }
	c.read = func() counters {
		return counters{when: at, valid: true, ram: 4096, system: c.prev.system + 4000, own: c.prev.own + 4000}
	}
	trial := &comparison{}
	for i := 0; i < 2; i++ {
		at = at.Add(109 * time.Millisecond)
		if c.tick() {
			t.Fatal("sampled before 110 ms")
		}
		at = at.Add(time.Millisecond)
		if !c.tick() || trial.boundary(&c, 4, 30, 120) != (i == 1) {
			t.Fatal("incorrect four-core qualification", i, c.still)
		}
	}
	if trial.boundary(&c, 4, 30, 95) || trial.boundary(&c, 2, 30, 128) {
		t.Fatal("comparison without headroom")
	}
	c.read = func() counters {
		return counters{when: at, valid: true, ram: 1200, system: c.prev.system + 4000, own: c.prev.own + 4000}
	}
	at = at.Add(110 * time.Millisecond)
	if !c.tick() || c.still != 0 || trial.boundary(&c, 4, 30, 120) {
		t.Fatal("comparison retained under memory pressure")
	}
}
func TestLocalPathsAndNoManualSix(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "with spaces & µ.txt")
	writeTest(t, p, []byte("input"))
	require(t, CheckPath(p))
	require(t, CheckPath(filepath.Join(d, "new.zip")))
	for _, bad := range []string{"", "file", "F:\\", "\\\\server\\share\\path", "\\\\?\\C:\\path", p + ":other", p + ".", d + "\\..\\part", d + "\\a\\..\\b", d + "\\NUL.txt"} {
		if CheckPath(bad) == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	if Run(context.Background(), []string{"-workers", "6", p}) != 2 {
		t.Fatal("manual six")
	}
	if _, err := os.Lstat(p + " - ZChip.zip"); !os.IsNotExist(err) {
		t.Fatal("invalid command made an output")
	}
}
