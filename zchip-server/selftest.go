package main

// Self-test: proves the server skeleton's own claims on this
// machine, and nothing more. Every check prints PASS or FAIL; the
// exit code is non-zero if any check fails. Never claim a run
// passed unless it did (the project's standing rule).
//
// Covered: the V14 codebook; the config loader (defaults, partial
// files, malformed files, the loopback rule); the certificate
// store including the server edition's ratio cross-check; the
// agent loader end to end (fixture, recovery, rejection, hostile
// headers); the vault scrubber; the router contract; the data
// directory resolution and legacy-state adoption (the MSIX fix,
// mirrored from the auto edition); and the service itself over
// HTTP (status, metrics, route, scrub, method discipline,
// graceful shutdown).

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type selfTest struct {
	failures int
}

func (t *selfTest) check(name string, ok bool, detail string) {
	status := "PASS"
	if !ok {
		status = "FAIL"
		t.failures++
	}
	fmt.Printf("[%s] %s — %s\n", status, name, detail)
}

func runSelfTest() int {
	t := &selfTest{}
	fmt.Println("zchip-server self-test (skeleton; no performance claims)")

	// Isolate all state in a temp data dir.
	tmp, err := os.MkdirTemp("", "zchip-server-selftest-*")
	if err != nil {
		fmt.Println("self-test: cannot make temp dir:", err)
		return 1
	}
	defer os.RemoveAll(tmp)
	defer func() { dataDirOverride = "" }()
	dataDirOverride = tmp

	// --- V14 codebook ---
	roundTrip := true
	for v := -16; v <= 15; v++ {
		w, ok := Pack5(v)
		if !ok || !Valid14(w) {
			roundTrip = false
			break
		}
		back, ok := Unpack5(w)
		if !ok || back != v {
			roundTrip = false
			break
		}
	}
	t.check("v14 pack5 round trip -16..15", roundTrip, "all 32 signed values encode and strictly decode")

	recovery := true
	rng := rand.New(rand.NewSource(7))
	for trial := 0; trial < 2000 && recovery; trial++ {
		p := rng.Intn(32)
		damaged := Codewords[p] ^ (1 << uint(rng.Intn(14))) ^ (1 << uint(rng.Intn(14)))
		if Recover14(damaged) != p {
			recovery = false
		}
	}
	t.check("v14 two-flip recovery", recovery, "2000 random two-flip damages all recover")

	// --- Config loader ---
	cfgMissing, _, err := LoadConfig(filepath.Join(tmp, "absent.json"))
	t.check("config: missing file yields defaults", err == nil &&
		cfgMissing.StatusAddr == DefaultConfig().StatusAddr &&
		cfgMissing.MachineClass == DefaultConfig().MachineClass &&
		cfgMissing.ScrubIntervalSeconds == DefaultConfig().ScrubIntervalSeconds,
		fmt.Sprintf("addr=%s class=%s interval=%d", cfgMissing.StatusAddr, cfgMissing.MachineClass, cfgMissing.ScrubIntervalSeconds))

	partialPath := filepath.Join(tmp, "partial.json")
	os.WriteFile(partialPath, []byte(`{"machine_class":"test-class"}`), 0o644)
	cfgPartial, _, err := LoadConfig(partialPath)
	t.check("config: missing fields fall back to defaults", err == nil &&
		cfgPartial.MachineClass == "test-class" &&
		cfgPartial.StatusAddr == DefaultConfig().StatusAddr,
		fmt.Sprintf("class=%s addr=%s", cfgPartial.MachineClass, cfgPartial.StatusAddr))

	badPath := filepath.Join(tmp, "bad.json")
	os.WriteFile(badPath, []byte(`{"status_addr": 42}`), 0o644)
	_, _, err = LoadConfig(badPath)
	t.check("config: malformed file is a named error", err != nil && strings.Contains(err.Error(), "bad.json"),
		fmt.Sprint(err))

	lanPath := filepath.Join(tmp, "lan.json")
	os.WriteFile(lanPath, []byte(`{"status_addr":"0.0.0.0:9999"}`), 0o644)
	_, _, err = LoadConfig(lanPath)
	t.check("config: non-loopback status address refused", err != nil && strings.Contains(err.Error(), "loopback"),
		fmt.Sprint(err))

	// --- Certificate store ---
	emptyCerts := filepath.Join(tmp, "certs-empty.json")
	os.WriteFile(emptyCerts, []byte(`{"certificates": []}`), 0o644)
	store, err := LoadCertStore(Config{CertificatesPath: emptyCerts})
	t.check("certs: empty store loads with zero valid", err == nil && store.Count() == 0,
		fmt.Sprintf("err=%v", err))

	badCerts := filepath.Join(tmp, "certs-bad.json")
	os.WriteFile(badCerts, []byte(`{"certificates": [`), 0o644)
	_, err = LoadCertStore(Config{CertificatesPath: badCerts})
	t.check("certs: malformed file is an error, not an empty store", err != nil, fmt.Sprint(err))

	p8Cert := Certificate{
		Kernel: "direction-score", Workload: "agent-scale direction scoring, <=128-length vectors",
		MachineClass: MachineClass(), KernelMedianMs: 1.37, ControlMedianMs: 1.98,
		Control: "NumPy", Ratio: 1.45, Machine: "self-test", Date: "2026-12-25", ProtocolItem: "P8",
	}
	t.check("certs: P8-shaped certificate is valid", p8Cert.Valid(),
		fmt.Sprintf("implied ratio %.3f vs stated %.2f", p8Cert.ControlMedianMs/p8Cert.KernelMedianMs, p8Cert.Ratio))

	forged := p8Cert
	forged.Ratio = 9.99 // headline contradicts its own medians
	t.check("certs: ratio contradicting its own medians is invalid", !forged.Valid(),
		"server-edition cross-check (BREAK.md B4)")

	loser := p8Cert
	loser.Ratio, loser.KernelMedianMs, loser.ControlMedianMs = 0.9, 2.0, 1.8
	t.check("certs: a measured loss never authorises a route", !loser.Valid(), "ratio <= 1 rejected")

	// --- Agent loader ---
	fixture := filepath.Join(tmp, "zchip-mind.v14")
	ints := make([]int8, 64)
	for i := range ints {
		ints[i] = int8((i % 31) - 15)
	}
	err = WriteAgentWeights(fixture, []fixtureTensor{
		{name: "tok_embeddings.weight", shape: []int{8, 8},
			scales: []float32{0.5, 0.25, 1, 2, 0.125, 4, 0.75, 1.5}, ints: ints},
	})
	t.check("agent: fixture writes in the shipping format", err == nil, fmt.Sprint(err))

	model, status, err := LoadAgentWeights(fixture)
	exact := err == nil && model != nil && status.Mode == ModeModel
	if exact {
		got := model.Ints["tok_embeddings.weight"]
		if len(got) != len(ints) {
			exact = false
		}
		for i := range ints {
			if exact && got[i] != ints[i] {
				exact = false
			}
		}
	}
	t.check("agent: loader verifies and decodes exact integers", exact,
		fmt.Sprintf("mode=%s valid=%d", status.Mode, status.Valid))

	data, _ := os.ReadFile(fixture)
	data[len(data)-1] ^= 0x01
	dmgPath := filepath.Join(tmp, "damaged.v14")
	os.WriteFile(dmgPath, data, 0o644)
	_, dstatus, _ := LoadAgentWeights(dmgPath)
	t.check("agent: one-flip damage loads recovered", dstatus.Mode == ModeModel && dstatus.Recovered >= 1,
		fmt.Sprintf("mode=%s recovered=%d", dstatus.Mode, dstatus.Recovered))

	// Hostile header: negative word count (BREAK.md B5).
	evilPath := filepath.Join(tmp, "evil.v14")
	writeRawMind(evilPath, `{"format":1,"name":"evil","tensors":[{"name":"t","shape":[1],"rows":1,"count":-5}]}`)
	_, estatus, _ := LoadAgentWeights(evilPath)
	t.check("agent: negative-dimension header rejected, no panic",
		estatus.Mode == ModeRuleFallback && strings.Contains(estatus.Reason, "negative"),
		estatus.Reason)
	_, serr := ScrubAgentWeights(evilPath)
	t.check("vault: scrubber rejects the same header, no panic", serr != nil, fmt.Sprint(serr))

	// --- Vault scrubber ---
	scrubWords := []uint16{Codewords[3], Codewords[3] ^ 0x01, 0}
	c := ScrubWords(scrubWords)
	t.check("vault: scrub counters", c.Valid == 1 && c.Recovered == 1 && c.Rejected == 1,
		fmt.Sprintf("valid=%d detected=%d recovered=%d rejected=%d", c.Valid, c.Detected, c.Recovered, c.Rejected))
	fc, err := ScrubAgentWeights(fixture)
	t.check("vault: agent file scrub counts every word", err == nil && fc.Valid == 64 && fc.Files == 1,
		fmt.Sprintf("valid=%d files=%d err=%v", fc.Valid, fc.Files, err))

	// --- Stored form v2: per-role codebooks (R3; same fixtures as
	// the tray edition's suite — the editions' fixtures must not
	// diverge) ---
	v2RowPayloads := [][]int{{0, 1, 2, 3}, {4, 5, 6}, {31, 30, 29, 28, 27}}
	v2Roles := []int{CodebookV14, CodebookFp, CodebookV14}
	var v2Words []uint16
	for r, row := range v2RowPayloads {
		for _, p := range row {
			v2Words = append(v2Words, CodewordFor(v2Roles[r], p))
		}
	}
	v2Back, v2Err := UnpackWords(PackWords(v2Words), len(v2Words))
	v2RT := v2Err == nil && len(v2Back) == len(v2Words)
	if v2RT {
		i := 0
		for r, row := range v2RowPayloads {
			for _, p := range row {
				if PayloadFor(v2Roles[r], v2Back[i]) != p {
					v2RT = false
				}
				i++
			}
		}
	}
	t.check("vault: v2 mixed-codebook pack round trip", v2RT,
		"12 words across V14/F'/V14 rows strictly decode under their assigned tables")

	fpOnly := CodewordsFp[0]
	pre := ValidFp(fpOnly) && !Valid14(fpOnly) && Recover14(fpOnly) == -1
	pair := []uint16{fpOnly, fpOnly}
	cw := ScrubWordsAssigned(pair, []uint8{CodebookV14, CodebookFp})
	dmg := CodewordsFp[5] ^ 0x01
	dmgFp := []uint16{dmg}
	crFp := ScrubWordsAssigned(dmgFp, []uint8{CodebookFp})
	dmgV := []uint16{dmg}
	crV := ScrubWordsAssigned(dmgV, []uint8{CodebookV14})
	t.check("vault: v2 wrong-codebook word invalid for its row",
		pre && cw.Valid == 1 && cw.Detected == 1 && cw.Recovered == 0 && cw.Rejected == 1 &&
			cw.ByCodebook[CodebookV14].Rejected == 1 && cw.ByCodebook[CodebookFp].Valid == 1 &&
			pair[0] == fpOnly && pair[1] == fpOnly &&
			crFp.Recovered == 1 && dmgFp[0] == CodewordsFp[5] &&
			crV.Valid == 0 && crV.Detected == 1 && dmgV[0] != CodewordsFp[5],
		fmt.Sprintf("pre=%v pair v/d/rec/rej=%d/%d/%d/%d fp-rec=%d v14-on-fp-word det=%d",
			pre, cw.Valid, cw.Detected, cw.Recovered, cw.Rejected,
			crFp.Recovered, crV.Detected))

	mixed := []uint16{
		Codewords[1], Codewords[2] ^ 0x01, Codewords[3], fpOnly,
		fpOnly, CodewordsFp[1], CodewordsFp[2] ^ 0x01, CodewordsFp[3],
	}
	mixedPath := filepath.Join(tmp, "mixed.pack")
	os.WriteFile(mixedPath, PackWords(mixed), 0o644)
	mixedBefore, _ := os.ReadFile(mixedPath)
	fc2, ferr := ScrubPackedFileV2(mixedPath, len(mixed), []int{4, 4}, []byte{0b10})
	mixedAfter, _ := os.ReadFile(mixedPath)
	splitOK := fc2.ByCodebook[CodebookV14] == CodebookCounters{Valid: 2, Detected: 2, Recovered: 1, Rejected: 1} &&
		fc2.ByCodebook[CodebookFp] == CodebookCounters{Valid: 3, Detected: 1, Recovered: 1, Rejected: 0}
	clean := []uint16{
		Codewords[1], Codewords[2] ^ 0x01, Codewords[3], Codewords[4],
		fpOnly, CodewordsFp[1], CodewordsFp[2] ^ 0x01, CodewordsFp[3],
	}
	cleanPath := filepath.Join(tmp, "mixed-clean.pack")
	os.WriteFile(cleanPath, PackWords(clean), 0o644)
	cc1, cerr1 := ScrubPackedFileV2(cleanPath, len(clean), []int{4, 4}, []byte{0b10})
	cc2, cerr2 := ScrubPackedFileV2(cleanPath, len(clean), []int{4, 4}, []byte{0b10})
	t.check("vault: v2 scrub counters split on a mixed file",
		ferr == nil && fc2.Valid == 5 && fc2.Detected == 3 && fc2.Recovered == 2 && fc2.Rejected == 1 &&
			splitOK && string(mixedBefore) == string(mixedAfter) &&
			cerr1 == nil && cc1.Recovered == 2 && cc1.Rejected == 0 &&
			cerr2 == nil && cc2.Valid == 8 && cc2.Detected == 0,
		fmt.Sprintf("totals v/d/rec/rej=%d/%d/%d/%d splitOK=%v unrepaired-on-reject=%v clean re-scrub valid=%d",
			fc2.Valid, fc2.Detected, fc2.Recovered, fc2.Rejected,
			splitOK, string(mixedBefore) == string(mixedAfter), cc2.Valid))

	// --- Router contract ---
	empty := &CertStore{}
	r1, err := NewRouter(empty, &Calibration{Wins: map[string]bool{}, Details: map[string]string{}})
	if err == nil {
		d := r1.Decide("direction-score", "agent-scale")
		t.check("router: falls back with no certificate", !d.Routed, d.Reason)
	}
	withCert := &CertStore{Certificates: []Certificate{p8Cert}}
	r2, err := NewRouter(withCert, &Calibration{Wins: map[string]bool{}, Details: map[string]string{}})
	if err == nil {
		d := r2.Decide(p8Cert.Kernel, p8Cert.Workload)
		t.check("router: falls back without a local calibration win", !d.Routed, d.Reason)
	}
	r3, err := NewRouter(withCert, &Calibration{
		MachineClass: MachineClass(), Wins: map[string]bool{p8Cert.Kernel: true},
		Workloads: map[string]string{p8Cert.Kernel: p8Cert.Workload},
	})
	if err == nil {
		d := r3.Decide(p8Cert.Kernel, p8Cert.Workload)
		t.check("router: routes with certificate + local win", d.Routed, d.Reason)
	}

	// --- The service over HTTP ---
	port := freePort(t)
	svcCfg := DefaultConfig()
	svcCfg.StatusAddr = fmt.Sprintf("127.0.0.1:%d", port)
	svcCfg.ScrubIntervalSeconds = 3600
	svcCfg.AgentWeightsPath = fixture
	svcCfg.CertificatesPath = emptyCerts
	logger := log.New(io.Discard, "", 0)
	svc, err := NewService(svcCfg, "self-test", logger)
	if err != nil {
		t.check("service: constructs", false, err.Error())
	} else {
		t.check("service: constructs", true, "stores loaded, agent in model mode expected")
		ctx, cancel := context.WithCancel(context.Background())
		runErr := make(chan error, 1)
		go func() { runErr <- svc.Run(ctx) }()
		base := "http://" + svcCfg.StatusAddr
		client := &http.Client{Timeout: 3 * time.Second}

		// Wait for the listener: Run binds asynchronously in the
		// goroutine, and an immediate GET can race it (this check
		// flaked exactly once that way — the suite now waits).
		up := false
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
			if _, code, err := httpGet(client, base+"/healthz"); err == nil && code == 200 {
				up = true
				break
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.check("service: listener comes up", up, "polled /healthz until 200")

		body, code, herr := httpGet(client, base+"/healthz")
		t.check("service: /healthz answers ok", herr == nil && code == 200 && strings.TrimSpace(body) == "ok",
			fmt.Sprintf("code=%d body=%q", code, body))

		body, code, herr = httpGet(client, base+"/api/status")
		var snap snapshot
		jerr := json.Unmarshal([]byte(body), &snap)
		t.check("service: /api/status is the server snapshot", herr == nil && code == 200 && jerr == nil &&
			snap.Edition == "ZChip Auto — Server" && snap.Agent.Mode == ModeModel && snap.Certificates.Valid == 0,
			fmt.Sprintf("code=%d agent=%s certs_valid=%d", code, snap.Agent.Mode, snap.Certificates.Valid))

		body, code, herr = httpGet(client, base+"/api/metrics")
		t.check("service: /api/metrics carries the counters", herr == nil && code == 200 &&
			strings.Contains(body, "zchip_certificates_valid") && strings.Contains(body, "zchip_vault_words"),
			fmt.Sprintf("code=%d", code))

		_, code, herr = httpGet(client, base+"/api/route?workload=x")
		t.check("service: /api/route without kernel is a 400", herr == nil && code == 400, fmt.Sprintf("code=%d", code))

		body, code, herr = httpGet(client, base+"/api/route?kernel=direction-score&workload=agent-scale")
		var dec Decision
		jerr = json.Unmarshal([]byte(body), &dec)
		t.check("service: /api/route falls back on an empty store", herr == nil && code == 200 && jerr == nil && !dec.Routed,
			dec.Reason)

		resp, perr := client.Post(base+"/api/scrub", "application/json", nil)
		scrubOK := perr == nil && resp.StatusCode == 200
		if perr == nil {
			resp.Body.Close()
		}
		t.check("service: POST /api/scrub runs a cycle", scrubOK, fmt.Sprintf("err=%v", perr))

		resp, perr = client.Post(base+"/api/status", "application/json", nil)
		methodOK := perr == nil && resp.StatusCode == http.StatusMethodNotAllowed
		if perr == nil {
			resp.Body.Close()
		}
		t.check("service: read endpoints refuse POST", methodOK, fmt.Sprintf("err=%v", perr))

		cancel()
		select {
		case err := <-runErr:
			t.check("service: graceful shutdown on cancel", err == nil, fmt.Sprint(err))
		case <-time.After(5 * time.Second):
			t.check("service: graceful shutdown on cancel", false, "Run did not return within 5s")
		}
	}

	// --- Data directory resolution (the MSIX fix, mirrored from
	// the auto edition) ---
	d1, s1 := resolveDataDir("/override", bootstrapConfig{DataDir: "/cfg", Portable: true}, "/exe", "/def")
	d2, s2 := resolveDataDir("", bootstrapConfig{DataDir: "/cfg", Portable: true}, "/exe", "/def")
	d3, s3 := resolveDataDir("", bootstrapConfig{Portable: true}, "/exe", "/def")
	d4, s4 := resolveDataDir("", bootstrapConfig{}, "/exe", "/def")
	t.check("datadir: resolution order (override > config > portable > default)",
		d1 == "/override" && s1 == "override" &&
			d2 == "/cfg" && s2 == "config" &&
			d3 == filepath.Join("/exe", "data") && s3 == "portable" &&
			d4 == "/def" && s4 == "default",
		fmt.Sprintf("%s/%s, %s/%s, %s/%s, %s/%s", d1, s1, d2, s2, d3, s3, d4, s4))

	dd := defaultDataDir()
	leaf := filepath.Base(dd)
	defaultOK := leaf == "zchip-server" || leaf == "ZChipServer"
	if runtime.GOOS == "linux" || runtime.GOOS == "windows" {
		if cfgDir, cerr := os.UserConfigDir(); cerr == nil {
			defaultOK = defaultOK && filepath.Clean(dd) != filepath.Clean(filepath.Join(cfgDir, "ZChipServer"))
		}
	}
	t.check("datadir: default is the per-user data dir, not the config dir", defaultOK, dd)

	legacyDir := filepath.Join(tmp, "legacy")
	adoptDir := filepath.Join(tmp, "adopted")
	os.MkdirAll(legacyDir, 0o755)
	os.MkdirAll(adoptDir, 0o755)
	os.WriteFile(filepath.Join(legacyDir, "calibration.json"), []byte(`{"machine_class":"legacy"}`), 0o644)
	os.WriteFile(filepath.Join(legacyDir, "decisions.jsonl"), []byte("{}\n"), 0o644)
	adopted := adoptLegacyStateFrom(adoptDir, []string{legacyDir})
	copied, _ := os.ReadFile(filepath.Join(adoptDir, "calibration.json"))
	_, legacyKeptErr := os.Stat(filepath.Join(legacyDir, "calibration.json"))
	os.WriteFile(filepath.Join(adoptDir, "calibration.json"), []byte(`{"machine_class":"current"}`), 0o644)
	adopted2 := adoptLegacyStateFrom(adoptDir, []string{legacyDir})
	after, _ := os.ReadFile(filepath.Join(adoptDir, "calibration.json"))
	t.check("datadir: legacy adoption copies, preserves originals, never overwrites",
		len(adopted) == 2 && string(copied) == `{"machine_class":"legacy"}` && legacyKeptErr == nil &&
			len(adopted2) == 0 && string(after) == `{"machine_class":"current"}`,
		fmt.Sprintf("adopted=%v then %v; original kept=%v", adopted, adopted2, legacyKeptErr == nil))

	if t.failures == 0 {
		fmt.Println("self-test: all checks passed")
		return 0
	}
	fmt.Printf("self-test: %d check(s) FAILED\n", t.failures)
	return 1
}

// writeRawMind writes a ZCMIND14-shaped file with a caller-supplied
// JSON header and an empty body — the fixture for hostile headers.
func writeRawMind(path, headerJSON string) {
	out := []byte(agentMagic)
	var lb [4]byte
	n := len(headerJSON)
	lb[0], lb[1], lb[2], lb[3] = byte(n), byte(n>>8), byte(n>>16), byte(n>>24)
	out = append(out, lb[:]...)
	out = append(out, headerJSON...)
	os.WriteFile(path, out, 0o644)
}

func freePort(t *selfTest) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.check("service: probe a free port", false, err.Error())
		return 38199
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func httpGet(client *http.Client, url string) (string, int, error) {
	resp, err := client.Get(url)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return string(b), resp.StatusCode, err
}
