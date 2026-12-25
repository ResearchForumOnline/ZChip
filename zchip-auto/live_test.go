package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDashboardRefreshAndFailureRecovery(t *testing.T) {
	dir := isolateDashboard(t)
	cfg := DefaultConfig()
	cfg.AgentWeightsPath = filepath.Join(dir, "local.v14")
	cfg.CertificatesPath = filepath.Join(dir, "cert.json")
	path := filepath.Join(dir, "calibration.json")
	oversizeFixture(t, path, maxCalibrationBytes)
	s, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	v := s.snapshot()
	if v.Agent.Mode != ModeRuleFallback || v.Certificates != 0 || v.CertWarning == "" || v.BenchError == "" || v.Problem == "" {
		t.Fatal("missing startup warnings")
	}
	if info, err := os.Stat(path); err != nil || info.Size() != maxCalibrationBytes+1 {
		t.Fatal("oversized file was changed")
	}
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg.CertificatesPath, stockCertificates, 0600); err != nil {
		t.Fatal(err)
	}
	if err := WriteAgentWeights(cfg.AgentWeightsPath, []fixtureTensor{{name: "foo", shape: []int{1, 3}, ints: []int8{1, -2, 3}, scales: []float32{0.125}}}); err != nil {
		t.Fatal(err)
	}
	s.finishCheck()
	v = s.snapshot()
	if v.Agent.Mode != ModeModel || v.Agent.Valid != 3 || v.Certificates != 5 || v.CertWarning != "" || v.BenchError != "" || v.Problem != "" || len(v.Notes) != 1 {
		t.Fatalf("incomplete recovery: %+v", v.Health)
	}
	if err := os.WriteFile(cfg.CertificatesPath, []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	s.finishCheck()
	v = s.snapshot()
	if v.Certificates != 0 || v.CertWarning == "" {
		t.Fatal("stale certificate store")
	}
}

func TestDashboardQueries(t *testing.T) {
	isolateDashboard(t)
	s, e := NewService(DefaultConfig())
	if e != nil {
		t.Fatal(e)
	}
	call := func(route, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://"+s.cfg.StatusAddr+route, bytes.NewBufferString(body))
		r.Header.Set("Origin", "http://"+s.cfg.StatusAddr)
		w := httptest.NewRecorder()
		s.statusHandler(w, r)
		return w
	}
	for _, raw := range []string{"", "{}", `{"topic":"mind","question":"status"}`, `{"question":"` + string(bytes.Repeat([]byte{'x'}, 1050)) + `"}`} {
		if call("/api/ask", raw).Code != 400 {
			t.Fatal("bad question accepted")
		}
	}
	r := call("/api/ask", `{"topic":"privacy"}`)
	var a AskAnswer
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &a) != nil || a.Topic != "privacy" {
		t.Fatal("wrong topic")
	}
	r = call("/api/route", `{"kernel":"test","workload":"preview"}`)
	var d Decision
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &d) != nil || d.Routed || s.snapshot().FellBack != 1 {
		t.Fatal("live routing must report fallback")
	}
}

func TestValidSubstitutionAndScaleRestore(t *testing.T) {
	dir := isolateDashboard(t)
	path := filepath.Join(dir, "bundled-mind-v1.v14")
	begin := 12 + int(uint32(stockMind[8])|uint32(stockMind[9])<<8|uint32(stockMind[10])<<16|uint32(stockMind[11])<<24)
	for _, index := range []int{begin, begin + 1600*4} {
		data := bytes.Clone(stockMind)
		if index == begin {
			data[index] ^= 1
		} else {
			first := uint16(data[index]) | uint16(data[index+1]&63)<<8
			other := Codewords[(PayloadOf(first)+1)%32]
			data[index] = byte(other)
			data[index+1] = data[index+1]&192 | byte(other>>8)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		if c, e := ScrubAgentWeights(path); e != nil || c.Detected != 0 {
			t.Fatalf("word control %v %v", c, e)
		}
		if msg, e := ensureMind(path); e != nil || msg == "" || verifyPackedCopy(path, stockMind) != nil {
			t.Fatal("byte comparison missed changed file")
		}
	}
}
