//go:build windows && amd64

package archive

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// One foreground process can keep a short queue of independent ZIPs.
// A failed check stops the queue. Completed ZIPs remain visible by name.
func readSelection(r io.Reader) ([]string, error) {
	sc := bufio.NewScanner(r)
	var paths []string
	for len(paths) < 8 {
		fmt.Printf("File %d   >  ", len(paths)+1)
		if !sc.Scan() {
			if e := sc.Err(); e != nil {
				return nil, e
			}
			if len(paths) > 0 {
				return nil, errors.New("selection interrupted. No ZIPs created")
			}
			break
		}
		name := strings.Trim(strings.TrimSpace(sc.Text()), "\"")
		if name == "" {
			break
		}
		paths = append(paths, name)
	}
	return paths, nil
}

// Selection owns a single console read, before the first job. The signal
// handler must also work when a pipe has supplied no new line or EOF.
// Cancellation returns straight to main and process exit closes stdin.
func waitSelection(ctx context.Context, r io.Reader) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	type answer struct {
		paths []string
		err   error
	}
	ready := make(chan answer, 1)
	go func() { paths, err := readSelection(r); ready <- answer{paths, err} }()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case a := <-ready:
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return a.paths, a.err
	}
}
func queueTargets(paths []string, out string) ([]string, error) {
	if len(paths) == 0 || len(paths) > 8 {
		return nil, errors.New("choose one to eight files")
	}
	if out != "" {
		if e := allowLocalFile(out); e != nil {
			return nil, e
		}
		info, e := os.Lstat(out)
		if e != nil || !info.IsDir() || special(info) {
			return nil, errors.New("choose an existing ordinary local output directory")
		}
	}
	var targets []string
	var originals []os.FileInfo
	for _, p := range paths {
		if e := allowLocalFile(p); e != nil {
			return nil, e
		}
		meta, e := os.Lstat(p)
		if e != nil {
			return nil, e
		}
		if !meta.Mode().IsRegular() || special(meta) || !safeComponent(filepath.Base(p)) {
			return nil, errors.New("choose regular files without links")
		}
		for _, prior := range originals {
			if os.SameFile(meta, prior) {
				return nil, errors.New("choose each source once")
			}
		}
		originals = append(originals, meta)
		dir := out
		if dir == "" {
			dir = filepath.Dir(p)
		}
		var selected string
		for i := 1; i <= 1000; i++ {
			suffix := " - ZChip.zip"
			if i > 1 {
				suffix = fmt.Sprintf(" - ZChip (%d).zip", i)
			}
			f := filepath.Join(dir, filepath.Base(p)+suffix)
			used := false
			for _, t := range targets {
				if strings.EqualFold(t, f) {
					used = true
					break
				}
			}
			if used {
				continue
			}
			_, e := os.Lstat(f)
			if os.IsNotExist(e) {
				selected = f
				break
			}
			if e != nil {
				return nil, e
			}
		}
		if selected == "" {
			return nil, errors.New("no free output name")
		}
		if e := allowLocalFile(selected); e != nil {
			return nil, e
		}
		targets = append(targets, selected)
	}
	return targets, nil
}
func runQueue(ctx context.Context, paths []string, out string, cfg options) error {
	if len(paths) == 0 {
		fmt.Println("ZChip Auto   /   One checked ZIP per file")
		fmt.Println("Paste up to eight local file paths, one per line. A blank line starts or cancels an empty list.")
		fmt.Println("The eighth file starts the queue. ZIPs stay next to their originals unless -o is set.")
		var e error
		paths, e = waitSelection(ctx, os.Stdin)
		if e != nil {
			return e
		}
		if len(paths) == 0 {
			return nil
		}
	}
	targets, e := queueTargets(paths, out)
	if e != nil {
		return e
	}
	// Drop the optional reserve if available memory falls between files.
	for i, name := range paths {
		if i > 0 && cfg.scratch != nil && availableRAM() < minMemory {
			cfg.scratch = nil
		}
		if e = ctx.Err(); e != nil {
			return e
		}
		if events {
			meta, err := os.Lstat(name)
			if err != nil {
				return err
			}
			cfg.notify = &uiEvent{Index: i + 1, Total: len(paths), Bytes: meta.Size(), File: name, Output: targets[i]}
			cfg.notify.send("start")
		}
		msg, e := runFile(ctx, name, targets[i], cfg)
		if e != nil {
			return fmt.Errorf("stopped at file %d of %d. Earlier checked ZIPs are kept. %w", i+1, len(paths), e)
		}
		if cfg.notify != nil {
			cfg.notify.Reason = "ZIP verified and saved"
			cfg.notify.send("saved")
		}
		fmt.Printf("%d of %d. %s\n", i+1, len(paths), msg)
	}
	if events {
		final := uiEvent{Index: len(paths), Total: len(paths), Reason: "All ZIPs verified"}
		final.send("done")
	}
	return nil
}
