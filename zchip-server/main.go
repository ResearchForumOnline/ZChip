// ZChip Auto — Server edition.
//
// The headless, always-on member of the ZChip Auto family: same
// engine contract as the tray edition (certificates or it does not
// route; V14 vault; the embedded agent verified before use), shaped
// for a model-serving host — config by file, a scrub scheduler, the
// router and agent as a service behind a loopback status/metrics
// endpoint, file logging, graceful shutdown. See ../FAMILY.md for
// the edition map and BREAK.md for the adversarial pass.
//
// The certificates store ships EMPTY of speed claims. The four P8
// certificate candidates ship beside the binary as
// certificates-p8.issuable.json — issuable, not issued: an operator
// installs them into certificates.json deliberately, and a route
// still additionally requires a local calibration win on the host.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"zchip-code/modelauto"
)

func usage(out io.Writer) {
	fmt.Fprintf(out, `zchip-server %s (ZChip Auto — Server edition)

Usage:
  zchip-server serve [-config PATH] [-data-dir DIR]
                            Run the headless service (default).
                            Binds the status/metrics endpoint to
                            loopback only, scrubs the vault on a
                            schedule, shuts down gracefully on
                            SIGTERM/SIGINT.
  zchip-server route K W [-config PATH] [-data-dir DIR]
                            Ask the router once, print the decision
                            and its reason, exit. (Same answer the
                            service's /api/route gives.)
  zchip-server certs [-config PATH] [-data-dir DIR]
                            List the certificates on disk and which
                            are currently valid.
  zchip-server model FILE.gguf
                            Protect or check a Fit 3 or Muse Q download.
                            Prints JSON. Exit 3 if a restored copy needs
                            deployment. The input always stays in place.
  zchip-server vault scan FILE WORDS
                            Read-only packed V14 scan. Exit 0 clean,
                            3 recoverable, 1 rejected or read error.
  zchip-server self-test    Run the built-in checks (codebook,
                            config, certificates, agent loader,
                            vault, router, the service over HTTP).
  zchip-server break-test   Run the adversarial pass (see BREAK.md).
  zchip-server version      Print the version.
  zchip-server --help       This text.

Configuration is by file: -config PATH, else config.json in the
data directory. Every field has a default; see config.example.json.
Data directory: -data-dir / $ZCHIP_SERVER_DATA_DIR wins; else a
config.json beside the executable may set data_dir or portable
(data in ./data beside the executable — explicit opt-in only);
else the per-user data directory (%%LOCALAPPDATA%%\ZChipServer on
Windows, $XDG_DATA_HOME/zchip-server or ~/.local/share/zchip-server
on Linux). The install directory itself is never written to.
`, ServerVersion)
}

func serveFlag(s string) bool {
	return s == "-config" || s == "--config" || s == "-data-dir" || s == "--data-dir"
}

// Only a bare invocation or the documented service flags imply "serve".
// Reject stray arguments before reading config, opening a log or listening.
func serverCommand(args []string) (string, []string, error) {
	cmd := "serve"
	if len(args) > 0 && !serveFlag(args[0]) {
		cmd, args = args[0], args[1:]
	}
	if cmd == "serve" || cmd == "run" {
		for i := 0; i < len(args); i += 2 {
			if args[i] == "--help" || args[i] == "-h" {
				return "help", nil, nil
			}
			if !serveFlag(args[i]) {
				return "", nil, fmt.Errorf("unexpected argument %q for %s", args[i], cmd)
			}
			if i+1 == len(args) || args[i+1] == "" || args[i+1][0] == '-' {
				return "", nil, fmt.Errorf("%s requires a path", args[i])
			}
		}
	}
	return cmd, args, nil
}

func main() {
	cmd, args, err := serverCommand(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "zchip-server:", err)
		usage(os.Stderr)
		os.Exit(2)
	}
	switch cmd {
	case "model":
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		result := modelauto.Run(ctx, args, os.Stdout, os.Stderr, true)
		os.Exit(result.Code)
	case "serve", "run":
		os.Exit(cmdServe(args))
	case "route":
		os.Exit(cmdRoute(args))
	case "vault":
		if len(args) > 0 && args[0] == "scan" {
			os.Exit(cmdScan(args[1:]))
		}
		fmt.Fprintln(os.Stderr, "usage: zchip-server vault scan FILE WORDS")
		os.Exit(2)
	case "certs":
		os.Exit(cmdCerts(args))
	case "self-test":
		os.Exit(runSelfTest())
	case "break-test":
		os.Exit(runBreakTest())
	case "version", "--version":
		fmt.Printf("zchip-server %s\n", ServerVersion)
	case "--help", "-h", "help":
		usage(os.Stdout)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", cmd)
		usage(os.Stderr)
		os.Exit(2)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "zchip-server:", err)
	os.Exit(1)
}

// parseFlags pulls the common -config / -data-dir flags out of
// the argument list (they may appear anywhere after the
// subcommand) and returns the positional remainder.
func parseFlags(args []string) (cfgPath string, rest []string) {
	cfg, dd := "", ""
	var positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if (a == "-config" || a == "--config") && i+1 < len(args) {
			cfg = args[i+1]
			i++
		} else if (a == "-data-dir" || a == "--data-dir") && i+1 < len(args) {
			dd = args[i+1]
			i++
		} else {
			positional = append(positional, a)
		}
	}
	if dd == "" {
		dd = os.Getenv("ZCHIP_SERVER_DATA_DIR")
	}
	if dd != "" {
		dataDirOverride = dd
	}
	return cfg, positional
}

func loadCfg(args []string) (Config, string, []string) {
	cfgPath, rest := parseFlags(args)
	cfg, path, err := LoadConfig(cfgPath)
	if err != nil {
		fatal(err)
	}
	return cfg, path, rest
}

func cmdServe(args []string) int {
	cfg, cfgPath, _ := loadCfg(args)
	logger, closer, err := openLog(cfg)
	if err != nil {
		fatal(err)
	}
	defer closer.Close()
	svc, err := NewService(cfg, cfgPath, logger)
	if err != nil {
		fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := svc.Run(ctx); err != nil {
		fatal(err)
	}
	return 0
}

func cmdRoute(args []string) int {
	cfg, _, rest := loadCfg(args)
	if len(rest) < 2 {
		fmt.Fprintln(os.Stderr, "usage: zchip-server route KERNEL WORKLOAD")
		return 2
	}
	certs, err := LoadCertStore(Config{CertificatesPath: cfg.CertificatesPath})
	if err != nil {
		fatal(err)
	}
	cal, err := LoadCalibrationAt(cfg.CalibrationPath)
	if err != nil {
		fatal(err)
	}
	dir, err := DataDir()
	if err != nil {
		fatal(err)
	}
	r := &Router{machineClass: cfg.MachineClass, certs: certs, cal: cal, logPath: dir + string(os.PathSeparator) + "decisions.jsonl"}
	d := r.Decide(rest[0], rest[1])
	fmt.Printf("routed=%v — %s\n", d.Routed, d.Reason)
	return 0
}

func cmdCerts(args []string) int {
	cfg, _, _ := loadCfg(args)
	store, err := LoadCertStore(Config{CertificatesPath: cfg.CertificatesPath})
	if err != nil {
		fatal(err)
	}
	fmt.Printf("certificates file: %s\n", store.Path)
	fmt.Printf("valid: %d of %d\n", store.Count(), len(store.Certificates))
	for _, c := range store.Certificates {
		fmt.Printf("  %-16s %-40s ratio=%.2f valid=%v%s\n",
			c.Kernel, c.Workload, c.Ratio, c.Valid(), map[bool]string{true: " (revoked)", false: ""}[c.Revoked])
	}
	if len(store.Certificates) == 0 {
		fmt.Println("  (empty store — the router routes nothing; see certificates-p8.issuable.json)")
	}
	return 0
}
