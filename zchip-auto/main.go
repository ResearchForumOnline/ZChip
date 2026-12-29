package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"zchip-code/modelauto"
)

func usage(out io.Writer) {
	fmt.Fprintf(out, `ZChip %s (Auto)

Usage:
  zchip-auto archive [options] [FILE ...]
                            Windows x64. Create a verified ZIP per file.
                            No files opens the local archive window.
                            Automatic 2/4/6, with fixed caps 2 or 4.
  zchip-auto talk-models [--json]
                            Compare local model sizes in the Windows
                            TALKTOAI_CODE_HOME profile. Read-only.
  zchip-auto model FILE.gguf
                            Check or protect a Fit 3 or Muse Q download.
                            On Windows you can also drop a model onto
                            this executable. Repairs create a new copy.
  zchip-auto run            Start the background service (default).
                            Auto-starts at login when registered,
                            closes to the tray on Windows, serves a
                            local status page, uploads nothing.
  zchip-auto status         Show switch state; if the service is
                            running, show its live status as JSON.
  zchip-auto off | on       Flip the global off switch. Off stops
                            routing and background work immediately;
                            the vault stays readable.
  zchip-auto ask "question" Ask the running local guide about ZChip.
  zchip-auto bench          Run the before/after benchmark on this
                            machine and record it as local
                            calibration (median of 11 after warm-up).
  zchip-auto route K W      Ask the router about kernel K, workload
                            W: prints the decision and its reason.
  zchip-auto vault scrub F N
                            Validate/repair a packed V14 word stream
                            file F holding N words; prints the
                            detected / recovered / rejected counters.
  zchip-auto autostart enable|disable|status
                            Manage per-user auto-start registration.
  zchip-auto vault scan FILE WORDS
                            Read-only packed V14 scan. Exit 0 clean,
                            3 recoverable, 1 rejected or read error.
  zchip-auto self-test      Run the built-in checks (codebook,
                            agent loader, vault, router contract).
  zchip-auto version        Print the version.
  zchip-auto --help         This text.

Configuration is optional: every setting has a default. An optional
config.json in the data directory may set status_addr,
agent_weights_path, certificates_path and scrub_interval_seconds.
The dashboard accepts only a loopback address and port, such as
127.0.0.1:38114 or [::1]:38114. localhost maps to 127.0.0.1.

Data directory (state, calibration, decision log, config): the
ZCHIP_DATA_DIR environment variable wins; else a config.json beside
the executable may set data_dir or portable (data in ./data beside
the executable — explicit opt-in only); else the per-user data
directory (%%LOCALAPPDATA%%\ZChip on Windows, $XDG_DATA_HOME/zchip or
~/.local/share/zchip on Linux). The install directory itself is
never written to, so read-only (MSIX) installs work.
`, AppVersion)
}

func main() {
	args := os.Args[1:]
	cmd := "run"
	if len(args) > 0 {
		cmd = args[0]
		args = args[1:]
	}
	drop := len(args) == 0 && strings.EqualFold(filepath.Ext(cmd), ".gguf")
	if drop || cmd == "model" {
		if drop {
			args = []string{cmd}
		}
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		result := modelauto.Run(ctx, args, os.Stdout, os.Stderr, false)
		cancel()
		if drop {
			showModelResult(result.Message, result.Code == 1 || result.Code == 2)
		}
		os.Exit(result.Code)
	}
	if hasArchive && filepath.IsAbs(cmd) {
		os.Exit(cmdArchiveDesktop(os.Args[1:]))
	}
	switch cmd {
	case "archive":
		os.Exit(cmdArchive(args))
	case "talk-models":
		os.Exit(cmdTalkModels(context.Background(), args, os.Stdout, os.Stderr))
	case "run":
		open := len(os.Args) == 1 && runtime.GOOS == "windows"
		if runtime.GOOS == "windows" {
			detachOwnConsole()
		}
		os.Exit(cmdRun(open))
	case "version", "--version":
		fmt.Printf("zchip-auto %s\n", AppVersion)
	case "--help", "-h", "help":
		usage(os.Stdout)
	case "self-test":
		os.Exit(runSelfTest())
	case "ask":
		os.Exit(cmdAsk(args))
	case "bench":
		os.Exit(cmdBench())
	case "off":
		if err := writeOff(true); err != nil {
			fatal(err)
		}
		fmt.Println("ZChip is off: routing and background work stopped; the vault stays readable.")
	case "on":
		if err := writeOff(false); err != nil {
			fatal(err)
		}
		fmt.Println("ZChip is on.")
	case "status":
		os.Exit(cmdStatus())
	case "route":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage: zchip-auto route KERNEL WORKLOAD")
			os.Exit(2)
		}
		os.Exit(cmdRoute(args[0], args[1]))
	case "vault":
		if len(args) > 0 && args[0] == "scan" {
			os.Exit(cmdScan(args[1:]))
		}
		if len(args) == 3 && args[0] == "scrub" {
			n, err := strconv.Atoi(args[2])
			if err != nil {
				fatal(err)
			}
			c, err := ScrubPackedFile(args[1], n)
			if err != nil {
				fatal(err)
			}
			fmt.Printf("scrubbed %s: valid=%d detected=%d recovered=%d rejected=%d\n",
				args[1], c.Valid, c.Detected, c.Recovered, c.Rejected)
			if c.Rejected > 0 {
				os.Exit(1)
			}
			return
		}
		fmt.Fprintln(os.Stderr, "usage: zchip-auto vault scrub FILE WORDS")
		os.Exit(2)
	case "autostart":
		if len(args) != 1 {
			fmt.Fprintln(os.Stderr, "usage: zchip-auto autostart enable|disable|status")
			os.Exit(2)
		}
		switch args[0] {
		case "enable":
			msg, err := autostartEnable()
			if err != nil {
				fatal(err)
			}
			fmt.Println(msg)
		case "disable":
			msg, err := autostartDisable()
			if err != nil {
				fatal(err)
			}
			fmt.Println(msg)
		case "status":
			ok, detail := autostartStatus()
			fmt.Printf("autostart registered: %v (%s)\n", ok, detail)
		default:
			fmt.Fprintln(os.Stderr, "usage: zchip-auto autostart enable|disable|status")
			os.Exit(2)
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", cmd)
		usage(os.Stderr)
		os.Exit(2)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "zchip-auto:", err)
	os.Exit(1)
}

func cmdRun(open bool) int {
	cfg, _, err := LoadConfig()
	if err != nil {
		fatal(err)
	}
	svc, ln, err := prepareMonitor(cfg, open)
	if err == errMonitorRunning {
		openStatusPage("http://" + cfg.StatusAddr + "/")
		return 0
	}
	if err != nil {
		fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := svc.runOn(ctx, ln); err != nil {
		fatal(err)
	}
	return 0
}

func cmdBench() int {
	var updates Health
	results, err := runBenchmarks(&updates)
	for _, note := range updates.Notes {
		fmt.Fprintln(os.Stderr, note.Text)
	}
	if err != nil {
		fatal(err)
	}
	for _, r := range results {
		fmt.Printf("%-12s zchip %9.3f ms | %s %9.3f ms | win=%v\n  %s\n",
			r.Workload, r.ZChipMs, r.Control, r.ControlMs, r.Win, r.Detail)
	}
	fmt.Println("recorded to calibration.json; routes still require a certificate and a matching local win")
	return 0
}

func cmdStatus() int {
	cfg, _, err := LoadConfig()
	if err != nil {
		fatal(err)
	}
	off, err := loadOff()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Switch unreadable, paused until a new choice is saved:", err)
	}
	fmt.Printf("off switch: %v\n", off)
	// Even if something else occupies the configured port, never follow
	// redirects or send the local request to an environment proxy.
	client := &http.Client{
		Timeout:       2 * time.Second,
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Get("http://" + cfg.StatusAddr + "/api/status")
	if err != nil {
		certs, cerr := LoadCertStore(cfg)
		if cerr == nil {
			fmt.Printf("service: not running (valid certificates available: %d)\n", certs.Count())
		} else {
			fmt.Println("service: not running")
		}
		return 0
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "Unexpected dashboard response:", resp.Status)
		return 1
	}
	if !matchesProfile(resp) {
		fmt.Fprintln(os.Stderr, "The monitor on this port does not match this data directory. Check the running version and status address.")
		return 1
	}
	io.Copy(os.Stdout, resp.Body)
	fmt.Println()
	return 0
}

func cmdRoute(kernel, workload string) int {
	cfg, _, err := LoadConfig()
	if err != nil {
		fatal(err)
	}
	// The inner MSIX simulation must never contact the live desktop.
	if os.Getenv("ZCHIP_SELFTEST_INNER") != "1" && existingMonitor(cfg.StatusAddr) {
		var d Decision
		if !localQuery(cfg.StatusAddr, "route", map[string]string{"kernel": kernel, "workload": workload}, &d) || d.Kernel != kernel || d.Workload != workload {
			fmt.Fprintln(os.Stderr, "Could not confirm the route. Use the default path.")
			return 1
		}
		fmt.Printf("routed=%v — %s\n", d.Routed, d.Reason)
		return 0
	}
	certs, err := LoadCertStore(cfg)
	if err != nil {
		fatal(err)
	}
	cal, err := LoadCalibration()
	if err != nil {
		fatal(err)
	}
	r, err := NewRouter(certs, cal)
	if err != nil {
		fatal(err)
	}
	d := r.Decide(kernel, workload)
	fmt.Printf("routed=%v — %s\n", d.Routed, d.Reason)
	return 0
}
