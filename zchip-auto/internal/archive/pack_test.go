//go:build windows && amd64

package archive

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"slices"

	"testing"
)

func require(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func writeTest(t *testing.T, path string, b []byte) {
	t.Helper()
	require(t, os.WriteFile(path, b, 0600))
}

func TestOffsets(t *testing.T) {
	for _, size := range []int{4 * probeWidth, 131072, 1048593, 8388608} {
		for _, policy := range []strategy{even, spiral, coupled, reverse, mixed} {
			for i := 0; i < 80; i++ {
				for a := 0; a < 4; a++ {
					v, err := offset(policy, i, a, size)
					require(t, err)
					if v < a*size/4 || v+probeWidth > (a+1)*size/4 {
						t.Fatal("boundary")
					}
				}
			}
		}
	}
	bad := phaseROM[0][0] ^ 1
	if _, e := checked("probe_offset", 131072, probeWidth, 0, 12000, bad); e == nil {
		t.Fatal("wrong V14 accepted")
	}
}
func TestBoundaries(t *testing.T) {
	dir := t.TempDir()
	rng := rand.New(rand.NewSource(32))
	var data [][]byte
	var items []entry
	for i, n := range []int{0, 1, 2, 3, 17, 65534, 65535, 65536, 131071, 131072, 131073, 262144, 262145, 524287, 524288, 524289, 1048576} {
		b := make([]byte, n)
		rng.Read(b)
		if i%2 == 0 {
			for k := 3; k < n; k++ {
				b[k] = b[k%3]
			}
		}
		if i == 15 {
			clear(b[131072:262144])
		}
		path := filepath.Join(dir, fmt.Sprintf("é-%d.raw", i))
		writeTest(t, path, b)
		info, err := os.Stat(path)
		require(t, err)
		items = append(items, entry{filepath.Base(path), path, info})
		data = append(data, b)
	}
	for _, policy := range []strategy{allDeflate, even, spiral, coupled, reverse, mixed} {
		var gold []byte
		for _, units := range []int{1, 2, 4} {
			cfg := standard()
			cfg.block = 131072
			cfg.policy = policy
			cfg.lanes = units
			cfg.level = 1
			var out bytes.Buffer
			r, err := pack(context.Background(), &out, items, cfg)
			require(t, err)
			if r.Entries != len(items) || policy != allDeflate && r.Plain == 0 {
				t.Fatal("expected block mix")
			}
			if units == 1 {
				gold = out.Bytes()
			} else if !bytes.Equal(gold, out.Bytes()) {
				t.Fatal("changed archive")
			}
			raw := bytes.NewReader(out.Bytes())
			z, err := zip.NewReader(raw, int64(out.Len()))
			require(t, err)
			for i, file := range z.File {
				var read bytes.Buffer
				_, err = unpackEntry(context.Background(), raw, file, &read, units, make([]byte, 8192))
				require(t, err)
				if !bytes.Equal(read.Bytes(), data[i]) {
					t.Fatalf("mismatch %d", i)
				}
			}
		}
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
func TestFailures(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "input.bin")
	data := make([]byte, 2<<20)
	rand.New(rand.NewSource(6)).Read(data)
	writeTest(t, in, data)
	dest := filepath.Join(dir, "out.zip")
	cfg := standard()
	items, err := collect(context.Background(), []string{in}, dest)
	require(t, err)
	if _, e := pack(context.Background(), failWriter{}, items, cfg); e == nil {
		t.Fatal("write error lost")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := publishLocal(ctx, []string{in}, dest, cfg, true); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	if _, e := collect(context.Background(), []string{dir}, dest); e == nil {
		t.Fatal("output inside input")
	}
	if _, e := collect(context.Background(), []string{in, in}, dest); e == nil {
		t.Fatal("duplicate")
	}
	_, err = publishLocal(context.Background(), []string{in}, dest, cfg, true)
	require(t, err)
	if _, e := publishLocal(context.Background(), []string{in}, dest, cfg, true); !errors.Is(e, os.ErrExist) {
		t.Fatal("overwrite")
	}
	buf, err := os.ReadFile(dest)
	require(t, err)
	z, err := zip.NewReader(bytes.NewReader(buf), int64(len(buf)))
	require(t, err)
	item := z.File[0]
	table, err := index(item)
	require(t, err)
	if len(table) != 2 {
		t.Fatal("missing map")
	}
	copyFile := *item
	copyFile.Extra = slices.Clone(item.Extra)
	copyFile.Extra[len(copyFile.Extra)-1] ^= 1
	if _, e := index(&copyFile); e == nil {
		t.Fatal("bad table accepted")
	}
	pos, e := item.DataOffset()
	require(t, e)
	buf[int(pos)+550] ^= 1
	broken := filepath.Join(dir, "broken.zip")
	writeTest(t, broken, buf)
	if e := verify(context.Background(), broken, items); e == nil {
		t.Fatal("corrupted archive accepted")
	}
	leftovers, e := filepath.Glob(filepath.Join(dir, ".zchip-*"))
	require(t, e)
	if len(leftovers) > 0 {
		t.Fatal("staging artifacts", leftovers)
	}
}
func TestCorruptMap(t *testing.T) {
	ctx := context.Background()
	folder := t.TempDir()
	source := filepath.Join(folder, "project.txt")
	b := bytes.Repeat([]byte("update weights in memory\n"), 110500)
	writeTest(t, source, b)
	target := filepath.Join(folder, "original.zip")
	items, err := collect(ctx, []string{source}, target)
	require(t, err)
	_, err = publishLocal(ctx, []string{source}, target, standard(), true)
	require(t, err)
	record, err := os.ReadFile(target)
	require(t, err)
	i := bytes.LastIndex(record, magic)
	if i < 0 {
		t.Fatal("no map")
	}
	// Keep the overall compressed size unchanged but move one part boundary.
	a := record[i+len(magic)+4:]
	binary.LittleEndian.PutUint32(a, binary.LittleEndian.Uint32(a)+1)
	binary.LittleEndian.PutUint32(a[4:], binary.LittleEndian.Uint32(a[4:])-1)
	bad := filepath.Join(folder, "bad-map.zip")
	writeTest(t, bad, record)
	if e := verify(ctx, bad, items); e == nil {
		t.Fatal("part map checksum missing")
	}
}
func TestAuto(t *testing.T) {
	for _, v := range [][3]int64{{1, 30000000, 1}, {2, 6000000, 2}, {3, 9000000, 2}, {4, 5999999, 2}, {4, 6000000, 4}, {8, 6000000, 4}, {64, 0, 2}} {
		got, e := checked("worker_cap", v[0], v[1])
		require(t, e)
		if int64(got) != v[2] {
			t.Fatal("unexpected worker cap", got, v)
		}
	}
}
