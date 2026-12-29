//go:build windows && amd64

package archive

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestSignals(t *testing.T) {
	for _, n := range []int{1, 2, 3, 4} {
		for name, factor := range map[string]int{"low": 1, "normal": 2, "high": 3} {
			a, max, e := admissionPlan(n, name)
			if e != nil || max != n*factor {
				t.Fatal(n, name, e, max)
			}
			for _, x := range a {
				if x != factor*n {
					t.Fatal(name, x)
				}
			}
		}
	}
	for _, n := range []int{0, 5} {
		if _, _, e := admissionPlan(n, "normal"); e == nil {
			t.Fatal(n)
		}
	}
	if _, _, e := admissionPlan(2, "unknown"); e == nil {
		t.Fatal("signal")
	}
	if _, e := checked("admission", 2, 0); e == nil {
		t.Fatal("invalid V14")
	}
}
func TestSignalsKeepEveryByte(t *testing.T) {
	fastReader = true
	defer func() { fastReader = false }()
	data := make([]byte, 22*131072+37)
	rand.New(rand.NewSource(157)).Read(data)
	for i := 0; i < 22; i += 3 {
		clear(data[i*131072 : (i+1)*131072])
	}
	d := t.TempDir()
	name := filepath.Join(d, "mixed.bin")
	writeTest(t, name, data)
	info, e := os.Stat(name)
	require(t, e)
	src := []entry{{"mixed.bin", name, info}}
	var expect []byte
	for _, mode := range []string{"normal", "high", "low", "ramp", "coil", "square", "short"} {
		for _, workers := range []int{2, 4} {
			cfg := standard()
			cfg.block = 131072
			cfg.tuned = true
			cfg.signal = mode
			cfg.route = "orbit"
			cfg.lanes = workers
			var buf bytes.Buffer
			r, e := pack(context.Background(), &buf, src, cfg)
			require(t, e)
			if r.PeakRunning > workers || r.PeakQueue > workers*3 || r.Plain == 0 {
				t.Fatal(r)
			}
			if runtime.GOMAXPROCS(0) >= workers && runtime.NumCPU() >= workers && r.Units != workers {
				t.Fatal(r)
			}
			if expect == nil {
				expect = bytes.Clone(buf.Bytes())
			}
			if !bytes.Equal(expect, buf.Bytes()) {
				t.Fatal(mode, workers, "archive changed")
			}
			z, e := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
			require(t, e)
			var x bytes.Buffer
			_, e = unpackEntry(context.Background(), bytes.NewReader(buf.Bytes()), z.File[0], &x, workers, make([]byte, 131072))
			require(t, e)
			if !bytes.Equal(data, x.Bytes()) {
				t.Fatal("bad data")
			}
			dst := filepath.Join(d, fmt.Sprintf("%s%d.zip", mode, workers))
			writeTest(t, dst, buf.Bytes())
			require(t, verify(context.Background(), dst, src))
			// Prove that corrupted on-disk payloads cannot pass the optimized ReadCloser.
			at, e := z.File[0].DataOffset()
			require(t, e)
			buf.Bytes()[at+1000] ^= 85
			writeTest(t, dst, buf.Bytes())
			if verify(context.Background(), dst, src) == nil {
				t.Fatal("corrupt")
			}
			require(t, os.Remove(dst))
		}
	}
	for _, mode := range []string{"mirror", "twist", "table", "center", "classic"} {
		cfg := standard()
		cfg.tuned = true
		cfg.route = mode
		cfg.lanes = 4
		cfg.block = 131072
		var buf bytes.Buffer
		_, e := pack(context.Background(), &buf, src, cfg)
		require(t, e)
		if mode == "table" && !reflect.DeepEqual(expect, buf.Bytes()) {
			t.Fatal("table mismatch")
		}
		z, e := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		require(t, e)
		rd, e := z.File[0].Open()
		require(t, e)
		b, e := io.ReadAll(rd)
		require(t, e)
		require(t, rd.Close())
		if !bytes.Equal(data, b) {
			t.Fatal(mode)
		}
	}
}
