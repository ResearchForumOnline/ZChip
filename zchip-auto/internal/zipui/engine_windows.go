//go:build windows && amd64

package zipui

import (
	"bufio"
	"zchip-auto/internal/archive"

	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"
)

const maxFiles = 8

type options struct {
	Workers int
	Stream  bool
}
type item struct {
	Path, Output                string
	Size                        int64
	First, Last, Peak, Switches int
	Signal                      string
}
type state struct {
	Rows                    []item
	Index, Cap, Changes     int
	Reason, Signal, Problem string
	Busy, Finished          bool
}

func (s state) count() int {
	n := 0
	for _, f := range s.Rows {
		if f.Output != "" {
			n++
		}
	}
	return n
}
func peakLimit(rows []item) int {
	var peak int
	for _, row := range rows {
		peak = max(peak, row.Peak)
	}
	return peak
}

// Six is an automatic scheduling decision. Never treat a requested maximum
// as evidence that the engine used it.
func (o options) allows(limit int) bool {
	switch o.Workers {
	case 0:
		return limit == 1 || limit == 2 || limit == 4 || limit == 6
	case 2, 4:
		return limit >= 1 && limit <= o.Workers
	default:
		return false
	}
}
func switches(rows []item) int {
	n := 0
	for _, row := range rows {
		n += row.Switches
	}
	return n
}
func (s state) clone() state { s.Rows = slices.Clone(s.Rows); return s }

func validPath(s string) bool {
	return len(s) > 3 && len(filepath.VolumeName(s)) == 2 && s[1:3] == ":\\" && filepath.IsAbs(s) && filepath.IsLocal(s[3:]) && filepath.Clean(s) == s && utf8.ValidString(s) && !strings.ContainsAny(s[3:], ":/*?<>\"|\x00\r\n")
}
func inspect(path string, dir bool) (os.FileInfo, error) {
	if !validPath(path) {
		return nil, errors.New("Choose an ordinary file or folder on a local drive.")
	}
	if err := archive.CheckPath(path); err != nil {
		return nil, err
	}
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if dir != fi.IsDir() || (!dir && !fi.Mode().IsRegular()) {
		return nil, errors.New("Choose regular local files without links or shortcuts.")
	}
	return fi, nil
}
func selected(paths []string) ([]item, error) {
	if len(paths) == 0 || len(paths) > maxFiles {
		return nil, errors.New("Choose 1 to 8 files at a time.")
	}
	var files []item
	var infos []os.FileInfo
	for _, p := range paths {
		fi, err := inspect(p, false)
		if err != nil {
			return nil, err
		}
		if strings.EqualFold(filepath.Ext(p), ".lnk") {
			return nil, errors.New("Choose the original file instead of a shortcut.")
		}
		for i, f := range files {
			if strings.EqualFold(f.Path, p) || os.SameFile(infos[i], fi) {
				return nil, fmt.Errorf("%s is already in the queue.", filepath.Base(p))
			}
		}
		files = append(files, item{Path: p, Size: fi.Size()})
		infos = append(infos, fi)
	}
	return files, nil
}
func cleanMessage(s string) string {
	s = strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || unicode.Is(unicode.Cf, c) {
			return ' '
		}
		return c
	}, strings.ToValidUTF8(s, "�"))
	return strings.Join(strings.Fields(s), " ")
}

func arguments(opts options, files []item, output string) ([]string, error) {
	if opts.Workers != 0 && opts.Workers != 2 && opts.Workers != 4 {
		return nil, errors.New("Invalid worker limit.")
	}
	args := []string{"archive", "-events", "-workers", strconv.Itoa(opts.Workers)}
	if opts.Stream {
		args = append(args, "-low-memory")
	}
	if output != "" {
		if _, err := inspect(output, true); err != nil {
			return nil, err
		}
		children, err := os.ReadDir(output)
		if err != nil || len(children) > 0 {
			return nil, errors.New("Test output folder must be empty.")
		}
		args = append(args, "-o", output)
	}
	for _, f := range files {
		args = append(args, f.Path)
	}
	if p, err := syscall.UTF16FromString(strings.Join(args, " ")); err != nil || len(p) > 30000 {
		return nil, errors.New("The selected paths are too long together. Choose fewer files.")
	}
	return args, nil
}

type event struct {
	Event, File, Output, Signal, Reason string
	Index, Total, Workers               int
	Bytes                               int64
}
type tracker struct {
	state
	options           options
	out               string
	target            string
	next              int
	assigned, started bool
}

var invalidEvent = errors.New("The engine sent an incomplete or inconsistent update. Check the output folder before trying again.")

func (t *tracker) accept(e event) error {
	n := len(t.Rows)
	if t.Finished || e.Total != n || n == 0 {
		return invalidEvent
	}
	if e.Event == "done" {
		if t.next != n || e.Index != n || t.started {
			return invalidEvent
		}
		t.Finished = true
		t.Index = -1
		t.Reason = "Finishing the batch"
		return nil
	}
	if t.next >= n || e.Index != t.next+1 || !strings.EqualFold(e.File, t.Rows[t.next].Path) {
		return invalidEvent
	}
	switch e.Event {
	case "start":
		if t.started || !validPath(e.Output) || !strings.EqualFold(filepath.Ext(e.Output), ".zip") {
			return invalidEvent
		}
		dest := filepath.Dir(e.File)
		if t.out != "" {
			dest = t.out
		}
		if !strings.EqualFold(filepath.Dir(e.Output), dest) {
			return invalidEvent
		}
		t.target = e.Output
		t.started = true
		t.Index = t.next
		t.Cap = 0
		t.Signal = ""
		t.Reason = "Preparing file"
	case "mode":
		// A fixed cap of four can receive three blocks on a three-block file.
		if !t.started || !strings.EqualFold(t.target, e.Output) || !t.options.allows(e.Workers) {
			return invalidEvent
		}
		row := &t.Rows[t.next]
		if !t.assigned {
			row.First = e.Workers
		}
		row.Last = e.Workers
		row.Peak = max(row.Peak, e.Workers)
		row.Signal = cleanMessage(e.Signal)
		if t.assigned && t.Cap != e.Workers {
			t.Changes++
			row.Switches++
		}
		t.assigned = true
		t.Cap = e.Workers
		t.Signal = cleanMessage(e.Signal)
		t.Reason = cleanMessage(e.Reason)
	case "saved":
		if !t.started || !t.assigned || !strings.EqualFold(t.target, e.Output) || e.Workers != t.Cap {
			return invalidEvent
		}
		info, err := inspect(e.Output, false)
		if err != nil || info.Size() == 0 {
			return invalidEvent
		}
		for _, f := range t.Rows {
			if strings.EqualFold(f.Path, e.Output) || strings.EqualFold(f.Output, e.Output) {
				return invalidEvent
			}
		}
		t.Rows[t.next].Output = e.Output
		t.next++
		t.started = false
		t.assigned = false
		t.Index = -1
		t.Cap = 0
		t.Signal = ""
		t.Reason = "Archive verified"
	default:
		return invalidEvent
	}
	return nil
}

type diagnostic []byte

func (d *diagnostic) Write(b []byte) (int, error) {
	*d = append(*d, b[:min(len(b), 8192-len(*d))]...)
	return len(b), nil
}

// Run on a worker goroutine. Never kill the engine mid-archive. Even on a
// protocol error, drain stdout and wait for the child to close its outputs.
func run(program string, opts options, rows []item, out string, report func(state)) (result state) {
	t := tracker{state: state{Rows: slices.Clone(rows), Busy: true, Index: -1, Reason: "Checking selected files"}, options: opts, out: out}
	emit := func() { report(t.state.clone()) }
	emit()
	fail := func(err error) state {
		t.Busy = false
		t.Finished = false
		t.Cap = 0
		t.Signal = ""
		t.Problem = cleanMessage(err.Error())
		t.Reason = "Batch stopped"
		return t.state
	}
	var err error
	paths := make([]string, len(rows))
	for i, v := range rows {
		paths[i] = v.Path
	}
	t.Rows, err = selected(paths)
	if err != nil {
		t.Rows = slices.Clone(rows)
		return fail(err)
	}
	args, err := arguments(opts, t.Rows, out)
	if err != nil {
		return fail(err)
	}
	// The GUI starts this same binary with the archive subcommand. It never
	// discovers a separate executable or writes into its installation folder.
	cmd := exec.Command(program, args...)
	cmd.Dir = filepath.Dir(program)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000, HideWindow: true}
	var stderr diagnostic
	cmd.Stderr = &stderr
	raw, err := cmd.StdoutPipe()
	if err != nil {
		return fail(err)
	}
	if err = cmd.Start(); err != nil {
		return fail(err)
	}
	scanner := bufio.NewScanner(raw)
	scanner.Buffer(make([]byte, 4096), 512*1024)
	var protocol error
	for scanner.Scan() {
		line, ok := strings.CutPrefix(scanner.Text(), "ZCHIP ")
		if !ok || protocol != nil {
			continue
		}
		var e event
		if json.Unmarshal([]byte(line), &e) != nil || t.accept(e) != nil {
			protocol = invalidEvent
			continue
		}
		emit()
	}
	if scanner.Err() != nil {
		protocol = invalidEvent
		io.Copy(io.Discard, raw)
	}
	err = cmd.Wait()
	if protocol != nil {
		return fail(protocol)
	}
	if err != nil {
		if detail := cleanMessage(string(stderr)); detail != "" {
			return fail(errors.New(detail))
		}
		return fail(fmt.Errorf("Compression stopped (%v). Check available space and the selected files.", err))
	}
	if !t.Finished {
		return fail(invalidEvent)
	}
	t.Busy = false
	t.Reason = "All archives verified"
	return t.state
}
