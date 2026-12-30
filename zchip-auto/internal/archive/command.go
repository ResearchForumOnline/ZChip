//go:build windows && amd64

package archive

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// The command runs in its own process, also when invoked from the desktop.
// Never call flag.Parse on the monitor's command line.
var events, printStats, fastReader, nativeCheck, nativeStream bool

// CheckPath rejects ambiguous names, network paths and reparse points.
// Walk from the drive towards the leaf, so even a linked parent is rejected
// before opening any entry inside it. Only the final component may be absent.
func CheckPath(path string) error {
	if len(path) <= 3 || len(filepath.VolumeName(path)) != 2 || path[1:3] != ":\\" ||
		!filepath.IsAbs(path) || filepath.Clean(path) != path || !filepath.IsLocal(path[3:]) ||
		!localVolume(path) {
		return errors.New("choose an ordinary path on a local drive")
	}
	p := path[:3]
	for _, component := range strings.Split(path[3:], "\\") {
		if !safeComponent(component) {
			return errors.New("unsupported or ambiguous file name")
		}
		p = filepath.Join(p, component)
		fi, err := os.Lstat(p)
		if os.IsNotExist(err) && p == path {
			return nil
		}
		if err != nil {
			return err
		}
		if special(fi) || fi.Mode()&os.ModeSymlink != 0 {
			return errors.New("use a path without shortcuts, links or junctions")
		}
		if p != path && !fi.IsDir() {
			return errors.New("a parent is not a directory")
		}
	}
	return nil
}
func allowLocalFile(path string) error { return CheckPath(path) }
func argumentPath(s string) (string, error) {
	if s == "" || strings.HasPrefix(s, "\\") || strings.HasPrefix(s, "/") ||
		(filepath.VolumeName(s) != "" && !filepath.IsAbs(s)) {
		return "", errors.New("choose a local file, using an absolute or relative path")
	}
	p, err := filepath.Abs(s)
	if err != nil {
		return "", err
	}
	return p, CheckPath(p)
}

// Run verifies every ZIP before the no-replace commit. No command-line switch
// can suppress read-back, force six workers, restore files or change OS policy.
func Run(ctx context.Context, args []string) int {
	flags := flag.NewFlagSet("zchip-auto archive", flag.ContinueOnError)
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: zchip-auto archive [options] FILE [FILE ...]\nCreate one verified ZIP per file (1 to 8). No arguments opens the Windows desktop.")
		flags.PrintDefaults()
	}
	var output string
	var low, reuse bool
	cfg := standard()
	flags.IntVar(&cfg.lanes, "workers", 0, "automatic 2/4/6 (0), fixed cap 2 or 4")
	flags.StringVar(&output, "o", "", "existing local output directory (default: beside each input)")
	flags.BoolVar(&low, "low-memory", false, "use streaming Go verification")
	flags.BoolVar(&reuse, "reuse", false, "reuse working memory for 2 to 8 files (optional, can raise peak RAM, incompatible with -low-memory)")
	flags.BoolVar(&events, "events", false, "write ZCHIP queue events to standard output")
	flags.BoolVar(&printStats, "stats", false, "print worker counts and verification statistics")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() < 1 || flags.NArg() > 8 || cfg.lanes != 0 && cfg.lanes != 2 && cfg.lanes != 4 {
		flags.Usage()
		return 2
	}
	if reuse && (low || flags.NArg() < 2) {
		fmt.Fprintln(os.Stderr, "-reuse requires two to eight files and cannot be combined with -low-memory")
		return 2
	}
	var files []string
	for _, arg := range flags.Args() {
		p, err := argumentPath(arg)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		files = append(files, p)
	}
	if output != "" {
		p, err := argumentPath(output)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		output = p
	}
	fastReader, nativeCheck, nativeStream = true, !low, true
	cfg.tuned = true
	cfg.route = "orbit"
	if reuse {
		cfg.scratch = newQueueScratch(len(files), availableRAM(), low)
	}
	cfg.signal = "normal"
	if cfg.lanes == 0 {
		cfg.control = newController(0)
		cfg.signal = "auto"
	}
	if err := runQueue(ctx, files, output, cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
func runFile(ctx context.Context, name, out string, cfg options) (string, error) {
	if cfg.lanes == 0 {
		input, err := os.Lstat(name)
		if err != nil {
			return "", err
		}
		cfg.lanes, err = checked("worker_cap", int64(min(runtime.NumCPU(), runtime.GOMAXPROCS(0))), input.Size())
		if err != nil {
			return "", err
		}
	}
	r, err := publishLocal(ctx, []string{name}, out, cfg, true)
	if err != nil {
		return "", err
	}
	if printStats {
		if b, err := json.Marshal(r); err == nil {
			fmt.Println(string(b))
		}
	}
	return fmt.Sprintf("Verified ZIP saved with a peak limit of %d workers.\n%s", r.Units, out), nil
}
