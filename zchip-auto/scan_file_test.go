package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestStreamScanAcrossBoundary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "model.bin")
	ws := make([]uint16, (1<<20)+5)
	for i := range ws {
		ws[i] = Codewords[i%32]
	}
	ws[(1<<20)-1] ^= 3
	ws[1<<20] ^= 1
	ws[len(ws)-1] ^= 7
	packed := PackWords(ws)
	if err := os.WriteFile(path, packed, 0600); err != nil {
		t.Fatal(err)
	}
	want := ScrubWords(ws)
	want.Files = 1
	want.Bytes = int64(len(packed))
	got, err := ScanPackedFile(path, len(ws))
	if err != nil || got != want {
		t.Fatalf("got %+v, %v vs %+v", got, err, want)
	}
	if b, e := os.ReadFile(path); e != nil || !bytes.Equal(b, packed) {
		t.Fatal("scan changed the file")
	}
	for _, n := range []int{-1, 0, len(ws) - 1, len(ws) + 1} {
		if _, e := ScanPackedFile(path, n); e == nil {
			t.Fatal("invalid length accepted", n)
		}
	}
	packed[len(packed)-1] |= 128
	if e := os.WriteFile(path, packed, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := ScanPackedFile(path, len(ws)); e == nil {
		t.Fatal("invalid padding accepted")
	}
}
