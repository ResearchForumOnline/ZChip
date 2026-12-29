package main

// The service never accepts a path over HTTP. Discovery yields a small set
// of known local names. Each name selects a compiled size and SHA-256.
// A recovery record or prior scan can never authorise a replacement.
import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"zchip-code/gguf"
)

const (
	projectorPin  = "f836f08f921193f4d6b6a6952dba0a6fb116759d26a757bcb395d570d73976ca"
	qwenPin       = "02d45dc1cf451ba2475ac33b301c2dd8f985abe4c182ce04a1f2f5bf0260278d"
	diskReserve   = int64(5) << 30
	nextFullCheck = 7 * 24 * time.Hour
	maxModelPaths = 128
)

func ollamaModelNames() []string { return []string{"sha256-" + projectorPin, "sha256-" + qwenPin} }

type modelTarget struct {
	path, record, out, pin, name string
	size                         int64
}

func targetFor(path string) (modelTarget, bool) {
	if n, h, ok := gguf.KnownModel(path); ok {
		return modelTarget{path, path + ".zcr", path + ".recovered.gguf", h, filepath.Base(path), n}, true
	}
	if !strings.EqualFold(filepath.Base(filepath.Dir(path)), "blobs") {
		return modelTarget{}, false
	}
	var n int64
	var h, name, stem string
	switch filepath.Base(path) {
	case "sha256-" + projectorPin:
		n, h, name, stem = 921704832, projectorPin, "Qwen3.5 vision projector", "qwen35-projector"
	case "sha256-" + qwenPin:
		n, h, name, stem = 5629109120, qwenPin, "Qwen3.5 9B", "qwen35-9b"
	default:
		return modelTarget{}, false
	}
	base := filepath.Join(filepath.Dir(filepath.Dir(path)), "ZChip Recovery", stem)
	return modelTarget{path, base + ".zcr", base + ".recovered.gguf", h, name, n}, true
}

type modelResult struct {
	Name        string `json:"name"`
	State       string `json:"state"`
	Detail      string `json:"detail"`
	Checked     string `json:"checked,omitempty"`
	Output      string `json:"output,omitempty"`
	Size        int64  `json:"size"`
	RecordBytes int64  `json:"record_bytes,omitempty"`
	Blocks      int64  `json:"damaged_blocks,omitempty"`
}

type modelReport struct {
	State      string        `json:"state"`
	Active     bool          `json:"active"`
	Phase      string        `json:"phase,omitempty"`
	Name       string        `json:"name,omitempty"`
	Done       int64         `json:"done,omitempty"`
	Total      int64         `json:"total,omitempty"`
	Items      []modelResult `json:"items"`
	Incomplete bool          `json:"incomplete,omitempty"`
}

type modelStamp struct{ Size, Modified int64 }
type modelFiles [3]modelStamp
type modelMemo struct {
	Files  modelFiles
	At     time.Time
	Status string
	Blocks int64
}

func fileMark(path string) (modelStamp, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return modelStamp{}, nil
	}
	if err != nil || !info.Mode().IsRegular() || ensureLocalPath(path) != nil {
		return modelStamp{}, errors.New("unsafe or inaccessible file")
	}
	return modelStamp{info.Size(), info.ModTime().UnixNano()}, nil
}
func (t modelTarget) inspect() (f modelFiles, err error) {
	for i, p := range []string{t.path, t.record, t.out} {
		f[i], err = fileMark(p)
		if err != nil {
			return f, err
		}
	}
	if f[0] == (modelStamp{}) {
		return f, os.ErrNotExist
	}
	return f, nil
}
func (t modelTarget) key() string {
	sum := sha256.Sum256([]byte(strings.ToLower(t.path) + "\x00" + t.pin))
	return hex.EncodeToString(sum[:])
}

// Receipts suppress redundant reads across launches. Only file metadata and
// an opaque key are persisted. A receipt is never used as repair evidence.
type modelWatch struct {
	mu       sync.Mutex
	report   modelReport
	cancel   context.CancelFunc
	wake     chan bool
	cache    string
	discover func(context.Context) ([]string, error)
	lookup   func(string) (modelTarget, bool)
	guard    func(context.Context, string) error
	room     func(string, int64, bool, int64) error
	pause    func() PauseReason
	idle     func() bool
	newProbe func() func() int // Optional source for isolated CPU windows.
	now      func() time.Time
}

func (s *Service) initRecovery() {
	w := &modelWatch{report: modelReport{State: "isolated"}}
	s.models = w
	if runtime.GOOS != "windows" {
		w.report.State = "manual"
		return
	}
	dir, src := resolveDataDir(dataDirOverride, loadBootstrapConfig(exeDir()), exeDir(), defaultDataDir())
	if !s.managed || src != "default" || s.cfg.AgentWeightsPath != "" || s.cfg.Portable || s.cfg.DataDir != "" {
		return
	}
	w.report.State = "waiting"
	w.wake = make(chan bool, 1)
	w.cache = filepath.Join(dir, "model-checks-v1.json")
	w.discover = discoverModelPaths
	w.lookup = targetFor
	w.guard = diskCheckAllowed
	w.room = gguf.CanStage
	w.idle = modelPCIdle
	w.now = time.Now
	w.pause = s.modelPause
}

// Apply the same power and load checks when accepting a manual request
// and while scanning. A declined request leaves the automatic timer alone.
func (s *Service) modelPause() PauseReason {
	s.mu.Lock()
	p, previous, load, bench := s.power, s.previousLoad, s.loadPct, s.health.Measuring
	s.mu.Unlock()
	if bench {
		return PauseLoad
	}
	return backgroundPause(false, p, previous, load)
}
func (w *modelWatch) snapshot() modelReport {
	if w == nil {
		return modelReport{State: "isolated"}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	out := w.report
	out.Items = append([]modelResult(nil), out.Items...)
	return out
}
func (w *modelWatch) stop() {
	if w == nil {
		return
	}
	w.mu.Lock()
	if w.cancel != nil {
		w.cancel()
	}
	w.mu.Unlock()
}
func (w *modelWatch) request(manual bool) bool {
	if w == nil || w.wake == nil {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.cancel != nil {
		return false
	}
	// An explicit check takes priority over a queued automatic wake.
	// The production queue holds one request. The mutex serializes senders
	// so replacing the removed entry cannot block. Never interrupt a stage.
	if manual && cap(w.wake) == 1 {
		select {
		case pending := <-w.wake:
			w.wake <- true
			return !pending
		default:
		}
	}
	select {
	case w.wake <- manual:
		return true
	default:
		return false
	}
}
func (w *modelWatch) run(ctx context.Context, off func() bool) {
	if w == nil || w.wake == nil {
		return
	}
	timer := time.NewTimer(6 * time.Second)
	defer timer.Stop()
	for {
		var manual bool
		select {
		case <-ctx.Done():
			return
		case manual = <-w.wake:
		case <-timer.C:
		}
		if ctx.Err() != nil {
			return
		}
		// Discovery itself opens directories and queries Windows disk
		// history. Defer it before any file I/O while the PC is in use.
		// Keep the last report and timer. Explicit checks and in-flight
		// scans still apply the full safety checks in process.
		if (manual || (w.pause() == PauseNone && w.idle())) && !off() {
			w.scan(ctx, manual, off)
		}
		timer.Reset(5 * time.Minute)
	}
}

func (w *modelWatch) receipts() map[string]modelMemo {
	var m map[string]modelMemo
	if b, err := readBoundedFile(w.cache, 128<<10); err == nil && json.Unmarshal(b, &m) == nil && m != nil && len(m) <= maxModelPaths {
		return m
	}
	return make(map[string]modelMemo)
}

func (w *modelWatch) scan(parent context.Context, manual bool, off func() bool) {
	ctx, cancel := context.WithCancel(parent)
	w.mu.Lock()
	if w.cancel != nil {
		w.mu.Unlock()
		cancel()
		return
	}
	w.cancel = cancel
	w.report = modelReport{State: "discovering", Active: true}
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		w.cancel = nil
		if ctx.Err() != nil {
			w.report.State = "stopped"
		} else {
			w.report.State = "ready"
		}
		w.report.Active = false
		w.report.Done, w.report.Total = 0, 0
		w.report.Name, w.report.Phase = "", ""
		w.mu.Unlock()
		cancel()
	}()
	if off() {
		cancel()
		return
	}
	paths, err := w.discover(ctx)
	if len(paths) > maxModelPaths {
		paths = paths[:maxModelPaths]
		err = errors.New("too many paths")
	}
	if err != nil {
		w.mu.Lock()
		w.report.Incomplete = true
		w.mu.Unlock()
	}
	if len(paths) == 0 || ctx.Err() != nil {
		return
	}
	memo := w.receipts()
	seen := map[string]bool{}
	for _, p := range paths {
		if ctx.Err() != nil {
			return
		}
		if off() {
			cancel()
			return
		}
		t, ok := w.lookup(p)
		if !ok || !filepath.IsAbs(p) || t.path != p || seen[t.key()] {
			continue
		}
		key := t.key()
		seen[key] = true
		result, entry := w.process(ctx, t, memo[key], manual)
		if ctx.Err() != nil {
			return
		}
		w.mu.Lock()
		w.report.Items = append(w.report.Items, result)
		w.report.Name, w.report.Phase = "", ""
		w.report.Done, w.report.Total = 0, 0
		w.report.State = "discovering"
		w.mu.Unlock()
		if entry != nil {
			if len(memo) >= maxModelPaths {
				for k := range memo {
					if !seen[k] {
						delete(memo, k)
						break
					}
				}
			}
			memo[key] = *entry
			buf, err := json.Marshal(memo)
			if err != nil || writeStateFile(w.cache, buf) != nil {
				w.mu.Lock()
				w.report.Incomplete = true
				w.mu.Unlock()
			}
		}
	}
}

func (t modelTarget) result(state string) modelResult {
	r := modelResult{Name: t.name, Size: t.size, State: state}
	switch state {
	case "protected":
		r.Detail = "Verified against the release hash. Recovery data is ready."
	case "healthy":
		r.Detail = "Full file verified. Recovery data checked."
	case "repaired":
		r.Detail = "Verified copy saved. The original is unchanged."
		r.Output = t.out
	case "collision":
		r.Detail = "Multiple faults share recovery data. Use a backup or download a fresh copy."
	case "untrusted":
		r.Detail = "The file did not match the release or could not be read. No new recovery data was accepted."
	case "existing":
		r.Detail = "A copy already exists. Check it before use. Nothing was overwritten."
		r.Output = t.out
	case "disk":
		r.Detail = "Check deferred. Windows reported a recent disk retry or storage safety could not be confirmed."
	case "space":
		r.Detail = "Check free space. Automatic writes leave at least 5 GiB available at the start."
	case "settling":
		r.Detail = "Waiting for the file to finish changing."
	case "idle":
		r.Detail = "Waiting for one minute of inactivity."
	case "busy":
		r.Detail = "Waiting for AC power and a lighter workload."
	default:
		r.Detail = "Check the file, recovery record and folder permissions. No replacement was confirmed."
	}
	return r
}

func (w *modelWatch) process(ctx context.Context, t modelTarget, last modelMemo, manual bool) (modelResult, *modelMemo) {
	fail := func(s string) (modelResult, *modelMemo) { return t.result(s), nil }
	if err := w.guard(ctx, t.path); err != nil {
		return fail("disk")
	}
	dir := filepath.Dir(t.record)
	if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
		if dir == filepath.Dir(t.path) || filepath.Base(dir) != "ZChip Recovery" || ensureLocalPath(filepath.Dir(dir)) != nil {
			return fail("attention")
		}
	} else if err != nil || ensureLocalPath(dir) != nil {
		return fail("attention")
	}
	f, err := t.inspect()
	if err != nil {
		return fail("attention")
	}
	now := w.now().UTC()
	hasSide := f[1] != (modelStamp{})
	// ZMath sees sizes and validity intervals only. Path checks, receipt
	// identity, recovery and independent content verification stay in Go.
	var kind int64
	switch last.Status {
	case "healthy", "protected":
		kind = 1
	case "repaired":
		kind = 2
	case "collision", "untrusted", "attention", "existing":
		kind = 3
	}
	age := int64(-1)
	if last.Files == f && !last.At.IsZero() && !last.At.After(now) {
		age = int64(now.Sub(last.At) / time.Second)
	}
	modified := int64(now.Sub(time.Unix(0, f[0].Modified)) / time.Second)
	plan, err := ZMathCall("scan_plan",
		[]int64{zmathTruth(manual), kind, age, int64(nextFullCheck / time.Second), modified},
		[]int64{f[0].Size, t.size, f[1].Size, f[2].Size})
	if err != nil {
		return fail("attention")
	}
	switch plan {
	case 0:
		// Proceed to the regular checks below.
	case 1:
		r := t.result("oversized")
		r.Detail = "This file is " + modelSizeDifference(f[0].Size, t.size) + ". Check the model version and filename."
		return r, nil
	case 2:
		r := t.result("incomplete")
		r.Detail = "This file is " + modelSizeDifference(f[0].Size, t.size) + ". Let the download finish or check the model version."
		return r, nil
	case 3:
		r := t.result(last.Status)
		r.Checked = last.At.Format(time.RFC3339)
		r.RecordBytes = f[1].Size
		r.Blocks = last.Blocks
		return r, nil
	case 4:
		return t.result(last.Status), nil
	case 5:
		return fail("settling")
	default:
		return fail("attention")
	}
	if w.pause() != PauseNone {
		return fail("busy")
	}
	if !manual && !w.idle() {
		return fail("idle")
	}
	if ctx.Err() != nil {
		return fail("stopped")
	}
	job := gguf.WithProgress(ctx, w.modelProgress(ctx, t.name, manual))
	var result gguf.Report
	reason := "attention"
	if !hasSide {
		if _, e := os.Lstat(dir); errors.Is(e, os.ErrNotExist) {
			if os.Mkdir(dir, 0700) != nil || ensureLocalPath(dir) != nil {
				return fail("attention")
			}
		}
		if w.room(t.record, t.size, true, diskReserve) != nil {
			return fail("space")
		}
		result, err = gguf.Protect(job, t.path, t.record, t.pin, false)
		if err != nil {
			reason = "untrusted"
		}
	} else {
		out := t.out
		if f[2] != (modelStamp{}) {
			out = ""
			reason = "existing"
		} else if w.room(out, t.size, false, diskReserve) != nil {
			out = ""
			reason = "space"
		}
		result, err = gguf.Verify(job, t.path, t.record, t.pin, out)
		// A subsequent full check must verify any previously published
		// copy again. A matching filename or old receipt proves nothing.
		if err == nil && result.Status == "recoverable" && reason == "existing" && f[2].Size == t.size {
			copyReport, copyErr := gguf.Verify(job, t.out, t.record, t.pin, "")
			if copyErr == nil && copyReport.Status == "healthy" && copyReport.Pinned && copyReport.ActualSHA256 == t.pin {
				result.Status, result.Output = "repaired", t.out
			}
		}
	}
	if ctx.Err() != nil {
		return fail("stopped")
	}
	after, e := t.inspect()
	if e != nil || after[0] != f[0] || (hasSide && after[1] != f[1]) || (f[2] != (modelStamp{}) && after[2] != f[2]) {
		return fail("attention")
	}
	state := "attention"
	if err == nil {
		switch result.Status {
		case "healthy", "protected", "repaired":
			if !result.Pinned || result.SHA256 != t.pin || result.ModelBytes != t.size || after[1].Size != result.RecoveryBytes {
				return fail("attention")
			}
			if result.Status == "repaired" && (result.Output != t.out || after[2].Size != t.size) {
				return fail("attention")
			}
			state = result.Status
		case "unrecoverable":
			state = "collision"
		case "recoverable":
			state = reason
		}
	} else if !hasSide {
		state = reason
	}
	r := t.result(state)
	r.Blocks = result.DamagedBlocks
	at := w.now().UTC()
	if state == "healthy" || state == "protected" || state == "repaired" {
		r.Checked = at.Format(time.RFC3339)
		r.RecordBytes = result.RecoveryBytes
	}
	return r, &modelMemo{Files: after, At: at, Status: state, Blocks: r.Blocks}
}
