package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestP7Registry(t *testing.T) {
	reg := p7Registry()
	var shots, batches uint64
	var bins int
	names := map[string]bool{}
	for _, c := range reg {
		if names[c.name] {
			t.Fatalf("duplicate circuit %q", c.name)
		}
		names[c.name] = true
		shots += c.target
		batches += (c.target + c.limit - 1) / c.limit
		bins += len(c.counts)
	}
	if len(reg) != 96 || shots != 1_000_000_000_000 || batches != 175068 || bins != 9360 {
		t.Fatalf("circuits %d, shots %d, batches %d, bins %d", len(reg), shots, batches, bins)
	}
	if reg[31].target != 13_888_888_889 || reg[32].target != 13_888_888_888 ||
		reg[55].target != 8_333_333_334 || reg[56].target != 8_333_333_333 {
		t.Fatal("wrong placement of remainder shots")
	}
}

func tinySweep() []*sweepCircuit {
	return []*sweepCircuit{
		{name: "a", family: "dir", target: 4, limit: 3, counts: make([]uint64, 2)},
		{name: "b", family: "small", target: 2, limit: 2, counts: make([]uint64, 2)},
	}
}

// The first circuit resumes after an interruption midway through a pass.
const tinyLog = `{"circuit":"a","batch":1,"shots":3,"counts":[1,2],"ts":1}
{"circuit":"a","batch":2,"shots":1,"counts":[0,1],"ts":2}
{"circuit":"b","batch":1,"shots":2,"counts":[2,0],"ts":3}
`
const tinyStatus = `{"state":"complete","spec":"results/P7-spec.md Part 1",
"target_total":6,"achieved_total":6,"circuits_complete":2,"circuits_total":2,
"per_family":{"dir":{"target":4,"achieved":4},"small":{"target":2,"achieved":2}},
"session_rate_shots_per_sec":5,"eta_seconds_at_session_rate":0,"updated_unix":4}`
const tinyPred = `{"a":{"exact_probs":[0.5,0.5],"sweep_counts":[1,3],"sweep_shots":4,"target_shots":4,"max_abs_dp":0.25},
"b":{"exact_probs":[1.0000000000000004,0],"sweep_counts":[2,0],"sweep_shots":2,"target_shots":2,"max_abs_dp":4.440892098500626e-16}}`

func runTinySweep(t *testing.T, log, status, pred string) (*sweepReport, error) {
	t.Helper()
	dir := t.TempDir()
	for path, data := range map[string]string{"sim_progress.jsonl": log, "sim_status.json": status, "sim_predictions.json": pred} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return verifySweep(dir, tinySweep())
}

func TestSweepRestartAndHash(t *testing.T) {
	r, err := runTinySweep(t, tinyLog, tinyStatus, tinyPred)
	if err != nil {
		t.Fatal(err)
	}
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(tinyLog)))
	if !r.Verified || r.LogSHA256 != hash || r.LogBytes != int64(len(tinyLog)) ||
		r.Shots != 6 || r.Batches != 3 || r.Bins != 4 || r.Restarts != 1 ||
		r.MaxAbsDP != 0.25 || r.PeakCircuit != "a" || r.PeakBin != 0 ||
		r.Families["dir"].Shots != 4 || r.Families["small"].Batches != 1 {
		t.Fatalf("wrong verification summary: %+v", r)
	}
}

func TestSweepRejectsDamagedLog(t *testing.T) {
	for name, change := range map[string][2]string{
		"duplicate batch":     {`"batch":2`, `"batch":1`},
		"skipped batch":       {`"batch":2`, `"batch":3`},
		"wrong circuit order": {`"circuit":"a"`, `"circuit":"b"`},
		"unknown circuit":     {`"circuit":"a"`, `"circuit":"x"`},
		"missing timestamp":   {`,"ts":2`, ""},
		"nonmonotone":         {`"ts":2`, `"ts":0.5`},
		"missing counts":      {`"counts":[0,1],`, ""},
		"null bin":            {"[0,1]", "[null,1]"},
		"negative":            {"[1,2]", "[-1,4]"},
		"overflow":            {"[1,2]", "[18446744073709551615,4]"},
		"short count":         {"[1,2]", "[1,1]"},
		"extra bin":           {"[1,2]", "[1,2,0]"},
		"wrong batch size":    {`"shots":3,"counts":[1,2]`, `"shots":2,"counts":[1,1]`},
		"duplicate key":       {`"shots":3`, `"shots":3,"shots":3`},
		"trailing json":       {`"ts":1}`, `"ts":1} {}`},
		"oversize":            {`"ts":1`, strings.Repeat(" ", 65536) + `"ts":1`},
	} {
		t.Run(name, func(t *testing.T) {
			bad := strings.Replace(tinyLog, change[0], change[1], 1)
			if _, err := scanSweepLog(strings.NewReader(bad), tinySweep(), &sweepReport{}); err == nil {
				t.Fatal("invalid log accepted")
			}
		})
	}
	for _, bad := range []string{"", tinyLog[:strings.IndexByte(tinyLog, '\n')+1],
		strings.TrimSuffix(tinyLog, "\n"), tinyLog + "\n", tinyLog + tinyLog} {
		if _, err := scanSweepLog(strings.NewReader(bad), tinySweep(), &sweepReport{}); err == nil {
			t.Fatal("missing or extra data accepted")
		}
	}
}

func TestSweepRejectsInconsistentMetadata(t *testing.T) {
	for name, c := range map[string][2]string{
		"status":                {`"complete"`, `"running"`},
		"protocol":              {"Part 1", "Part 2"},
		"status time":           {`"updated_unix":4`, `"updated_unix":1`},
		"target":                {`"target_total":6`, `"target_total":7`},
		"family":                {`"achieved":2`, `"achieved":3`},
		"missing ETA":           {`"eta_seconds_at_session_rate":0,`, ""},
		"missing prediction":    {`"a":`, `"c":`},
		"duplicated circuit":    {`"b":`, `"a":`},
		"shots":                 {`"sweep_shots":4`, `"sweep_shots":5`},
		"mismatched bin totals": {"[1,3]", "[2,2]"},
		"invalid probabilities": {"[0.5,0.5]", "[0.5,0.4]"},
		"missing residual":      {`,"max_abs_dp":0.25`, ""},
		"false residual":        {"0.25", "0.24"},
		"null prediction":       {"[2,0]", "[2,null]"},
	} {
		t.Run(name, func(t *testing.T) {
			status := strings.Replace(tinyStatus, c[0], c[1], 1)
			pred := strings.Replace(tinyPred, c[0], c[1], 1)
			if _, err := runTinySweep(t, tinyLog, status, pred); err == nil {
				t.Fatal("inconsistent data accepted")
			}
		})
	}
}

func TestSweepFlags(t *testing.T) {
	if runSweep(nil, io.Discard) == nil || runSweep([]string{"--dir", ".", "extra"}, io.Discard) == nil {
		t.Fatal("invalid command accepted")
	}
	if err := runSweep([]string{"--help"}, io.Discard); err != nil {
		t.Fatal(err)
	}
}

// Optional integration test keeps the original 199 MB data outside the repo.
func TestSweepProvidedData(t *testing.T) {
	dir := os.Getenv("ZCHIP_P7_TEST_DIR")
	if dir == "" {
		t.Skip("set ZCHIP_P7_TEST_DIR to a local P7 directory for this integration test")
	}
	var buf bytes.Buffer
	if err := runSweep([]string{"--dir", dir}, &buf); err != nil {
		t.Fatal(err)
	}
	var r sweepReport
	if err := json.Unmarshal(buf.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if !r.Verified || r.Shots != 1_000_000_000_000 || r.Batches != 175068 || r.Circuits != 96 || r.Bins != 9360 {
		t.Fatal("incomplete audit")
	}
	t.Log(buf.String())
}
