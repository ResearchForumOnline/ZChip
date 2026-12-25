package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
)

// Exercise real managed files exclusively in the self-test's private directory.
func checkRecovery(t *selfTest, dir string) {
	path := filepath.Join(dir, "bundled-mind-v1.v14")
	_, err := ensureMind(path)
	t.check("embedded model fingerprint", err == nil && verifyPackedCopy(path, stockMind) == nil, fmt.Sprintf("%d bytes", len(stockMind)))
	if err != nil {
		return
	}
	_, a, err := LoadAgentWeights(path)
	t.check("complete ZChip Mind", err == nil && a.Mode == ModeModel && a.Valid == 5623808 && a.Rejected == 0, fmt.Sprintf("valid=%d rejected=%d", a.Valid, a.Rejected))
	var certs CertStore
	err = json.Unmarshal(stockCertificates, &certs)
	t.check("embedded research records", err == nil && certs.Count() == 5, fmt.Sprintf("%d valid", certs.Count()))
	damaged := bytes.Clone(stockMind)
	damaged[12] ^= 1
	err = os.WriteFile(path, damaged, 0600)
	msg, e := ensureMind(path)
	t.check("repair damaged header", err == nil && e == nil && msg != "" && verifyPackedCopy(path, stockMind) == nil, msg)
	backups, _ := filepath.Glob(path + ".bak-*")
	t.check("preserve pre-repair bytes", len(backups) == 1 && verifyPackedCopy(backups[0], damaged) == nil, "verified backup")
	msg, e = ensureMind(path)
	t.check("healthy recheck is a no-op", e == nil && msg == "", fmt.Sprint(e))
	calpath := filepath.Join(dir, "calibration.json")
	err = os.WriteFile(calpath, []byte("{"), 0600)
	var health Health
	cal, e := safeCalibration(&health)
	t.check("damaged calibration grants no routes", err == nil && e == nil && len(cal.Wins) == 0 && len(health.Notes) == 1, fmt.Sprint(e))
	backups, _ = filepath.Glob(calpath + ".bak-*")
	t.check("previous calibration retained", len(backups) == 1 && verifyPackedCopy(backups[0], []byte("{")) == nil, "checked original")
	err = os.WriteFile(filepath.Join(dir, "state.json"), []byte("{}"), 0600)
	t.check("ambiguous switch pauses work", err == nil && readOff(), "missing off flag")
	e = writeOff(false)
	t.check("explicit switch choice recovers", e == nil && !readOff(), fmt.Sprint(e))
	cfg := DefaultConfig()
	cfg.StatusAddr = "0.0.0.0:8888"
	t.check("nonlocal dashboard rejected", cfg.normalizeStatusAddr() != nil, "loopback required")
	cfg = DefaultConfig()
	cfg.AgentWeightsPath = filepath.Join(dir, "custom.v14")
	err = os.WriteFile(cfg.AgentWeightsPath, []byte("custom"), 0600)
	svc, e := NewService(cfg)
	t.check("operator model is never replaced", err == nil && e == nil && svc.agentStatus.Mode == ModeRuleFallback && verifyPackedCopy(cfg.AgentWeightsPath, []byte("custom")) == nil, fmt.Sprint(e))
	if e != nil {
		return
	}
	call := func(method, route, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+cfg.StatusAddr+route, nil)
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		svc.statusHandler(w, r)
		return w
	}
	w := call("GET", "/", "")
	t.check("offline monitor served", w.Code == 200 && bytes.Contains(w.Body.Bytes(), []byte("/api/status")) && w.Header().Get("Content-Security-Policy") != "", "embedded HTML and local API")
	sample := PackWords([]uint16{Codewords[7], Codewords[4] ^ 3, Codewords[2] ^ 7, Codewords[8]})
	c, e := ScanPackedV14(sample, 4)
	t.check("packed scan identifies mixed damage", e == nil && c.Valid == 2 && c.Recovered == 1 && c.Rejected == 1, fmt.Sprintf("valid %d, recoverable %d, rejected %d", c.Valid, c.Recovered, c.Rejected))
	raw := filepath.Join(dir, "readonly.v14")
	err = os.WriteFile(raw, sample, 0600)
	scanned, e := ScanPackedFile(raw, 4)
	t.check("read-only file scan keeps original bytes", err == nil && e == nil && scanned.Rejected == 1 && verifyPackedCopy(raw, sample) == nil, "mixed damage")
	sample = PackWords([]uint16{Codewords[7] ^ 1, Codewords[4] ^ 3})
	err = os.WriteFile(raw, sample, 0600)
	repaired, e := ScrubPackedFile(raw, 2)
	copies, _ := filepath.Glob(raw + ".bak-*")
	t.check("verified packed repair retains original", err == nil && e == nil && repaired.Recovered == 2 && len(copies) == 1 && verifyPackedCopy(copies[0], sample) == nil && verifyPackedCopy(raw, PackWords([]uint16{Codewords[7], Codewords[4]})) == nil, "two corrected words")
	t.check("guide refuses to run commands", svc.ask("delete all files").Mode == "abstain" && !svc.IsOff(), "no action")
	t.check("local guide reports live state", svc.explainTopic("status").Topic == "status", "status")
	w = call("POST", "/api/off", "https://example.invalid")
	t.check("cross-origin controls denied", w.Code == http.StatusForbidden && !readOff(), w.Result().Status)
	w = call("POST", "/api/off", "http://"+cfg.StatusAddr)
	t.check("local switch persists", w.Code == http.StatusNoContent && readOff(), w.Result().Status)
	t.check("off blocks checks and benchmarks", !svc.beginJob(false) && !svc.beginJob(true), "no new jobs accepted")
}
