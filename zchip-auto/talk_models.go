package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"

	"zchip-code/gguf"
)

// This preview never opens the vault, contacts a running monitor or prints
// profiles, paths or settings. Matching lengths alone cannot establish trust.
type talkModelSize struct {
	Name     string `json:"name"`
	Bytes    int64  `json:"bytes"`
	Expected int64  `json:"expected_bytes"`
	Status   string `json:"size_status"`
}

type talkModelReport struct {
	Complete bool            `json:"complete"`
	Verified bool            `json:"contents_verified"`
	Models   []talkModelSize `json:"models"`
}

func modelSizeStatus(actual, expected int64) string {
	comparison, err := ZMathCall("compare_size", []int64{actual, expected})
	if err != nil {
		return "unknown"
	}
	switch comparison {
	case -1:
		return "short"
	case 1:
		return "oversized"
	case 0:
		return "size_match"
	default:
		return "unknown"
	}
}

func modelSizeDifference(actual, expected int64) string {
	if actual == expected {
		return "size matches"
	}
	n, direction := expected-actual, "short"
	if n < 0 {
		n, direction = -n, "larger than expected"
	}
	unit := "bytes"
	if n == 1 {
		unit = "byte"
	}
	return fmt.Sprintf("%d %s %s", n, unit, direction)
}

func cmdTalkModels(ctx context.Context, args []string, out, diag io.Writer) int {
	asJSON := len(args) == 1 && args[0] == "--json"
	if len(args) != 0 && !asJSON {
		fmt.Fprintln(diag, "usage: zchip-auto talk-models [--json]")
		return 2
	}
	paths, err := discoverTalkProfile(ctx)
	report := talkModelReport{Complete: err == nil, Models: make([]talkModelSize, 0, len(paths))}
	for _, path := range paths {
		if ctx.Err() != nil {
			report.Complete = false
			break
		}
		expected, _, known := gguf.KnownModel(path)
		actual, statErr := talkModelBytes(path)
		if !known || statErr != nil {
			report.Complete = false
			continue
		}
		status := modelSizeStatus(actual, expected)
		if status == "unknown" {
			report.Complete = false
		}
		report.Models = append(report.Models, talkModelSize{
			Name: filepath.Base(path), Bytes: actual, Expected: expected, Status: status,
		})
	}
	if asJSON {
		if json.NewEncoder(out).Encode(report) != nil {
			fmt.Fprintln(diag, "Could not write model report.")
			return 1
		}
	} else {
		for _, m := range report.Models {
			fmt.Fprintf(out, "%s  %d / %d bytes (%s)\n", m.Name, m.Bytes, m.Expected, modelSizeDifference(m.Bytes, m.Expected))
		}
		fmt.Fprintf(out, "Supported filenames found: %d. Model contents were not read or verified.\n", len(report.Models))
	}
	if !report.Complete {
		if err != nil {
			fmt.Fprintln(diag, "TalkToAi profile check incomplete:", err)
		} else {
			fmt.Fprintln(diag, "TalkToAi profile check incomplete. Try again after downloads finish.")
		}
		return 1
	}
	return 0
}
