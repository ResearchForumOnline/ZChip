// Package modelauto implements the same local, one-file action for the
// desktop and server editions. No directory traversal, service or network.
package modelauto

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
	"zchip-code/gguf"
)

type Result struct {
	Code    int
	Message string
}

func Run(ctx context.Context, args []string, out, status io.Writer, machine bool) Result {
	if len(args) != 1 || args[0] == "" {
		message := "Choose one Fit 3 or Muse Q ZChip file. Use model FILE.gguf."
		fmt.Fprintln(status, message)
		return Result{2, message}
	}
	if !machine {
		fmt.Fprintln(status, "ZChip · Local model check. The original stays in place. Press Ctrl+C to stop.")
		var last time.Time
		ctx = gguf.WithProgress(ctx, func(phase string, n, total int64) {
			if total > 0 && (n == 0 || n == total || time.Since(last) >= time.Second) {
				fmt.Fprintf(status, "\r%-16s %5.1f%%   %d of %d bytes   ", phase, 100*float64(n)/float64(total), n, total)
				if n == total {
					fmt.Fprintln(status)
				}
				last = time.Now()
			}
		})
	}
	report, err := gguf.Auto(ctx, args[0], "", "")
	return finish(report, err, out, status, machine)
}

func finish(r gguf.Report, err error, out, status io.Writer, machine bool) Result {
	result := Result{}
	switch {
	case err != nil:
		result = Result{1, "Could not complete the check. " + err.Error()}
		if errors.Is(err, context.Canceled) {
			result.Message = "Check stopped. The original stays in place."
		}
	case r.Status == "protected":
		result.Message = "Protected. The entire file matched its published checksum. Keep this private recovery file for future checks.\n\n" + r.Output
	case r.Status == "healthy":
		result.Message = "Verified. The complete model matches its published checksum."
	case r.Status == "repaired":
		result = Result{3, fmt.Sprintf("Recovered %d damaged blocks. The original still has damage. Use this verified copy instead.\n\n%s", r.DamagedBlocks, r.Output)}
	case r.Status == "unrecoverable":
		result = Result{1, "Restore from a good backup. Several damaged blocks share a parity lane. No replacement was created."}
	default:
		result = Result{1, "No verified model available. Check the original and its recovery file."}
	}
	if machine && err == nil {
		if e := json.NewEncoder(out).Encode(r); e != nil {
			result = Result{1, e.Error()}
		}
	} else if result.Code == 0 || result.Code == 3 {
		fmt.Fprintln(out, result.Message)
	}
	if result.Code == 1 {
		fmt.Fprintln(status, result.Message)
	}
	return result
}
