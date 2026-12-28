package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

func TestBundledGuideMatchesFullModel(t *testing.T) {
	full, original, err := decodeMind(stockMind, "fixture")
	if err != nil || full == nil || original.Mode != ModeModel {
		t.Fatalf("full decode: %+v %v", original, err)
	}
	guide, verified, err := loadBundledMind("fixture")
	if err != nil || guide == nil || verified != original || guide.Status != full.Status ||
		!reflect.DeepEqual(guide.Header, full.Header) {
		t.Fatalf("verification differs: %+v vs %+v (%v)", verified, original, err)
	}
	if len(full.Values) != 77 || len(full.Ints) != 77 || verified.Valid != 5623808 ||
		verified.SignedMapping != "zchip-offset16" {
		t.Fatalf("unexpected stock model: %+v", verified)
	}
	if len(guide.Values) != 1 || len(guide.Ints) != 0 {
		t.Fatalf("unexpected retained tensors: %d float, %d signed", len(guide.Values), len(guide.Ints))
	}
	want, got := full.Values["tok.weight"], guide.Values["tok.weight"]
	if len(want) != 1600*mindWidth || len(got) != len(want) {
		t.Fatal("missing or incomplete embedding table")
	}
	for i, x := range want {
		if math.Float32bits(got[i]) != math.Float32bits(x) {
			t.Fatalf("different token embedding at %d", i)
		}
	}
	before, after := newMindGuide(full), newMindGuide(guide)
	if before == nil || !reflect.DeepEqual(before, after) {
		t.Fatal("the guide's words, cues or anchors changed")
	}
}

func TestGuideValidatesUnusedTensors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fixture.v14")
	// Check unused tensors on both sides of the embedding table,
	// including a non-byte-aligned final word.
	if err := WriteAgentWeights(path, []fixtureTensor{
		{name: "first", scales: []float32{1}, ints: []int8{2, -8}},
		{name: "tok.weight", scales: []float32{.125, .5}, ints: []int8{1, 2, 3, -2, -1, 0}},
		{name: "last", scales: []float32{.75}, ints: []int8{1, -1, 0, -4, 8}},
	}); err != nil {
		t.Fatal(err)
	}
	clean, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	first := 12 + int(binary.LittleEndian.Uint32(clean[8:]))
	last := len(clean) - (4 + (5*14+7)/8)
	var rejected uint16
	for rejected < 1<<14 && Recover14(rejected) >= 0 {
		rejected++
	}
	if rejected == 1<<14 {
		t.Fatal("missing invalid fixture word")
	}
	for _, tc := range []struct {
		name      string
		modify    func([]byte) []byte
		mode      AgentMode
		recovered int
	}{
		{"clean", func(b []byte) []byte { return b }, ModeModel, 0},
		{"first-scale", func(b []byte) []byte {
			binary.LittleEndian.PutUint32(b[first:], 0x7fc00000)
			return b
		}, ModeRuleFallback, 0},
		{"last-scale", func(b []byte) []byte {
			binary.LittleEndian.PutUint32(b[last:], 0x7f800000)
			return b
		}, ModeRuleFallback, 0},
		{"correctable", func(b []byte) []byte {
			b[first+4] ^= 1
			b[last+4] ^= 3
			return b
		}, ModeModel, 2},
		{"rejected", func(b []byte) []byte {
			start := b[last+4:]
			binary.LittleEndian.PutUint16(start, binary.LittleEndian.Uint16(start)&0xc000|rejected)
			return b
		}, ModeRuleFallback, 0},
		{"padding", func(b []byte) []byte { b[len(b)-1] |= 0x80; return b }, ModeRuleFallback, 0},
		{"short", func(b []byte) []byte { return b[:len(b)-1] }, ModeRuleFallback, 0},
		{"trailing", func(b []byte) []byte { return append(b, 0) }, ModeRuleFallback, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := tc.modify(append([]byte(nil), clean...))
			full, want, err := decodeMind(data, path)
			if err != nil || want.Mode != tc.mode || want.Recovered != tc.recovered {
				t.Fatalf("fixture: %+v %v", want, err)
			}
			model, got, err := decodeMindTensors(data, path, true)
			if err != nil || got != want || (model == nil) != (full == nil) {
				t.Fatalf("guide: %+v full: %+v (%v)", got, want, err)
			}
			if model != nil && !reflect.DeepEqual(model.Values["tok.weight"], full.Values["tok.weight"]) {
				t.Fatal("token values changed")
			}
		})
	}
}

func TestGuideBlockBoundaries(t *testing.T) {
	for _, width := range []int{1, 3, 255, 256, 1023, 1024, 1025, 2051} {
		rows := 1 + 2050/width
		count := rows * width
		scales := make([]float32, rows)
		scaleData := make([]byte, rows*4)
		for i := range scales {
			scales[i] = float32(i-1) * .125
			binary.LittleEndian.PutUint32(scaleData[i*4:], math.Float32bits(scales[i]))
		}
		clean := make([]uint16, count)
		for i := range clean {
			clean[i] = Codewords[i%32]
		}
		for _, fault := range []int{-1, 1023, 1024, 1025, 2048, count - 1} {
			words := append([]uint16(nil), clean...)
			words[0] ^= 1
			words[count-1] ^= 3
			if fault >= 0 {
				words[fault] = 0 // rejected by this codebook
			}
			packed := PackWords(words)
			var full, guide AgentStatus
			ints := make([]int8, count)
			if bad := unpackMind(packed, ints, &full); bad != fault {
				t.Fatalf("unexpected full decode result %d", bad)
			}
			values, bad := decodeGuideRows(packed, scaleData, count, width, &guide)
			if bad != fault || guide != full || (fault >= 0 && values != nil) {
				t.Fatalf("row width %d, fault %d: %d %+v vs %+v", width, fault, bad, guide, full)
			}
			if fault < 0 {
				for i, want := range expandRows(ints, scales) {
					if math.Float32bits(values[i]) != math.Float32bits(want) {
						t.Fatalf("width %d: scaled value changed at %d", width, i)
					}
				}
			}
		}
	}
}

func TestMonitorReopenDoesNotStartASecondService(t *testing.T) {
	dir := isolateDashboard(t)
	profile := currentProfile()
	for _, tc := range []struct {
		name, profile, version string
		open, reuse            bool
	}{
		{"existing", profile, AppVersion, true, true},
		{"other-profile", "another-directory", AppVersion, true, false},
		{"different-version", profile, "unrelated", true, false},
		{"background", profile, AppVersion, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				if r.Method != http.MethodGet || r.URL.Path != "/api/status" {
					t.Error("unexpected monitor request")
				}
				w.Header().Set(profileHeader, tc.profile)
				json.NewEncoder(w).Encode(StatusSnapshot{Version: tc.version, Agent: AgentStatus{Mode: ModeModel}})
			}))
			defer server.Close()
			cfg := DefaultConfig()
			cfg.StatusAddr = server.Listener.Addr().String()
			svc, ln, err := prepareMonitor(cfg, tc.open)
			if ln != nil {
				ln.Close()
			}
			if err == nil || svc != nil || ln != nil || errors.Is(err, errMonitorRunning) != tc.reuse {
				t.Fatalf("unexpected result for occupied listener: %v", err)
			}
			if (hits.Load() != 0) != tc.open {
				t.Fatalf("unexpected status requests: %d", hits.Load())
			}
			if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
				t.Fatalf("reopen touched the data directory: %v %v", files, err)
			}
		})
	}
}

func TestMonitorReopenWaitsForStartup(t *testing.T) {
	dir := isolateDashboard(t)
	profile := currentProfile()
	// A first launch owns the port while it checks the full managed file.
	// Delay the status response beyond the one-second CLI probe timeout.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(1200 * time.Millisecond):
		}
		w.Header().Set(profileHeader, profile)
		json.NewEncoder(w).Encode(StatusSnapshot{Version: AppVersion, Agent: AgentStatus{Mode: ModeModel}})
	}))
	defer server.Close()
	cfg := DefaultConfig()
	cfg.StatusAddr = server.Listener.Addr().String()
	svc, ln, err := prepareMonitor(cfg, true)
	if ln != nil {
		ln.Close()
	}
	if err != errMonitorRunning || svc != nil || ln != nil {
		t.Fatalf("delayed matching monitor was not reused: %v", err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("reopen touched the data directory: %v %v", files, err)
	}
}

func TestMonitorReservesOnlyLoopbackAndChecksOnFirstOpen(t *testing.T) {
	isolateDashboard(t)
	cfg := DefaultConfig()
	cfg.StatusAddr = "0.0.0.0:0"
	if _, ln, err := prepareMonitor(cfg, true); ln != nil || err == nil || err == errMonitorRunning {
		if ln != nil {
			ln.Close()
		}
		t.Fatal("an invalid address reached startup")
	}
	// Use an ephemeral port, never the installed monitor or a real tray.
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg.StatusAddr = probe.Addr().String()
	probe.Close()
	svc, ln, err := prepareMonitor(cfg, true)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if ln.Addr().String() != cfg.StatusAddr || !svc.openMonitor || !svc.managed ||
		svc.guide == nil || svc.agentStatus.Valid != 5623808 || svc.health.Problem != "" {
		t.Fatalf("first launch: %+v %q", svc.agentStatus, svc.health.Problem)
	}
}
