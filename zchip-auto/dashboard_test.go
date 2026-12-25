package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func isolateDashboard(t *testing.T) string {
	t.Helper()
	old := dataDirOverride
	dataDirOverride = t.TempDir()
	t.Cleanup(func() { dataDirOverride = old })
	return dataDirOverride
}

func TestDashboardLoopback(t *testing.T) {
	dir := isolateDashboard(t)
	for _, addr := range []string{":38114", "0.0.0.0:38114", "[::]:38114", "192.0.2.3:38114",
		"example.invalid:38114", "127.0.0.1:0", "127.0.0.1:65536", "127.0.0.1:38114/path", "[::1%zone]:38114"} {
		cfg := Config{StatusAddr: addr}
		data, _ := json.Marshal(cfg)
		if err := os.WriteFile(filepath.Join(dir, "config.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := LoadConfig(); err == nil {
			t.Errorf("LoadConfig accepted %q", addr)
		}
		if _, err := NewService(cfg); err == nil {
			t.Errorf("NewService accepted %q", addr)
		}
	}
	for input, want := range map[string]string{
		"": "127.0.0.1:38114", "localhost:9000": "127.0.0.1:9000",
		"[::1]:8000": "[::1]:8000", "127.0.0.5:9000": "127.0.0.5:9000",
	} {
		cfg := Config{StatusAddr: input}
		if err := cfg.normalizeStatusAddr(); err != nil || cfg.StatusAddr != want {
			t.Errorf("normalizing %q gave %q, %v", input, cfg.StatusAddr, err)
		}
	}
}

func TestDashboardBrowserControls(t *testing.T) {
	dir := isolateDashboard(t)
	s, err := NewService(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	host := s.cfg.StatusAddr
	origin := "http://" + host
	request := func(method, path, host, origin, site string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+host+path, nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if site != "" {
			r.Header.Set("Sec-Fetch-Site", site)
		}
		rec := httptest.NewRecorder()
		s.statusHandler(rec, r)
		return rec
	}
	for _, path := range []string{"/", "/api/status"} {
		rec := request("GET", path, host, "", "")
		if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s status %d, cache %q", path, rec.Code, rec.Header().Get("Cache-Control"))
		}
		if rec := request("GET", path, "example.invalid", "", ""); rec.Code != http.StatusForbidden {
			t.Errorf("unrecognized host for %s gave %d", path, rec.Code)
		}
	}
	for _, path := range []string{"/api/off", "/api/on", "/api/bench", "/api/check", "/api/ask", "/api/route"} {
		for _, c := range []struct{ origin, site string }{
			{"", ""}, {"null", ""}, {"https://example.invalid", ""}, {"http://127.0.0.1:60000", "same-site"}, {origin, "cross-site"},
		} {
			rec := request("POST", path, host, c.origin, c.site)
			if rec.Code != http.StatusForbidden {
				t.Errorf("%s with origin %q and site %q gave %d", path, c.origin, c.site, rec.Code)
			}
		}
		if rec := request("GET", path, host, origin, "same-origin"); rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("GET %s gave %d", path, rec.Code)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "state.json")); !os.IsNotExist(err) {
		t.Fatal("rejected requests modified the switch")
	}
	for _, path := range []string{"/api/off", "/api/on"} {
		rec := request("POST", path, host, origin, "same-origin")
		if rec.Code >= 400 || readOff() != strings.HasSuffix(path, "/off") {
			t.Fatalf("%s gave %d, off=%v", path, rec.Code, readOff())
		}
	}
}

func TestSwitchStateAndRecovery(t *testing.T) {
	dir := isolateDashboard(t)
	state := filepath.Join(dir, "state.json")
	if off, err := loadOff(); err != nil || off {
		t.Fatalf("first run: off=%v err=%v", off, err)
	}
	for _, bad := range []string{"", "{", "null", "{}", `{"off":null}`, `{"off":1}`, `{"off":false`} {
		if err := os.WriteFile(state, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if off, err := loadOff(); !off || err == nil {
			t.Errorf("corrupt state %q: off=%v err=%v", bad, off, err)
		}
	}
	for _, want := range []bool{true, false, true} {
		if err := writeOff(want); err != nil {
			t.Fatal(err)
		}
		if off, err := loadOff(); err != nil || off != want {
			t.Fatalf("updated switch: off=%v err=%v, want %v", off, err, want)
		}
	}
	// A directory at the destination forces the replacement to fail.
	blocked := filepath.Join(dir, "blocked")
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}
	if err := writeStateFile(blocked, []byte("data")); err == nil {
		t.Fatal("expected failed replacement")
	}
	if names, err := os.ReadDir(dir); err != nil || len(names) != 2 {
		t.Fatalf("temporary state file leaked: %v (%v)", names, err)
	}
}
