package main

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestServerLocalBoundary(t *testing.T) {
	for _, addr := range []string{":38115", "0.0.0.0:38115", "[::]:38115", "example.invalid:38115", "127.0.0.1:0"} {
		cfg := Config{StatusAddr: addr}
		if err := cfg.validate(); err == nil {
			t.Errorf("accepted %q", addr)
		}
		if _, err := NewService(cfg, "", log.New(io.Discard, "", 0)); err == nil {
			t.Errorf("service bypassed validation for %q", addr)
		}
	}
	cfg := Config{StatusAddr: "localhost:38115"}
	if err := cfg.validate(); err != nil || cfg.StatusAddr != "127.0.0.1:38115" {
		t.Fatalf("localhost normalization failed: %s (%v)", cfg.StatusAddr, err)
	}
	handler := (&Service{cfg: cfg}).localHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, c := range []struct {
		host, origin, site string
		want               int
	}{
		{cfg.StatusAddr, "", "", 204},
		{cfg.StatusAddr, "http://" + cfg.StatusAddr, "same-origin", 204},
		{"example.invalid", "", "", 403},
		{cfg.StatusAddr, "https://example.invalid", "", 403},
		{cfg.StatusAddr, "null", "", 403},
		{cfg.StatusAddr, "", "cross-site", 403},
	} {
		r := httptest.NewRequest("POST", "http://"+c.host+"/api/scrub", nil)
		r.Header.Set("Origin", c.origin)
		r.Header.Set("Sec-Fetch-Site", c.site)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		if rec.Code != c.want {
			t.Errorf("%+v gave %d", c, rec.Code)
		}
	}
}
