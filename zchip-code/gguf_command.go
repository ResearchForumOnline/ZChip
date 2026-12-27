package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	"zchip-code/gguf"
)

const ggufUsage = `ZChip Code • offline GGUF recovery

  gguf protect -sha256 HEX MODEL
  gguf check [-sha256 HEX] MODEL
  gguf repair [-sha256 HEX] -out NEW.gguf MODEL
  gguf auto [-sha256 HEX] MODEL

Put options before MODEL. Use -recovery PATH to store the private recovery file
elsewhere (default MODEL.zcr). Add -json for a machine-readable report.
Use -progress for byte counts on stderr. With -stop-on-eof, closing stdin
or sending a byte requests a clean stop. Only use this with a control pipe.
Protect can use -trust-local instead of -sha256 only for a known-good file.
Auto recognises the original names of 16 Fit 3 and Muse Q ZChip downloads.
For other models supply a trusted -sha256 value. Auto creates a recovery
file if missing. On later runs it checks every block
and repairs to MODEL.recovered.gguf only if needed. The original stays intact.
Use a trusted SHA-256. Keep recovery files private. No downloads or uploads.
A damaged check exits 1, even if the bytes can be recovered.
`

func runGGUF(args []string, w io.Writer) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		_, err := io.WriteString(w, ggufUsage)
		return err
	}
	op := args[0]
	fs := flag.NewFlagSet("gguf "+op, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	recovery := fs.String("recovery", "", "private recovery path")
	sha := fs.String("sha256", "", "expected model SHA-256")
	out := fs.String("out", "", "new output path for repair")
	local := fs.Bool("trust-local", false, "use the current local file as baseline")
	machine := fs.Bool("json", false, "emit JSON")
	progress := fs.Bool("progress", false, "emit progress on stderr")
	controlled := fs.Bool("stop-on-eof", false, "cancel on parent disconnect or input")
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, err = io.WriteString(w, ggufUsage)
			return err
		}
		return err
	}
	if fs.NArg() != 1 || fs.Arg(0) == "" {
		return errors.New("expected one model path after the options, see gguf --help")
	}
	model := fs.Arg(0)
	if *recovery == "" {
		*recovery = model + ".zcr"
	}
	if *local && op != "protect" {
		return errors.New("-trust-local applies only to protect")
	}
	if (*out != "") != (op == "repair") {
		return errors.New("use -out NEW.gguf only with repair, before the model path")
	}
	var r gguf.Report
	var err error
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if *controlled {
		control, err := os.Stdin.Stat()
		if err != nil || control.Mode()&os.ModeNamedPipe == 0 {
			return errors.New("-stop-on-eof requires piped stdin")
		}
		go func() {
			var b [1]byte
			_, _ = os.Stdin.Read(b[:])
			stop()
		}()
	}
	if *progress {
		var last time.Time
		ctx = gguf.WithProgress(ctx, func(phase string, n, total int64) {
			if n == 0 || n == total || time.Since(last) > 250*time.Millisecond {
				fmt.Fprintf(os.Stderr, "progress %s %d %d\n", phase, n, total)
				last = time.Now()
			}
		})
	}
	switch op {
	case "protect":
		r, err = gguf.Protect(ctx, model, *recovery, *sha, *local)
	case "check", "repair":
		r, err = gguf.Verify(ctx, model, *recovery, *sha, *out)
	case "auto":
		r, err = gguf.Auto(ctx, model, *recovery, *sha)
	default:
		return fmt.Errorf("unknown operation %q, see gguf --help", op)
	}
	if err != nil {
		return err
	}
	if *machine {
		if err = json.NewEncoder(w).Encode(r); err != nil {
			return err
		}
	} else {
		fmt.Fprintf(w, "Model %s. %d bytes. Recovery file %d bytes (%.3f%%).\n", r.Status, r.ModelBytes, r.RecoveryBytes, 100*float64(r.RecoveryBytes)/float64(r.ModelBytes))
		origin := "local baseline"
		if r.Pinned {
			origin = "pinned"
		}
		fmt.Fprintf(w, "Expected SHA-256 (%s) %s\n", origin, r.SHA256)
		if r.DamagedBlocks > 0 {
			fmt.Fprintf(w, "Input SHA-256 %s\n", r.ActualSHA256)
			fmt.Fprintf(w, "%d damaged blocks, %d unrepairable parity groups. First %d block offsets in bytes: %v\n", r.DamagedBlocks, r.BlockedLanes, len(r.Offsets), r.Offsets)
		}
		if r.Output != "" {
			fmt.Fprintf(w, "Created %s\n", r.Output)
		}
	}
	if r.Status == "recoverable" {
		return errors.New("damage detected, use gguf repair to create a verified copy")
	}
	if r.Status == "unrecoverable" {
		return errors.New("multiple damaged blocks share parity, use a known-good backup")
	}
	return nil
}
