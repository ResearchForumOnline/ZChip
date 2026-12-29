//go:build windows && amd64

package zipui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
)

func scratch(t *testing.T) string { return t.TempDir() }
func writeNew(t *testing.T, name string, body []byte) {
	t.Helper()
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Write(body)
	if e := f.Close(); e != nil {
		t.Fatal(e)
	}
	if err != nil {
		t.Fatal(err)
	}
}
func TestPicker(t *testing.T) {
	data, _ := syscall.UTF16FromString("F:\\first file.txt")
	data = append(data, 0)
	if got, err := parseChoice(data); err != nil || !slices.Equal(got, []string{"F:\\first file.txt"}) {
		t.Fatalf("%v %v", got, err)
	}
	parts := func(ss ...string) []uint16 {
		var b []uint16
		for _, s := range ss {
			x, _ := syscall.UTF16FromString(s)
			b = append(b, x...)
		}
		return append(b, 0)
	}
	files, err := parseChoice(parts("F:\\stuff", "something & more.txt", "文字.bin"))
	if err != nil || !slices.Equal(files, []string{"F:\\stuff\\something & more.txt", "F:\\stuff\\文字.bin"}) {
		t.Fatalf("%v %v", files, err)
	}
	for _, bad := range [][]uint16{nil, {0}, data[:len(data)-1], parts("F:\\stuff", "..\\other"), parts("F:\\stuff", "D:\\foo")} {
		if _, err := parseChoice(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	for _, bad := range []string{"foo", "F:/malformed", "F:bar", "F:\\a\\..\\b", "F:\\con", "F:\\a:stream", "\\\\?\\F:\\b", "\\\\host\\share\\file"} {
		if validPath(bad) {
			t.Fatalf("accepted %q", bad)
		}
	}
}
func TestArguments(t *testing.T) {
	in := []item{{Path: "F:\\test & more 文字.dat"}}
	for _, o := range []options{{}, {Workers: 2}, {Workers: 4, Stream: true}} {
		args, err := arguments(o, in, "")
		if err != nil || len(args) < 5 || args[0] != "archive" || args[1] != "-events" || args[2] != "-workers" || args[3] != fmt.Sprint(o.Workers) || args[len(args)-1] != in[0].Path || slices.Contains(args, "-low-memory") != o.Stream {
			t.Fatalf("%v %v", args, err)
		}
	}
	if _, err := arguments(options{Workers: 1}, in, ""); err == nil {
		t.Fatal("unsupported mode")
	}
}
func TestEventsAndRetries(t *testing.T) {
	d := scratch(t)
	f := filepath.Join(d, "first file")
	z := f + ".zip"
	writeNew(t, z, []byte("saved fixture"))
	rows := []item{{Path: f}, {Path: f + " 2"}}
	tr := tracker{state: state{Rows: rows, Index: -1}}
	e := event{Index: 1, Total: 2, File: f, Output: z}
	e.Event = "saved"
	if tr.accept(e) == nil {
		t.Fatal("saved before start")
	}
	e.Event = "start"
	if err := tr.accept(e); err != nil {
		t.Fatal(err)
	}
	if tr.accept(e) == nil {
		t.Fatal("duplicate start")
	}
	e.Event = "mode"
	for _, w := range []int{2, 2, 4, 4, 2} {
		e.Workers = w
		if err := tr.accept(e); err != nil {
			t.Fatal(err)
		}
	}
	if tr.Cap != 2 || tr.Changes != 2 || tr.Rows[0].Switches != 2 || tr.Rows[0].First != 2 || tr.Rows[0].Last != 2 {
		t.Fatal(tr)
	}
	e.Workers = 3
	if tr.accept(e) == nil {
		t.Fatal("bad cap")
	}
	e.Workers = 2
	e.Event = "saved"
	e.Output = f + ".other.zip"
	if tr.accept(e) == nil {
		t.Fatal("missing zip")
	}
	e.Output = z
	if err := tr.accept(e); err != nil {
		t.Fatal(err)
	}
	if tr.Cap != 0 || tr.count() != 1 || tr.accept(e) == nil {
		t.Fatal("incorrect saved state")
	}
	if tr.accept(event{Event: "done", Index: 2, Total: 2}) == nil {
		t.Fatal("early done")
	}
	pending, ids := pendingRows(tr.Rows)
	if len(pending) != 1 || pending[0].Path != f+" 2" {
		t.Fatal("partial retry would reprocess original")
	}
	merged := mergeProgress(tr.Rows, ids, state{Rows: pending, Index: 0})
	if merged.Index != 1 || merged.Rows[0].Output != z {
		t.Fatal("lost earlier archive")
	}
}
func TestAdaptiveSixEvents(t *testing.T) {
	d := scratch(t)
	f := filepath.Join(d, "schedule.bin")
	z := f + ".zip"
	writeNew(t, z, []byte("saved fixture"))
	fresh := func(maximum int) tracker {
		return tracker{options: options{Workers: maximum}, state: state{Rows: []item{{Path: f}}, Index: -1}}
	}
	initial := event{Event: "start", Index: 1, Total: 1, File: f, Output: z}
	tr := fresh(0)
	if err := tr.accept(initial); err != nil {
		t.Fatal(err)
	}
	mode := initial
	mode.Event = "mode"
	for i, n := range []int{2, 4, 6, 4, 2} {
		mode.Workers = n
		if err := tr.accept(mode); err != nil {
			t.Fatal(err)
		}
		if tr.Cap != n || tr.Changes != i {
			t.Fatalf("limit %d at %d: %+v", n, i, tr)
		}
		mode.Signal = "normal"
		if tr.accept(mode) != nil || tr.Changes != i {
			t.Fatal("signal repeat must not be treated as a switch")
		}
	}
	if tr.Rows[0].First != 2 || tr.Rows[0].Last != 2 || tr.Rows[0].Switches != 4 || peakLimit(tr.Rows) != 6 {
		t.Fatal(tr)
	}
	for _, n := range []int{-1, 0, 3, 5, 7, 8, 100} {
		mode.Workers = n
		if tr.accept(mode) == nil || tr.Cap != 2 || tr.Changes != 4 || peakLimit(tr.Rows) != 6 {
			t.Fatalf("bad limit %d changed the state", n)
		}
	}
	mode.Workers = 6
	for _, bad := range []event{{Event: "mode", Index: 2, Total: 1, Workers: 6, File: f, Output: z}, {Event: "mode", Index: 1, Total: 1, Workers: 6, File: f, Output: z + ".bad"}, {Event: "mode", Index: 1, Total: 1, Workers: 6, File: f + "bad", Output: z}, {Event: "saved", Index: 1, Total: 1, Workers: 6, File: f, Output: z}} {
		if tr.accept(bad) == nil || tr.Cap != 2 || tr.count() != 0 {
			t.Fatalf("inconsistent update accepted: %+v", bad)
		}
	}
	mode.Event = "saved"
	mode.Workers = 2
	if tr.accept(mode) != nil || tr.accept(event{Event: "done", Index: 1, Total: 1}) != nil || tr.Cap != 0 || peakLimit(tr.Rows) != 6 || tr.Changes != 4 {
		t.Fatal("lost peak after save")
	}
	t.Log("automatic 2/4/6/4/2, 4 switches, retained peak 6")
	for _, maximum := range []int{2, 4} {
		fixed := fresh(maximum)
		if fixed.accept(initial) != nil {
			t.Fatal("fixed start")
		}
		mode.Event = "mode"
		mode.Workers = 6
		if fixed.accept(mode) == nil || fixed.Cap != 0 {
			t.Fatalf("six accepted with fixed maximum %d", maximum)
		}
	}
	if _, err := arguments(options{Workers: 6}, tr.Rows, ""); err == nil {
		t.Fatal("exposed manual six")
	}
}
