package main

// The P7 audit compares independent aggregations of the raw batch log, the
// prediction tables, and the declared schedule. It never executes the driver.
import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
)

const sweepSpecName = "results/P7-spec.md Part 1"

type sweepCircuit struct {
	name, family   string
	target, limit  uint64
	counts         []uint64
	batches, shots uint64
}

// Generate the registry independently of both input files. The first circuits
// in each family receive one extra shot when its target does not divide evenly.
func p7Registry() []*sweepCircuit {
	const half uint64 = 500_000_000_000
	var circuits []*sweepCircuit
	add := func(name string, bins int) {
		family, index, size, limit := "small", len(circuits)-36, 60, 10_000_000
		if bins == 256 {
			family, index, size, limit = "dir", len(circuits), 36, 4_000_000
		}
		target := half / uint64(size)
		if uint64(index) < half%uint64(size) {
			target++
		}
		circuits = append(circuits, &sweepCircuit{name: name, family: family,
			target: target, limit: uint64(limit), counts: make([]uint64, bins)})
	}
	for i := range 6 {
		for j := range 6 {
			add(fmt.Sprintf("dir%d%d", i, j), 256)
		}
	}
	for _, arm := range []string{"fixed", "pair", "direct"} {
		add("wall_"+arm, 4)
	}
	for _, m := range []int{3, 6} {
		for j := 1; j <= m; j++ {
			add(fmt.Sprintf("counter1%d_m%d", m, j), 4)
		}
	}
	for a := range 6 {
		for w := range 8 {
			add(fmt.Sprintf("reset_a%d_w%d", a, w), 2)
		}
	}
	return circuits
}

type sweepTotals struct {
	Shots    uint64 `json:"shots"`
	Batches  uint64 `json:"batches"`
	Circuits int    `json:"circuits"`
	Bins     int    `json:"bins"`
}

type sweepReport struct {
	sweepTotals
	Verified    bool                    `json:"verified"`
	Families    map[string]*sweepTotals `json:"families"`
	MaxAbsDP    float64                 `json:"max_abs_dp"`
	PeakCircuit string                  `json:"max_abs_dp_circuit"`
	PeakBin     int                     `json:"max_abs_dp_bin"`
	Restarts    int                     `json:"mid_pass_restarts"`
	LogBytes    int64                   `json:"log_bytes"`
	LogSHA256   string                  `json:"log_sha256"`
}

// Every field in these files is required. Decode exact keys once each. Normal
// struct decoding silently accepts duplicates, missing keys and null counts.
func sweepObject(data []byte, fields map[string]any) error {
	if bytes.Contains(data, []byte("null")) {
		return fmt.Errorf("null values are invalid in a completed sweep")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if start, err := d.Token(); err != nil || start != json.Delim('{') {
		return fmt.Errorf("expected JSON object")
	}
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		dst, known := fields[key]
		if !ok || !known {
			return fmt.Errorf("unknown or duplicate field %q", key)
		}
		if err := d.Decode(dst); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		delete(fields, key)
	}
	if end, err := d.Token(); err != nil || end != json.Delim('}') || len(bytes.TrimSpace(data[d.InputOffset():])) != 0 {
		return fmt.Errorf("truncated object or trailing data")
	}
	for missing := range fields {
		return fmt.Errorf("missing %q", missing)
	}
	return nil
}

func sweepMetadata(dir, name string, fields map[string]any) error {
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	defer f.Close()
	const limit = 2 << 20
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return err
	}
	if len(data) > limit {
		return fmt.Errorf("%s exceeds %d bytes", name, limit)
	}
	if err := sweepObject(data, fields); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func checkSweepStatus(dir string, r *sweepReport, lastTime float64) error {
	var state, spec string
	var target, achieved uint64
	var done, total int
	var rate, eta, updated float64
	var perFamily json.RawMessage
	if err := sweepMetadata(dir, "sim_status.json", map[string]any{
		"state": &state, "spec": &spec, "target_total": &target, "achieved_total": &achieved,
		"per_family": &perFamily, "circuits_complete": &done, "circuits_total": &total,
		"session_rate_shots_per_sec": &rate, "eta_seconds_at_session_rate": &eta, "updated_unix": &updated,
	}); err != nil {
		return err
	}
	if state != "complete" || spec != sweepSpecName || target != r.Shots || achieved != r.Shots ||
		done != r.Circuits || total != r.Circuits || rate <= 0 || eta != 0 || updated < lastTime {
		return fmt.Errorf("sim_status.json: inconsistent completion metadata, totals or timestamps")
	}
	fields := make(map[string]any)
	families := make(map[string]*json.RawMessage)
	for k := range r.Families {
		families[k] = new(json.RawMessage)
		fields[k] = families[k]
	}
	if err := sweepObject(perFamily, fields); err != nil {
		return fmt.Errorf("sim_status.json per_family: %w", err)
	}
	for k, v := range families {
		if err := sweepObject(*v, map[string]any{"target": &target, "achieved": &achieved}); err != nil {
			return fmt.Errorf("sim_status.json per_family %s: %w", k, err)
		}
		if target != r.Families[k].Shots || achieved != target {
			return fmt.Errorf("sim_status.json: %s totals mismatch", k)
		}
	}
	return nil
}

func checkSweepPredictions(dir string, registry []*sweepCircuit, r *sweepReport) error {
	fields := make(map[string]any, len(registry))
	rows := make([]json.RawMessage, len(registry))
	for i, c := range registry {
		fields[c.name] = &rows[i]
	}
	if err := sweepMetadata(dir, "sim_predictions.json", fields); err != nil {
		return err
	}
	for i, c := range registry {
		var probs []float64
		var counts []uint64
		var shots, target uint64
		var stated float64
		if err := sweepObject(rows[i], map[string]any{"exact_probs": &probs, "sweep_counts": &counts,
			"sweep_shots": &shots, "target_shots": &target, "max_abs_dp": &stated}); err != nil {
			return fmt.Errorf("sim_predictions.json %s: %w", c.name, err)
		}
		if shots != c.shots || target != c.target || len(counts) != len(c.counts) || len(probs) != len(counts) {
			return fmt.Errorf("sim_predictions.json %s: shots or histogram size mismatch", c.name)
		}
		// prob() can exceed 1 by a few ulps on deterministic states.
		const tolerance = 1e-12
		var sum, peak float64
		for j, p := range probs {
			if counts[j] != c.counts[j] || p < 0 || p > 1+tolerance || (p == 0 && counts[j] != 0) {
				return fmt.Errorf("sim_predictions.json %s: invalid probability or count in bin %d", c.name, j)
			}
			sum += p
			delta := math.Abs(float64(c.counts[j])/float64(c.shots) - p)
			peak = max(peak, delta)
			if r.PeakCircuit == "" || delta > r.MaxAbsDP {
				r.MaxAbsDP, r.PeakCircuit, r.PeakBin = delta, c.name, j
			}
		}
		if math.Abs(sum-1) > tolerance || peak != stated {
			return fmt.Errorf("sim_predictions.json %s: invalid probability sum or max_abs_dp", c.name)
		}
	}
	return nil
}

func scanSweepLog(src io.Reader, registry []*sweepCircuit, r *sweepReport) (float64, error) {
	digest := sha256.New()
	reader := bufio.NewReaderSize(io.TeeReader(src, digest), 64<<10)
	var ts, lastTime float64
	var name string
	var batch, shots uint64
	var counts []uint64
	next, first := 0, 0
	for line := 1; ; line++ {
		raw, err := reader.ReadSlice('\n')
		if err == io.EOF && len(raw) == 0 {
			break
		}
		if err != nil {
			return 0, fmt.Errorf("line %d: missing newline, oversized record or read error: %w", line, err)
		}
		if first == len(registry) {
			return 0, fmt.Errorf("line %d: extra record after all targets reached", line)
		}
		if err := sweepObject(raw, map[string]any{"circuit": &name, "batch": &batch,
			"shots": &shots, "counts": &counts, "ts": &ts}); err != nil {
			return 0, fmt.Errorf("line %d: %w", line, err)
		}
		// The driver restarts a partial pass at the first unfinished circuit.
		// Its batch numbers remain consecutive within each circuit.
		if registry[next].name != name {
			if registry[first].name != name {
				return 0, fmt.Errorf("line %d: unexpected circuit %q, expected %q", line, name, registry[next].name)
			}
			next = first
			r.Restarts++
		}
		c := registry[next]
		if ts <= 0 || ts < lastTime || batch != c.batches+1 || shots != min(c.limit, c.target-c.shots) {
			return 0, fmt.Errorf("line %d %s: unexpected timestamp, batch %d or shot count %d", line, name, batch, shots)
		}
		if len(counts) != len(c.counts) {
			return 0, fmt.Errorf("line %d %s: wrong histogram length", line, name)
		}
		var sum uint64
		for j, count := range counts {
			if count > shots-sum {
				return 0, fmt.Errorf("line %d %s: counts exceed shots", line, name)
			}
			c.counts[j] += count
			sum += count
		}
		if sum != shots {
			return 0, fmt.Errorf("line %d %s: counts do not add to shots", line, name)
		}
		c.shots += shots
		c.batches++
		lastTime = ts
		r.LogBytes += int64(len(raw))
		for first < len(registry) && registry[first].shots == registry[first].target {
			first++
		}
		next++
		for next < len(registry) && registry[next].shots == registry[next].target {
			next++
		}
		if next == len(registry) {
			next = first
		}
	}
	if first < len(registry) {
		return 0, fmt.Errorf("truncated sweep: %s incomplete", registry[first].name)
	}
	r.LogSHA256 = fmt.Sprintf("%x", digest.Sum(nil))
	return lastTime, nil
}

func verifySweep(dir string, registry []*sweepCircuit) (*sweepReport, error) {
	f, err := os.Open(filepath.Join(dir, "sim_progress.jsonl"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := &sweepReport{Families: make(map[string]*sweepTotals)}
	lastTime, err := scanSweepLog(f, registry, r)
	if err != nil {
		return nil, fmt.Errorf("sim_progress.jsonl: %w", err)
	}
	for _, c := range registry {
		if r.Families[c.family] == nil {
			r.Families[c.family] = &sweepTotals{}
		}
		for _, t := range []*sweepTotals{&r.sweepTotals, r.Families[c.family]} {
			t.Shots += c.shots
			t.Batches += c.batches
			t.Circuits++
			t.Bins += len(c.counts)
		}
	}
	if err := checkSweepStatus(dir, r, lastTime); err != nil {
		return nil, err
	}
	if err := checkSweepPredictions(dir, registry, r); err != nil {
		return nil, err
	}
	r.Verified = true
	return r, nil
}

func runSweep(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("sweep", flag.ContinueOnError)
	fs.SetOutput(out)
	dir := fs.String("dir", "", "directory containing the complete P7 Part 1 sim_*.json and sim_progress.jsonl files")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if *dir == "" || fs.NArg() != 0 {
		return fmt.Errorf("usage: zchip-code sweep --dir PATH")
	}
	report, err := verifySweep(*dir, p7Registry())
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}
