//go:build windows && amd64

package archive

import (
	"archive/zip"
	"context"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

// Compile with go test -c and place the test executable next to the same
// pinned DLL that is included in the Windows portable package.
func TestNativeReadbackRoutes(t *testing.T) {
	proc, err := verifiedReader()
	require(t, err)
	if proc == nil {
		t.Skip("run beside the pinned verification library")
	}
	require(t, proc.Dll.Release())
	if availableRAM() < minMemory {
		t.Skip("native route is disabled when available memory is low")
	}
	oldFast, oldCheck, oldStream := fastReader, nativeCheck, nativeStream
	defer func() { fastReader, nativeCheck, nativeStream = oldFast, oldCheck, oldStream }()
	fastReader, nativeCheck, nativeStream = true, true, true
	for _, test := range []struct {
		name              string
		length            int
		random            bool
		bounded, streamed int
	}{
		{"tiny", 65537, false, 0, 0},
		{"small", 1 << 20, true, 1, 0},
		{"both buffers fit", 4 << 20, false, 1, 0},
		{"combined limit", 4 << 20, true, 0, 1},
		{"large output", (8 << 20) + 1, false, 0, 1},
		{"large input", 13 << 20, true, 0, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "job.dat")
			output := filepath.Join(dir, "result.zip")
			payload := make([]byte, test.length)
			if test.random {
				_, err := rand.New(rand.NewSource(916)).Read(payload)
				require(t, err)
			}
			writeTest(t, input, payload)
			ctx := context.Background()
			items, err := collect(ctx, []string{input}, output)
			require(t, err)
			r, err := publishLocal(ctx, []string{input}, output, standard(), true)
			require(t, err)
			if r.NativeVerified != test.bounded || r.StreamVerified != test.streamed {
				t.Fatalf("verification route got %d,%d", r.NativeVerified, r.StreamVerified)
			}
			z, err := zip.OpenReader(output)
			require(t, err)
			offset, err := z.File[0].DataOffset()
			require(t, err)
			index := offset + int64(z.File[0].CompressedSize64)/2
			require(t, z.Close())
			damaged, err := os.ReadFile(output)
			require(t, err)
			damaged[index] ^= 1
			writeTest(t, output, damaged)
			if verify(ctx, output, items) == nil {
				t.Fatal("damaged output accepted")
			}
		})
	}
}

func TestBoundedReadback(t *testing.T) {
	for _, sizes := range []struct {
		raw, packed     uint64
		oneShot, sliced bool
	}{
		{0, 0, false, false},
		{lowRead - 1, 1111, false, false},
		{lowRead, 0, false, false},
		{lowRead, 1, true, false},
		{4 << 20, 4 << 20, true, false},
		{4 << 20, 4<<20 + 1, false, true},
		{10000000, 100000, false, true},
		{10000000, 100001, true, false},
		{10000000, 8499999, true, false},
		{10000000, 8500000, false, true},
		{32 << 20, 16 << 20, true, false},
		{32 << 20, 16<<20 + 1, false, true},
		{highRead, 256, false, true},
		{1 << 32, 1 << 24, false, true},
		{^uint64(0), ^uint64(0), false, true},
	} {
		f := &zip.File{FileHeader: zip.FileHeader{Method: zip.Deflate, UncompressedSize64: sizes.raw, CompressedSize64: sizes.packed}}
		if eligible(f) != sizes.oneShot || incremental(f) != sizes.sliced {
			t.Fatalf("wrong reader for %+v", sizes)
		}
		f.Method = zip.Store
		if eligible(f) || incremental(f) {
			t.Fatal("deflate reader used for stored data")
		}
	}
}

func TestReadbackBoundariesWithZMath(t *testing.T) {
	for raw := int64(lowRead); raw < 8<<20; raw += 8191 {
		for delta := int64(-1); delta <= 1; delta++ {
			encoded := (8 << 20) - raw + delta
			got, err := checked("bounded_readback", raw, encoded)
			expect := encoded > 0 && (delta <= 0 || (100*encoded > raw && 100*encoded < 85*raw))
			if err != nil || (got == 1) != expect {
				t.Fatalf("budget mismatch at %d/%d", raw, encoded)
			}
		}
	}
	if _, err := checked("bounded_readback", -1, 5); err == nil {
		t.Fatal("accepted negative sizes")
	}
}
