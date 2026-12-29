//go:build windows && amd64

package archive

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQueue(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a & b%.bin")
	b := filepath.Join(root, "second µ.zip")
	pre := a + " - ZChip.zip"
	for _, f := range []string{a, b, pre} {
		writeTest(t, f, []byte(f))
	}
	paths := []string{a, b}
	if _, e := queueTargets([]string{a, a}, ""); e == nil {
		t.Fatal("duplicate")
	}
	if _, e := queueTargets([]string{a, root}, ""); e == nil {
		t.Fatal("directory")
	}
	if e := runQueue(context.Background(), []string{a, b + "missing"}, "", standard()); e == nil {
		t.Fatal("missing file")
	}
	planned, e := queueTargets(paths, "")
	require(t, e)
	if planned[0] != a+" - ZChip (2).zip" {
		t.Fatal(planned)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e := runQueue(ctx, paths, "", standard()); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	require(t, runQueue(context.Background(), paths, "", standard()))
	for _, p := range planned {
		_, e := os.Stat(p)
		require(t, e)
	}
	for _, p := range []string{a, b, pre} {
		x, e := os.ReadFile(p)
		require(t, e)
		if string(x) != p {
			t.Fatal("input changed")
		}
	}
	selected, e := readSelection(strings.NewReader("\"" + a + "\"\n" + b + "\n\n"))
	require(t, e)
	if len(selected) != 2 || selected[0] != a || selected[1] != b {
		t.Fatal(selected)
	}
	if _, e := readSelection(strings.NewReader(a)); e == nil {
		t.Fatal("EOF")
	}
}
