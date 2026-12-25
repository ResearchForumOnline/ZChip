package main

// Break-it pass: adversarial checks against the server build.
//
// Each check states the expected behaviour, runs the attack, and
// prints what actually happened: HELD (the design absorbed it),
// FIXED (it broke and this build carries the fix — the check is
// the regression test), or BROKE (it still breaks; the failure is
// printed, not hidden, and logged in BREAK.md). The write-up of
// every check, including the ones run by hand against the live
// binary (port collision, SIGTERM), is BREAK.md beside this code.
//
// Run: zchip-server break-test

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type breakTest struct {
	held, fixed, broke int
}

func (b *breakTest) result(id, name, verdict, observed string) {
	switch verdict {
	case "HELD":
		b.held++
	case "FIXED":
		b.fixed++
	default:
		b.broke++
	}
	fmt.Printf("[%s] %s %s — %s\n", verdict, id, name, observed)
}

// panics runs f and reports whether it panicked.
func panics(f func()) (panicked bool, what any) {
	defer func() {
		if r := recover(); r != nil {
			panicked, what = true, r
		}
	}()
	f()
	return false, nil
}

func runBreakTest() int {
	b := &breakTest{}
	fmt.Println("zchip-server break-it pass (adversarial; failures print)")

	tmp, err := os.MkdirTemp("", "zchip-server-break-*")
	if err != nil {
		fmt.Println("break-test: cannot make temp dir:", err)
		return 1
	}
	defer os.RemoveAll(tmp)
	defer func() { dataDirOverride = "" }()
	dataDirOverride = tmp

	// A known-good fixture to corrupt in various ways.
	good := filepath.Join(tmp, "good.v14")
	ints := make([]int8, 64)
	for i := range ints {
		ints[i] = int8((i % 31) - 15)
	}
	if err := WriteAgentWeights(good, []fixtureTensor{
		{name: "w", shape: []int{8, 8}, scales: []float32{0.5, 0.25, 1, 2, 0.125, 4, 0.75, 1.5}, ints: ints},
	}); err != nil {
		fmt.Println("break-test: fixture write failed:", err)
		return 1
	}
	goodData, _ := os.ReadFile(good)

	// B1 — corrupt agent file: valid magic, garbage after it.
	p := filepath.Join(tmp, "b1.v14")
	garbage := append([]byte(agentMagic), []byte{0xFF, 0xFF, 0xFF, 0x7F}...)
	garbage = append(garbage, []byte("this is not json at all")...)
	os.WriteFile(p, garbage, 0o644)
	panicked, _ := panics(func() { LoadAgentWeights(p) })
	_, st, _ := LoadAgentWeights(p)
	if panicked {
		b.result("B1", "corrupt agent file (magic + garbage)", "BROKE", "loader panicked")
	} else {
		b.result("B1", "corrupt agent file (magic + garbage)", "HELD",
			"rule fallback, no panic; reason: "+st.Reason)
	}

	// B2 — truncated agent file: half length, and cut inside the
	// header.
	for _, cut := range []struct {
		name string
		n    int
	}{
		{"half the file", len(goodData) / 2},
		{"inside the header", 16},
		{"magic only", 8},
	} {
		p := filepath.Join(tmp, "b2.v14")
		os.WriteFile(p, goodData[:cut.n], 0o644)
		panicked, _ := panics(func() { LoadAgentWeights(p) })
		_, st, _ := LoadAgentWeights(p)
		if panicked {
			b.result("B2", "truncated agent file ("+cut.name+")", "BROKE", "loader panicked")
		} else {
			b.result("B2", "truncated agent file ("+cut.name+")", "HELD",
				"clean rejection; reason: "+st.Reason)
		}
	}

	// B3 — malformed certificates.json at startup: the service
	// must refuse to start with a named error. A corrupt cert file
	// silently becoming "no certificates" would hide an operator
	// (or attacker) error behind normal-looking behaviour.
	badCerts := filepath.Join(tmp, "certs-bad.json")
	os.WriteFile(badCerts, []byte(`{"certificates": [{"kernel": "zdot",`), 0o644)
	cfg := DefaultConfig()
	cfg.CertificatesPath = badCerts
	_, serr := NewService(cfg, "break-test", log.New(io.Discard, "", 0))
	if serr != nil && strings.Contains(serr.Error(), "certificates") {
		b.result("B3", "malformed certificates.json at startup", "HELD",
			"service refuses to start: "+serr.Error())
	} else {
		b.result("B3", "malformed certificates.json at startup", "BROKE",
			fmt.Sprintf("err=%v", serr))
	}

	// B4 — certificates claiming what was never certified:
	// (a) ratio inflated past its own medians; (b) a win claimed
	// for a kernel no protocol measured, with self-consistent
	// numbers — stopped by the second lock, local calibration;
	// (c) ratio <= 1 dressed as a certificate.
	inflated := Certificate{Kernel: "direction-score", MachineClass: MachineClass(),
		KernelMedianMs: 1.37, ControlMedianMs: 1.98, Ratio: 9.99,
		Control: "NumPy", Machine: "x", Date: "2026-12-25", ProtocolItem: "P8"}
	if inflated.Valid() {
		b.result("B4a", "certificate ratio contradicts its own medians", "BROKE",
			"inflated certificate validates")
	} else {
		b.result("B4a", "certificate ratio contradicts its own medians", "FIXED",
			"Valid() cross-checks ratio against medians (server edition); auto edition lacks it — backport logged")
	}
	teleport := Certificate{Kernel: "teleport", MachineClass: MachineClass(),
		KernelMedianMs: 1.0, ControlMedianMs: 5.0, Ratio: 5.0,
		Control: "walking", Machine: "x", Date: "2026-12-25", ProtocolItem: "FORGED"}
	store := &CertStore{Certificates: []Certificate{teleport}}
	r, rerr := NewRouter(store, &Calibration{Wins: map[string]bool{}, Details: map[string]string{}})
	d := Decision{}
	if rerr == nil {
		d = r.Decide("teleport", "anywhere")
	}
	if rerr == nil && !d.Routed {
		b.result("B4b", "uncertified kernel with self-consistent forged cert", "HELD",
			"falls back without a local calibration win: "+d.Reason+
				" (the cert file is operator-supplied; calibration is the second lock)")
	} else {
		b.result("B4b", "uncertified kernel with self-consistent forged cert", "BROKE",
			fmt.Sprintf("routed=%v err=%v", d.Routed, rerr))
	}
	loser := Certificate{Kernel: "zdot", MachineClass: MachineClass(),
		KernelMedianMs: 2.0, ControlMedianMs: 1.8, Ratio: 0.9,
		Control: "NumPy", Machine: "x", Date: "2026-12-25", ProtocolItem: "P8"}
	if loser.Valid() {
		b.result("B4c", "certificate recording a loss", "BROKE", "a losing certificate validates")
	} else {
		b.result("B4c", "certificate recording a loss", "HELD", "ratio <= 1 never validates")
	}

	// B5 — hostile tensor dimensions in the agent header. The
	// pre-fix loader reached slice expressions with negative
	// lengths (body[off:off-7], make([]float32, -1)) and panicked:
	// a malformed weights file could kill the always-on service.
	// Found by inspection in this pass; the fix (validateMindHeader)
	// is in this build and this check is its regression test.
	evil := filepath.Join(tmp, "evil.v14")
	writeRawMind(evil, `{"format":1,"name":"evil","tensors":[{"name":"t","shape":[1],"rows":-1,"count":-5}]}`)
	panicked, what := panics(func() { LoadAgentWeights(evil) })
	_, st, _ = LoadAgentWeights(evil)
	_, serr2 := ScrubAgentWeights(evil)
	if panicked {
		b.result("B5", "negative rows/count in agent header", "BROKE", fmt.Sprintf("panic: %v", what))
	} else if st.Mode == ModeRuleFallback && serr2 != nil {
		b.result("B5", "negative rows/count in agent header", "FIXED",
			"loader and scrubber reject cleanly: "+st.Reason)
	} else {
		b.result("B5", "negative rows/count in agent header", "BROKE",
			fmt.Sprintf("mode=%s scrubErr=%v", st.Mode, serr2))
	}
	// Absurd declared totals (2^31 words) — rejected by the same
	// validation before any allocation is sized by the header.
	huge := filepath.Join(tmp, "huge.v14")
	writeRawMind(huge, `{"format":1,"name":"huge","tensors":[{"name":"t","shape":[1],"rows":1,"count":2147483647}]}`)
	panicked, _ = panics(func() { LoadAgentWeights(huge) })
	_, st, _ = LoadAgentWeights(huge)
	if panicked || st.Mode != ModeRuleFallback {
		b.result("B5b", "header declaring 2^31-1 words", "BROKE",
			fmt.Sprintf("panicked=%v mode=%s", panicked, st.Mode))
	} else {
		b.result("B5b", "header declaring 2^31-1 words", "HELD",
			"rejected before allocation: "+st.Reason)
	}

	// B6 — config with missing fields starts on defaults.
	// (Covered in depth by the self-test; here the adversarial
	// form: an empty file and a whitespace-only file. The first
	// run of this pass BROKE on both — json.Unmarshal called an
	// empty file "unexpected end of JSON input" and startup
	// failed. Fixed in LoadConfig: empty/whitespace content is
	// "no settings". This check is the regression test.)
	for _, content := range []string{"", "  \n", "{}"} {
		p := filepath.Join(tmp, "cfg.json")
		os.WriteFile(p, []byte(content), 0o644)
		c, _, err := LoadConfig(p)
		if err == nil && c.StatusAddr == DefaultConfig().StatusAddr {
			b.result("B6", fmt.Sprintf("config file %q", content), "FIXED", "defaults apply (empty file fixed in this pass)")
		} else {
			b.result("B6", fmt.Sprintf("config file %q", content), "BROKE", fmt.Sprintf("err=%v", err))
		}
	}

	// B7 — config with wrong-typed fields: named parse error,
	// never a silent default.
	p = filepath.Join(tmp, "cfg-bad.json")
	os.WriteFile(p, []byte(`{"scrub_interval_seconds": "every so often"}`), 0o644)
	_, _, err = LoadConfig(p)
	if err != nil && strings.Contains(err.Error(), "cfg-bad.json") {
		b.result("B7", "config with wrong-typed field", "HELD", "named parse error: "+err.Error())
	} else {
		b.result("B7", "config with wrong-typed field", "BROKE", fmt.Sprintf("err=%v", err))
	}

	// B8 — port already in use: a second bind fails cleanly and
	// the first listener is unaffected.
	ln, lerr := net.Listen("tcp", "127.0.0.1:0")
	if lerr != nil {
		b.result("B8", "status port already in use", "BROKE", "cannot set up: "+lerr.Error())
	} else {
		addr := ln.Addr().String()
		cfg2 := DefaultConfig()
		cfg2.StatusAddr = addr
		cfg2.CertificatesPath = filepath.Join(tmp, "no-certs.json")
		svc2, serr := NewService(cfg2, "break-test", log.New(io.Discard, "", 0))
		if serr != nil {
			b.result("B8", "status port already in use", "BROKE", "construction failed first: "+serr.Error())
		} else {
			runDone := make(chan error, 1)
			go func() { runDone <- svc2.Run(context.Background()) }()
			select {
			case rerr := <-runDone:
				if rerr != nil && strings.Contains(rerr.Error(), "binding status endpoint") {
					b.result("B8", "status port already in use", "HELD",
						"clean bind error, no panic: "+rerr.Error())
				} else {
					b.result("B8", "status port already in use", "BROKE", fmt.Sprintf("run err=%v", rerr))
				}
			case <-time.After(3 * time.Second):
				b.result("B8", "status port already in use", "BROKE", "Run did not fail on a taken port")
			}
		}
		ln.Close()
	}

	// B9 — half-written certificates.json (an update interrupted
	// mid-copy): parse error at load, same family as B3 but the
	// realistic cause.
	half := filepath.Join(tmp, "certs-half.json")
	os.WriteFile(half, []byte(`{"certificates": [{"kernel":"funnel-decode","workload":"full`), 0o644)
	_, herr := LoadCertStore(Config{CertificatesPath: half})
	if herr != nil {
		b.result("B9", "half-written certificates.json", "HELD", "parse error at load: "+herr.Error())
	} else {
		b.result("B9", "half-written certificates.json", "BROKE", "truncated file loaded as a store")
	}

	// B10 — agent weights path is a directory.
	dirPath := filepath.Join(tmp, "a-directory")
	os.Mkdir(dirPath, 0o755)
	panicked, _ = panics(func() { LoadAgentWeights(dirPath) })
	_, st, _ = LoadAgentWeights(dirPath)
	if panicked {
		b.result("B10", "agent weights path is a directory", "BROKE", "loader panicked")
	} else {
		b.result("B10", "agent weights path is a directory", "HELD",
			"rule fallback; reason: "+st.Reason)
	}

	// B11 — oversized routing query against the live endpoint
	// surface (the Decide path): a 64 KiB workload string is
	// answered, logged, and does not wedge the router.
	bigWorkload := strings.Repeat("x", 64*1024)
	panicked, _ = panics(func() {
		r2, _ := NewRouter(&CertStore{}, &Calibration{Wins: map[string]bool{}, Details: map[string]string{}})
		r2.Decide("zdot", bigWorkload)
	})
	if panicked {
		b.result("B11", "64 KiB workload string offered to the router", "BROKE", "router panicked")
	} else {
		b.result("B11", "64 KiB workload string offered to the router", "HELD",
			"answered with fallback; note: the decision log records the string in full — log growth is operator-visible, logged in BREAK.md")
	}

	// B12 — a revoked certificate is dead: not counted, not routed.
	revoked := Certificate{Kernel: "zdot", MachineClass: MachineClass(),
		KernelMedianMs: 1.0, ControlMedianMs: 2.0, Ratio: 2.0,
		Control: "naive", Machine: "x", Date: "2026-12-25", ProtocolItem: "P8", Revoked: true}
	store = &CertStore{Certificates: []Certificate{revoked}}
	r3, _ := NewRouter(store, &Calibration{Wins: map[string]bool{"zdot": true}, Details: map[string]string{}})
	d = r3.Decide("zdot", "matvec")
	if store.Count() == 0 && !d.Routed {
		b.result("B12", "revoked certificate", "HELD", "not counted, not routed even with a calibration win")
	} else {
		b.result("B12", "revoked certificate", "BROKE",
			fmt.Sprintf("count=%d routed=%v", store.Count(), d.Routed))
	}

	fmt.Printf("break-it: %d held, %d fixed, %d broke\n", b.held, b.fixed, b.broke)
	if b.broke > 0 {
		return 1
	}
	return 0
}
