package main

// Self-test: proves the skeleton's own claims on this machine, and
// nothing more. Every check prints PASS or FAIL; the exit code is
// non-zero if any check fails. Never claim a run passed unless it
// did (the project's standing rule).
//
// Covered: the V14 codebook round trip and two-flip recovery against
// the codebook's minimum-distance property; the agent weights
// loader end to end (write a fixture in the shipping format, load
// it, damage it, watch recovery and rejection); the vault scrubber;
// the router contract with an empty certificate store (everything
// falls back) and with a synthetic certificate (route only with a
// local calibration win); and the data-directory discipline —
// resolution order, legacy-state adoption, and an MSIX simulation
// (the whole suite re-run from a read-only install directory with
// state landing in the data directory).

import (
	"fmt"
	"io"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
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
	fmt.Println("zchip-auto self-test (ZChip Auto, local checks)")

	// Isolate all state in a temp data directory: the router checks
	// below write a decision log, and it must not land in the
	// user's real data directory.
	stateTmp, err := os.MkdirTemp("", "zchip-auto-selftest-state-*")
	if err != nil {
		fmt.Println("self-test: cannot make temp dir:", err)
		return 1
	}
	defer os.RemoveAll(stateTmp)
	defer func() { dataDirOverride = "" }()
	dataDirOverride = stateTmp

	// Exercise the same embedded scheduler shipped in the monitor.
	var sampler cpuWindow
	t.check("CPU sampling after a failed read", sampler.observe(windowsTimes, []int64{100, 200, 20}) == -1 &&
		sampler.observe(windowsTimes, []int64{125, 260, 60}) == 75 &&
		sampler.observe(windowsTimes, nil) == -1 &&
		sampler.observe(windowsTimes, []int64{200, 350, 70}) == -1 &&
		sampler.observe(windowsTimes, []int64{260, 420, 100}) == 40,
		"a fresh baseline is required after missing device counters")
	battery := batteryReading(PowerState{BatteryPct: -1}, true, 42)
	battery = batteryReading(battery, false, 255)
	t.check("ZMath battery status", battery.OnBattery && battery.BatteryPct == 42, "a missing second percentage cannot override a discharging battery")
	t.check("ZMath CPU budget", loadPercent(29, 100) == 71 &&
		backgroundPause(false, PowerState{}, 71, 25) == PauseLoad &&
		backgroundPause(false, PowerState{}, 25, 70) == PauseNone &&
		backgroundPause(false, PowerState{}, 25, -1) == PauseUnknown,
		"wait for a valid reading and two low readings after a busy period")
	sizes := []int64{4096, 4096, 128, 0}
	cached, cacheErr := ZMathCall("scan_plan", []int64{0, 1, 60, 600, 60}, sizes)
	manual, manualErr := ZMathCall("scan_plan", []int64{1, 1, 60, 600, 60}, sizes)
	sizes[2] = 0
	missing, missingErr := ZMathCall("scan_plan", []int64{0, 1, 60, 600, 60}, sizes)
	t.check("ZMath model checks", cacheErr == nil && manualErr == nil && missingErr == nil &&
		cached == 3 && manual == 0 && missing == 0,
		"manual requests and missing recovery data bypass saved results")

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
		w := Codewords[p]
		// two random flips
		i, j := rng.Intn(14), rng.Intn(14)
		damaged := w ^ (1 << uint(i)) ^ (1 << uint(j))
		if Recover14(damaged) != p {
			recovery = false
		}
	}
	t.check("v14 two-flip recovery", recovery, "2000 random two-flip damages all recover to their payload")

	reject := true
	for trial := 0; trial < 500 && reject; trial++ {
		// Six flips can reach another codeword or dead space; the
		// property we assert is weaker and exact: a word at
		// distance >= 3 from every codeword must be rejected.
		w := uint16(rng.Intn(1 << 14))
		minDist := 15
		for _, c := range Codewords {
			d := 0
			for x := w ^ c; x != 0; x &= x - 1 {
				d++
			}
			if d < minDist {
				minDist = d
			}
		}
		if minDist >= 3 && Recover14(w) != -1 {
			reject = false
		}
		if minDist <= 2 && Recover14(w) == -1 {
			reject = false
		}
	}
	t.check("v14 recover14 distance rule", reject, "recovery succeeds exactly within distance 2")

	// --- Agent weights loader (fixture in the shipping format) ---
	tmp, err := os.MkdirTemp("", "zchip-selftest-*")
	if err != nil {
		fmt.Println("self-test: cannot make temp dir:", err)
		return 1
	}
	defer os.RemoveAll(tmp)
	fixture := filepath.Join(tmp, "zchip-mind.v14")
	ints := make([]int8, 64)
	for i := range ints {
		ints[i] = int8((i % 31) - 15)
	}
	err = WriteAgentWeights(fixture, []fixtureTensor{
		{name: "tok_embeddings.weight", shape: []int{8, 8}, scales: []float32{0.5, 0.25, 1, 2, 0.125, 4, 0.75, 1.5},
			ints: ints},
	})
	t.check("agent fixture write", err == nil, fmt.Sprint(err))
	model, status, err := LoadAgentWeights(fixture)
	t.check("agent loader verifies fixture", err == nil && model != nil && status.Mode == ModeModel,
		fmt.Sprintf("mode=%s valid=%d recovered=%d", status.Mode, status.Valid, status.Recovered))
	if model != nil {
		got := model.Ints["tok_embeddings.weight"]
		same := len(got) == len(ints)
		for i := range ints {
			if same && got[i] != ints[i] {
				same = false
			}
		}
		t.check("agent loader decodes exact integers", same, "all 64 fixture values match")
	}

	// Damage one word by one flip inside the file: must load,
	// recovered count 1.
	data, _ := os.ReadFile(fixture)
	// Flip a bit in the last byte (inside the packed word area).
	data[len(data)-1] ^= 0x01
	damagedPath := filepath.Join(tmp, "damaged.v14")
	os.WriteFile(damagedPath, data, 0o644)
	_, dstatus, _ := LoadAgentWeights(damagedPath)
	t.check("agent loader recovers one-flip damage",
		dstatus.Mode == ModeModel && dstatus.Recovered >= 1,
		fmt.Sprintf("mode=%s recovered=%d", dstatus.Mode, dstatus.Recovered))

	// Damage beyond recovery: overwrite a word with a value at
	// distance >= 3 from all codewords (found by the rule above).
	bad := uint16(0)
	for cand := uint16(0); cand < 1<<14; cand++ {
		minDist := 15
		for _, c := range Codewords {
			d := 0
			for x := cand ^ c; x != 0; x &= x - 1 {
				d++
			}
			if d < minDist {
				minDist = d
			}
		}
		if minDist >= 3 {
			bad = cand
			break
		}
	}
	// Rebuild the fixture with the bad word injected by patching the
	// packed stream: simplest is a fresh write then surgical patch
	// of the first word's bits.
	data2, _ := os.ReadFile(fixture)
	words, _ := UnpackWords(data2[len(data2)-((64*14+7)/8):], 64)
	words[0] = bad
	packed := PackWords(words)
	copy(data2[len(data2)-len(packed):], packed)
	badPath := filepath.Join(tmp, "bad.v14")
	os.WriteFile(badPath, data2, 0o644)
	_, bstatus, _ := LoadAgentWeights(badPath)
	t.check("agent loader rejects unrecoverable damage",
		bstatus.Mode == ModeRuleFallback && bstatus.Rejected >= 1,
		fmt.Sprintf("mode=%s rejected=%d reason=%q", bstatus.Mode, bstatus.Rejected, bstatus.Reason))

	// Hostile header: negative tensor dimensions (BREAK.md B5,
	// backported from the server edition's break-it pass). The
	// exact fixture from that pass: rows=-1, count=-5. Before the
	// backport, both the loader and the scrubber reached slice
	// arithmetic with negative lengths and panicked — a malformed
	// weights file could kill the app.
	evilPath := filepath.Join(tmp, "evil.v14")
	writeRawMind(evilPath, `{"format":1,"name":"evil","tensors":[{"name":"t","shape":[1],"rows":-1,"count":-5}]}`)
	estatus, lpanicked := loadNoPanic(evilPath)
	t.check("agent loader rejects negative tensor dimensions (B5)",
		!lpanicked && estatus.Mode == ModeRuleFallback && strings.Contains(estatus.Reason, "negative"),
		fmt.Sprintf("panicked=%v mode=%s reason=%q", lpanicked, estatus.Mode, estatus.Reason))
	serr, spanicked := scrubNoPanic(evilPath)
	t.check("vault scrubber rejects negative tensor dimensions (B5)",
		!spanicked && serr != nil,
		fmt.Sprintf("panicked=%v err=%v", spanicked, serr))

	// --- Vault scrubber ---
	scrubWords := []uint16{Codewords[3], Codewords[3] ^ 0x01, 0} // valid, 1-flip, zero word (invalid; 0 is never a codeword)
	c := ScrubWords(scrubWords)
	t.check("vault scrub counters", c.Valid == 1 && c.Recovered == 1,
		fmt.Sprintf("valid=%d detected=%d recovered=%d rejected=%d", c.Valid, c.Detected, c.Recovered, c.Rejected))

	// --- Stored form v2: per-role codebooks (R3) ---
	// Mixed-codebook pack round trip: rows under V14, F'-524 and
	// V14 again; every word must strictly decode under its own
	// row's assigned table.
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
	t.check("v2 mixed-codebook pack round trip", v2RT,
		"12 words across V14/F'/V14 rows strictly decode under their assigned tables")

	// Wrong-codebook rule: CodewordsFp[0] (145, weight 3) is an F'
	// codeword at distance >= 4 from every weight-7 V14 word — the
	// precondition is verified against the tables here. In an F'
	// row it is valid; in a V14 row it is detected and rejected,
	// never valid. And a one-flip F' word recovers to its F'
	// codeword in an F' row, while under V14 it is not valid and
	// never becomes the F' word.
	fpOnly := CodewordsFp[0]
	pre := ValidFp(fpOnly) && !Valid14(fpOnly) && Recover14(fpOnly) == -1
	pair := []uint16{fpOnly, fpOnly}
	cw := ScrubWordsAssigned(pair, []uint8{CodebookV14, CodebookFp})
	dmg := CodewordsFp[5] ^ 0x01
	dmgFp := []uint16{dmg}
	crFp := ScrubWordsAssigned(dmgFp, []uint8{CodebookFp})
	dmgV := []uint16{dmg}
	crV := ScrubWordsAssigned(dmgV, []uint8{CodebookV14})
	t.check("v2 wrong-codebook word invalid for its row",
		pre && cw.Valid == 1 && cw.Detected == 1 && cw.Recovered == 0 && cw.Rejected == 1 &&
			cw.ByCodebook[CodebookV14].Rejected == 1 && cw.ByCodebook[CodebookFp].Valid == 1 &&
			pair[0] == fpOnly && pair[1] == fpOnly &&
			crFp.Recovered == 1 && dmgFp[0] == CodewordsFp[5] &&
			crV.Valid == 0 && crV.Detected == 1 && dmgV[0] != CodewordsFp[5],
		fmt.Sprintf("pre=%v pair v/d/rec/rej=%d/%d/%d/%d fp-rec=%d v14-on-fp-word det=%d",
			pre, cw.Valid, cw.Detected, cw.Recovered, cw.Rejected,
			crFp.Recovered, crV.Detected))

	// Scrub counters on a mixed file, split by assigned codebook.
	// Row 0 (V14): valid, one-flip (recovers), valid, and fpOnly —
	// rejected under V14, so the file must NOT be rewritten. Row 1
	// (F'): fpOnly again (valid here), valid, one-flip (recovers),
	// valid. A second file with only recoverable damage IS
	// rewritten, and a re-scrub then finds every word valid.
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
	t.check("v2 scrub counters split on a mixed file",
		ferr == nil && fc2.Valid == 5 && fc2.Detected == 3 && fc2.Recovered == 2 && fc2.Rejected == 1 &&
			splitOK && string(mixedBefore) == string(mixedAfter) &&
			cerr1 == nil && cc1.Recovered == 2 && cc1.Rejected == 0 &&
			cerr2 == nil && cc2.Valid == 8 && cc2.Detected == 0,
		fmt.Sprintf("totals v/d/rec/rej=%d/%d/%d/%d splitOK=%v unrepaired-on-reject=%v clean re-scrub valid=%d",
			fc2.Valid, fc2.Detected, fc2.Recovered, fc2.Rejected,
			splitOK, string(mixedBefore) == string(mixedAfter), cc2.Valid))

	// --- Certificate validation (B4a backport) ---
	// The exact fixture from the server edition's break-it pass:
	// a stated ratio of 9.99 against medians (kernel 1.37 ms,
	// control 1.98 ms) that imply 1.45. Before the backport,
	// Valid() checked ratio > 1 only and this certificate would
	// have authorised routes.
	inflated := Certificate{Kernel: "direction-score", MachineClass: MachineClass(),
		KernelMedianMs: 1.37, ControlMedianMs: 1.98, Ratio: 9.99,
		Control: "NumPy", Machine: "x", Date: "2026-12-25", ProtocolItem: "P8"}
	t.check("certificate ratio contradicting its medians is invalid (B4a)",
		!inflated.Valid(),
		fmt.Sprintf("stated %.2f vs implied %.3f", inflated.Ratio, inflated.ControlMedianMs/inflated.KernelMedianMs))
	consistent := inflated
	consistent.Ratio = 1.45
	t.check("certificate with a consistent ratio still validates (B4a)",
		consistent.Valid(),
		fmt.Sprintf("stated %.2f vs implied %.3f", consistent.Ratio, consistent.ControlMedianMs/consistent.KernelMedianMs))

	// --- Router contract ---
	empty := &CertStore{}
	r, err := NewRouter(empty, &Calibration{Wins: map[string]bool{}, Details: map[string]string{}})
	if err == nil {
		d := r.Decide("zdot", "matvec 1024x3072")
		t.check("router falls back with no certificate", !d.Routed, d.Reason)
	}
	withCert := &CertStore{Certificates: []Certificate{{
		Kernel: "zdot", Workload: "matvec", MachineClass: MachineClass(),
		KernelMedianMs: 1.0, ControlMedianMs: 2.0, Control: "naive", Ratio: 2.0,
		Machine: "self-test", Date: "2026-12-25", ProtocolItem: "SELFTEST",
	}}}
	r2, err := NewRouter(withCert, &Calibration{Wins: map[string]bool{}, Details: map[string]string{}})
	if err == nil {
		d := r2.Decide("zdot", "matvec")
		t.check("router falls back without local calibration win", !d.Routed, d.Reason)
	}
	r3, err := NewRouter(withCert, &Calibration{
		MachineClass: MachineClass(), Wins: map[string]bool{"zdot": true},
		Workloads: map[string]string{"zdot": "matvec"},
	})
	if err == nil {
		d := r3.Decide("zdot", "matvec")
		t.check("router routes with certificate + local win", d.Routed, d.Reason)
	}

	// --- Data directory resolution (the MSIX fix) ---
	// The install directory of a Store package is read-only, so no
	// state may ever resolve beside the executable by default. The
	// order is: explicit override, bootstrap config data_dir,
	// portable opt-in, per-user default.
	d1, s1 := resolveDataDir("/override", bootstrapConfig{DataDir: "/cfg", Portable: true}, "/exe", "/def")
	d2, s2 := resolveDataDir("", bootstrapConfig{DataDir: "/cfg", Portable: true}, "/exe", "/def")
	d3, s3 := resolveDataDir("", bootstrapConfig{Portable: true}, "/exe", "/def")
	d4, s4 := resolveDataDir("", bootstrapConfig{}, "/exe", "/def")
	t.check("data dir resolution order (override > config > portable > default)",
		d1 == "/override" && s1 == "override" &&
			d2 == "/cfg" && s2 == "config" &&
			d3 == filepath.Join("/exe", "data") && s3 == "portable" &&
			d4 == "/def" && s4 == "default",
		fmt.Sprintf("%s/%s, %s/%s, %s/%s, %s/%s", d1, s1, d2, s2, d3, s3, d4, s4))

	dd := defaultDataDir()
	leaf := filepath.Base(dd)
	defaultOK := leaf == "zchip" || leaf == "ZChip"
	if runtime.GOOS == "linux" || runtime.GOOS == "windows" {
		// The pre-fix default was the OS *config* dir; the data
		// directory must not silently be that same place.
		if cfgDir, cerr := os.UserConfigDir(); cerr == nil {
			defaultOK = defaultOK && filepath.Clean(dd) != filepath.Clean(filepath.Join(cfgDir, "ZChip"))
		}
	}
	t.check("default data dir is the per-user data dir, not the config dir", defaultOK, dd)

	// --- Legacy state adoption ---
	legacyDir := filepath.Join(tmp, "legacy")
	adoptDir := filepath.Join(tmp, "adopted")
	os.MkdirAll(legacyDir, 0o755)
	os.MkdirAll(adoptDir, 0o755)
	os.WriteFile(filepath.Join(legacyDir, "state.json"), []byte(`{"off":true}`), 0o644)
	os.WriteFile(filepath.Join(legacyDir, "calibration.json"), []byte(`{"machine_class":"legacy"}`), 0o644)
	adopted := adoptLegacyStateFrom(adoptDir, []string{legacyDir})
	copied, _ := os.ReadFile(filepath.Join(adoptDir, "state.json"))
	_, legacyKeptErr := os.Stat(filepath.Join(legacyDir, "state.json"))
	// Simulate the user changing state after adoption; a second
	// adoption pass must neither re-copy nor overwrite it.
	os.WriteFile(filepath.Join(adoptDir, "state.json"), []byte(`{"off":false}`), 0o644)
	adopted2 := adoptLegacyStateFrom(adoptDir, []string{legacyDir})
	after, _ := os.ReadFile(filepath.Join(adoptDir, "state.json"))
	t.check("legacy state adoption copies, preserves originals, never overwrites",
		len(adopted) == 2 && string(copied) == `{"off":true}` && legacyKeptErr == nil &&
			len(adopted2) == 0 && string(after) == `{"off":false}`,
		fmt.Sprintf("adopted=%v then %v; original kept=%v", adopted, adopted2, legacyKeptErr == nil))

	// --- MSIX simulation: read-only install directory ---
	// Skipped in the inner run (the child this check spawns) to
	// avoid recursion; the outer run's check covers it.
	if os.Getenv("ZCHIP_SELFTEST_INNER") != "1" {
		ok, detail := msixSim()
		t.check("msix simulation: read-only install dir, state in the data dir", ok, detail)
	}

	checkRecovery(t, stateTmp)
	if t.failures == 0 {
		fmt.Println("self-test: all checks passed")
		return 0
	}
	fmt.Printf("self-test: %d check(s) FAILED\n", t.failures)
	return 1
}

// writeRawMind writes a ZCMIND14-shaped file with a caller-supplied
// JSON header and an empty body — the fixture for hostile headers.
// (Same helper as the server edition's suite; the editions' test
// fixtures must not diverge either.)
func writeRawMind(path, headerJSON string) {
	out := []byte(agentMagic)
	var lb [4]byte
	n := len(headerJSON)
	lb[0], lb[1], lb[2], lb[3] = byte(n), byte(n>>8), byte(n>>16), byte(n>>24)
	out = append(out, lb[:]...)
	out = append(out, headerJSON...)
	os.WriteFile(path, out, 0o644)
}

// loadNoPanic calls LoadAgentWeights, converting a panic into a
// boolean so a header-validation regression reports as a FAIL
// instead of killing the suite (BREAK.md B5).
func loadNoPanic(path string) (status AgentStatus, panicked bool) {
	defer func() {
		if recover() != nil {
			panicked = true
		}
	}()
	_, status, _ = LoadAgentWeights(path)
	return status, false
}

// msixSim simulates the Microsoft Store condition: the running
// executable is copied into an install directory that is then made
// read-only, ZCHIP_DATA_DIR points at a separate data directory,
// and the copy is driven through every state-writing command —
// off, route (decision log), bench (calibration), on, and the
// full self-test. All of it must succeed, every state file must
// land in the data directory, and nothing may appear in the
// install directory.
func msixSim() (bool, string) {
	exe, err := os.Executable()
	if err != nil {
		return false, err.Error()
	}
	root, err := os.MkdirTemp("", "zchip-msix-sim-*")
	if err != nil {
		return false, err.Error()
	}
	install := filepath.Join(root, "install")
	data := filepath.Join(root, "data")
	defer func() {
		os.Chmod(install, 0o755)
		os.RemoveAll(root)
	}()
	if err := os.MkdirAll(install, 0o755); err != nil {
		return false, err.Error()
	}
	if err := os.MkdirAll(data, 0o755); err != nil {
		return false, err.Error()
	}
	name := "zchip-auto"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin := filepath.Join(install, name)
	if err := copyFile(exe, bin); err != nil {
		return false, "copying executable: " + err.Error()
	}
	if err := os.Chmod(bin, 0o555); err != nil {
		return false, err.Error()
	}
	if err := os.Chmod(install, 0o555); err != nil {
		return false, err.Error()
	}
	env := append(os.Environ(), "ZCHIP_DATA_DIR="+data, "ZCHIP_SELFTEST_INNER=1")
	run := func(args ...string) (string, error) {
		cmd := exec.Command(bin, args...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	for _, step := range [][]string{
		{"off"}, {"route", "zdot", "matvec 1024x3072"}, {"bench"}, {"on"}, {"self-test"},
	} {
		out, err := run(step...)
		if err != nil {
			return false, fmt.Sprintf("%s failed: %v — %s", strings.Join(step, " "), err, tailOf(out))
		}
	}
	for _, f := range []string{"state.json", "decisions.jsonl", "calibration.json"} {
		if _, err := os.Stat(filepath.Join(data, f)); err != nil {
			return false, f + " missing from the data directory"
		}
	}
	st, err := os.ReadFile(filepath.Join(data, "state.json"))
	if err != nil || !strings.Contains(string(st), `"off":false`) {
		return false, "state.json does not record the final on flip: " + string(st)
	}
	entries, err := os.ReadDir(install)
	if err != nil {
		return false, err.Error()
	}
	for _, e := range entries {
		if e.Name() != name {
			return false, "unexpected file in the read-only install dir: " + e.Name()
		}
	}
	return true, "off/route/bench/on/self-test all ran with the install dir read-only; " +
		"state.json, decisions.jsonl and calibration.json are in the data directory"
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// tailOf returns the last 300 bytes of s, for failure details
// that quote a child process without flooding the suite output.
func tailOf(s string) string {
	if len(s) > 300 {
		return "…" + s[len(s)-300:]
	}
	return s
}

// scrubNoPanic is loadNoPanic for the vault scrubber.
func scrubNoPanic(path string) (err error, panicked bool) {
	defer func() {
		if recover() != nil {
			panicked = true
		}
	}()
	_, err = ScrubAgentWeights(path)
	return err, false
}
