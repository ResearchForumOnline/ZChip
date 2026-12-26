package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestZeroIntervalNotAccepted(t *testing.T) {
	for _, batch := range [][]time.Duration{nil, {0, 1, 2}, {1, -1, 3}} {
		if medianDuration(batch) != 0 {
			t.Fatalf("accepted unresolved interval in %v", batch)
		}
	}
	if got := medianDuration([]time.Duration{3 * time.Millisecond, time.Millisecond, 2 * time.Millisecond}); got != 2 {
		t.Fatal(got)
	}
}

func TestCLIProfileIsolation(t *testing.T) {
	dir := isolateDashboard(t)
	service, err := NewService(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int32
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		service.statusHandler(w, r)
	}))
	addr := server.Listener.Addr().String()
	service.cfg.StatusAddr = addr
	server.Start()
	defer server.Close()
	if !existingMonitor(addr) {
		t.Fatal("matching instance missed")
	}
	service.profile = "different-data-directory"
	if existingMonitor(addr) {
		t.Fatal("foreign monitor matched")
	}
	var answer Decision
	if localQuery(addr, "route", map[string]string{"kernel": "probe", "workload": "sample"}, &answer) {
		t.Fatal("foreign monitor accepted a CLI route")
	}
	if _, _, d := service.router.Stats(); len(d) != 0 {
		t.Fatal("cross-directory activity was recorded")
	}
	cfg := fmt.Sprintf("{\"status_addr\":%q}", addr)
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ZCHIP_SELFTEST_INNER", "0")
	if cmdRoute("probe", "sample") != 0 {
		t.Fatal("local routing failed")
	}
	if _, err := os.Stat(filepath.Join(dir, "decisions.jsonl")); err != nil {
		t.Fatal(err)
	}
	if _, _, d := service.router.Stats(); len(d) != 0 {
		t.Fatal("foreign monitor received a decision")
	}
	service.profile = currentProfile()
	if cmdRoute("probe", "live") != 0 {
		t.Fatal("same-profile routing failed")
	}
	if _, _, d := service.router.Stats(); len(d) != 1 || d[0].Workload != "live" {
		t.Fatal("lost same-profile route")
	}
	n := hits.Load()
	t.Setenv("ZCHIP_SELFTEST_INNER", "1")
	if cmdRoute("probe", "test") != 0 || hits.Load() != n {
		t.Fatal("self-test contacted a live monitor")
	}
	if _, _, d := service.router.Stats(); len(d) != 1 {
		t.Fatal("test appeared in live activity")
	}
}
