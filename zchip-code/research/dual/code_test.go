package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestField(t *testing.T) {
	tab := products()
	for i := range tab {
		for b := 0; b < 256; b++ {
			a := uint16(i + 1)
			if tab[i].lo[b] != reference(a, uint16(b)) || tab[i].hi[b] != reference(a, uint16(b)<<8) {
				t.Fatalf("weight %d byte %d", a, b)
			}
		}
	}
	// The XOR of any two distinct coefficients from 1..256 lies in 1..511.
	for d := uint16(1); d <= 511; d++ {
		if reference(d, inverse(d)) != 1 {
			t.Fatalf("denominator %d", d)
		}
	}
}

func TestAllSinglesAndPairs(t *testing.T) {
	raw := make([]byte, 2*blocks)
	var p, q, powerQ uint16
	powerTab, err := powers()
	if err != nil {
		t.Fatal(err)
	}
	var lanes [2]uint16
	for i := 0; i < blocks; i++ {
		x := uint16(40503*i + 0x83c7)
		binary.LittleEndian.PutUint16(raw[2*i:], x)
		p ^= x
		q ^= reference(x, uint16(i+1))
		power := uint16(1)
		for j := i + 1; j < blocks; j++ {
			power = reference(2, power)
		}
		if powerTab[i].lo[1] != power {
			t.Fatal("power sequence")
		}
		powerQ ^= reference(x, power)
		lanes[i%2] ^= x
	}
	tab := products()
	sum := sha256.Sum256(raw)
	words := split(raw)
	for k, scheme := range []*tables{nil, tab, powerTab} {
		parity := []byte{0xff, 0xff, 0xff, 0xff}
		if k == 2 {
			err = encodeHorner(words, parity)
		} else {
			err = encode(scheme, words, parity)
		}
		if err != nil {
			t.Fatal(err)
		}
		first, second := lanes[0], lanes[1]
		if k == 1 {
			first, second = p, q
		}
		if k == 2 {
			first, second = p, powerQ
		}
		if binary.LittleEndian.Uint16(parity) != first || binary.LittleEndian.Uint16(parity[2:]) != second {
			t.Fatal("wrong parity")
		}
		baseline := bytes.Clone(parity)
		single, exact, refused := 0, 0, 0
		for i := 0; i < blocks; i++ {
			old := words[i]
			words[i] = nil
			repaired, err := restore(scheme, words, parity, sum)
			if err != nil || !bytes.Equal(repaired, raw) {
				t.Fatalf("method %d single %d: %v", k, i, err)
			}
			single++
			for j := i + 1; j < blocks; j++ {
				prev := words[j]
				words[j] = nil
				repaired, err := restore(scheme, words, parity, sum)
				switch {
				case scheme == nil && i%2 == j%2:
					if repaired != nil || err != errLane {
						t.Fatalf("accepted collision %d %d", i, j)
					}
					refused++
				default:
					if err != nil || !bytes.Equal(repaired, raw) {
						t.Fatalf("method %d pair %d %d: %v", k, i, j, err)
					}
					exact++
				}
				words[j] = prev
			}
			words[i] = old
		}
		if single != 256 || exact != [3]int{16384, 32640, 32640}[k] || refused != [3]int{16256, 0, 0}[k] {
			t.Fatalf("counts %d %d %d", single, exact, refused)
		}
		if !bytes.Equal(baseline, parity) || sha256.Sum256(raw) != sum {
			t.Fatal("changed input")
		}
		t.Logf("method %d single exact=%d double exact=%d double refused=%d", k, single, exact, refused)
	}
}

func TestRejectsAndReference(t *testing.T) {
	for _, scheme := range []*tables{nil, products()} {
		raw := make([]byte, blocks*10)
		for i := range raw {
			raw[i] = byte(i*29 + 3)
		}
		view := split(raw)
		parity := make([]byte, 20)
		if err := encode(scheme, view, parity); err != nil {
			t.Fatal(err)
		}
		original := sha256.Sum256(raw)
		reject := func(data [][]byte, p []byte, hash [32]byte, want error) {
			t.Helper()
			if got, err := restore(scheme, data, p, hash); got != nil || err != want {
				t.Fatalf("got %d bytes, %v, want nil, %v", len(got), err, want)
			}
		}
		reject(view, parity, original, errCount)
		reject(view[1:], parity, original, errShape)
		reject(view, nil, original, errShape)
		reject(view, parity[:19], original, errShape)
		view[0] = view[0][:0]
		reject(view, parity, original, errShape)
		view[0] = nil
		if err := encode(scheme, view, parity); err != errShape {
			t.Fatal("encoded absent source")
		}
		reject(view, parity, [32]byte{}, errMismatch)
		changed := bytes.Clone(parity)
		changed[len(changed)-1] ^= 1
		reject(view, changed, original, errMismatch)
		view[1] = nil
		reject(view, changed, original, errMismatch)
		view[13] = bytes.Clone(view[13])
		view[13][4] ^= 1
		reject(view, parity, original, errMismatch)
		view[2] = nil
		reject(view, parity, original, errCount)
	}
}

type traceReader struct {
	t     *testing.T
	calls int
	short bool
}

func (r *traceReader) ReadAt(dst []byte, off int64) (int, error) {
	if len(dst) != 131072 || off != int64(r.calls)*124*65536 || r.calls >= 128 {
		r.t.Fatalf("unexpected read %d at %d", len(dst), off)
	}
	if r.short {
		return len(dst) - 1, io.ErrUnexpectedEOF
	}
	dst[0] = byte(2 * r.calls)
	dst[blockBytes] = byte(2*r.calls + 1)
	r.calls++
	return len(dst), nil
}

func TestBoundedLaneRead(t *testing.T) {
	g := layout(sampleBytes)
	if g != (geometry{30130932032, 459762, 29, 15854, 124}) {
		t.Fatal(g)
	}
	src := &traceReader{t: t}
	raw, err := readPair(src, g)
	if err != nil || src.calls != 128 || len(raw) != 16777216 {
		t.Fatal(src.calls, len(raw), err)
	}
	for i, part := range split(raw) {
		if part[0] != byte(i) || len(part) != blockBytes || cap(part) != blockBytes {
			t.Fatalf("block %d", i)
		}
	}
	if bad, err := readPair(&traceReader{t: t, short: true}, g); bad != nil || err == nil {
		t.Fatal("accepted short read")
	}
	file := filepath.Join(t.TempDir(), "small.gguf")
	if err := os.WriteFile(file, []byte("GGUF"), 0600); err != nil {
		t.Fatal(err)
	}
	if bad, _, err := sample(file); bad != nil || err == nil {
		t.Fatal("unexpected model size accepted")
	}
}
