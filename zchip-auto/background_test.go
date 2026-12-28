package main

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPauseTracksLastTwoReadings(t *testing.T) {
	for _, previous := range []int{-1, 0, 69, 70, 71, 100} {
		for current := -1; current <= 101; current++ {
			for off := 0; off < 2; off++ {
				for battery := 0; battery < 2; battery++ {
					want := PauseNone
					switch {
					case off > 0:
						want = PauseOff
					case battery > 0:
						want = PauseBattery
					case current < 0 || current > 100:
						want = PauseUnknown
					case previous > 70 || current > 70:
						want = PauseLoad
					}
					got := backgroundPause(off == 1, PowerState{OnBattery: battery == 1}, previous, current)
					if got != want {
						t.Fatalf("off=%d battery=%d readings=%d,%d got=%v want=%v", off, battery, previous, current, got, want)
					}
				}
			}
		}
	}
}

func TestCPUDeltas(t *testing.T) {
	for _, pair := range [][2]uint64{{0, 0}, {11, 10}, {1, 1 << 63}, {1 << 63, 1 << 63}, {1, 92233720368547759}} {
		if loadPercent(pair[0], pair[1]) != -1 {
			t.Fatal(pair)
		}
	}
	for total := 1; total <= 110; total++ {
		for idle := 0; idle <= total; idle++ {
			if loadPercent(uint64(idle), uint64(total)) != 100-100*idle/total {
				t.Fatal(idle, total)
			}
		}
	}
}

func TestScanReceiptGuards(t *testing.T) {
	const target = 10 << 20
	const full = int64(nextFullCheck / time.Second)
	// Each case has one row of sizes, a receipt kind, its age, file age, manual flag and plan.
	for _, c := range []struct{ actual, side, recovered, kind, age, modified, manual, want int64 }{
		{target + 1, 1, 0, 1, 0, 90, 1, 1},
		{target - 1, 0, 0, 1, 0, 90, 0, 2},
		{target - (8 << 20) - 1, 1, 0, 0, -1, 90, 0, 2},
		{target - (8 << 20), 1, 0, 0, -1, 90, 0, 0},
		{target - 1, 1, 0, 1, 0, 90, 0, 0},
		{target, 1, 0, 1, full - 1, 90, 0, 3},
		{target, 1, 0, 1, full, 90, 0, 0},
		{target, 1, 0, 1, -1, 90, 0, 0},
		{target, 0, 0, 1, 0, 90, 0, 0},
		{target, 1, 0, 2, 0, 90, 0, 0},
		{target - 1, 1, target, 2, 0, 90, 0, 3},
		{target, 1, 0, 3, 21599, 90, 0, 4},
		{target, 1, 0, 3, 21600, 90, 0, 0},
		{target, 1, 0, 1, 0, 0, 1, 0},
		{target, 1, 0, 0, -1, 59, 0, 5},
		{target, 1, 0, 0, -1, 60, 0, 0},
	} {
		got, err := ZMathCall("scan_plan", []int64{c.manual, c.kind, c.age, full, c.modified}, []int64{c.actual, target, c.side, c.recovered})
		if err != nil || got != c.want {
			t.Fatalf("%+v: got %d, %v", c, got, err)
		}
	}
}

func TestLastGoodSampleSurvivesGaps(t *testing.T) {
	s := &Service{loadPct: -1, previousLoad: -1}
	readings := []int{95, -1, -1, 25, 30, 71, 60, -1, 55}
	expected := []PauseReason{PauseLoad, PauseUnknown, PauseUnknown, PauseLoad, PauseNone, PauseLoad, PauseLoad, PauseUnknown, PauseNone}
	for n, sample := range readings {
		prev := s.recordLoad(PowerState{}, sample)
		if got := backgroundPause(false, PowerState{}, prev, sample); got != expected[n] {
			t.Fatalf("sample %d: got %v want %v", n, got, expected[n])
		}
	}
}

func TestColdStartDoesNotConsumeModelScan(t *testing.T) {
	isolateDashboard(t)
	cfg := DefaultConfig()
	if err := cfg.normalizeStatusAddr(); err != nil {
		t.Fatal(err)
	}
	watch := &modelWatch{wake: make(chan bool, 1)}
	s := &Service{loadPct: -1, previousLoad: -1, cfg: cfg, models: watch}
	request := func() *httptest.ResponseRecorder {
		base := "http://" + s.cfg.StatusAddr
		req := httptest.NewRequest("POST", base+"/api/models", nil)
		req.Header.Set("Origin", base)
		res := httptest.NewRecorder()
		s.statusHandler(res, req)
		return res
	}
	if res := request(); res.Code != 409 || !strings.Contains(res.Body.String(), "CPU reading") || len(watch.wake) != 0 {
		t.Fatalf("premature scan: %d %s", res.Code, res.Body.String())
	}
	// Rejections must never queue a scan or consume the startup timer.
	for _, tc := range []struct {
		battery, bench bool
		load           int
		message        string
	}{
		{true, false, 10, "AC power"},
		{false, false, 90, "CPU use"},
		{false, false, 25, "CPU use"},
		{false, true, 25, "benchmarks"},
	} {
		s.health.Measuring = tc.bench
		s.recordLoad(PowerState{OnBattery: tc.battery}, tc.load)
		if res := request(); res.Code != 409 || !strings.Contains(res.Body.String(), tc.message) || len(watch.wake) != 0 {
			t.Fatalf("paused request %+v: %d %s", tc, res.Code, res.Body.String())
		}
	}
	s.health.Measuring = false
	s.recordLoad(PowerState{}, 14)
	if res := request(); res.Code != 202 || len(watch.wake) != 1 || !<-watch.wake {
		t.Fatalf("ready scan: %d %s", res.Code, res.Body.String())
	}
}
