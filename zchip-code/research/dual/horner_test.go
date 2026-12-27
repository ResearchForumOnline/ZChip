package main

import (
	"bytes"
	"crypto/sha256"
	"math/bits"
	"testing"
)

// Every 16-bit input in every lane. Adjacent values have distinct carry
// patterns, including complementary high bits and low and high runs of ones.
func TestFourLaneFieldStep(t *testing.T) {
	for n := 0; n < 65536; n++ {
		x := uint16(n)
		var v, want uint64
		for j, y := range []uint16{x, ^x, x ^ 0x8000, bits.Reverse16(x)} {
			v |= uint64(y) << (16 * j)
			want |= uint64(reference(y, 2)) << (16 * j)
		}
		if got := timesTFour(v); got != want {
			t.Fatalf("input %x, got %x, want %x", v, got, want)
		}
	}
}

func TestHornerTailsAndChecks(t *testing.T) {
	tab, err := powers()
	if err != nil {
		t.Fatal(err)
	}
	for _, width := range []int{2, 4, 6, 8, 10, 12, 14, 16, 18, 98, 1024} {
		raw := make([]byte, blocks*width+1)[1:] // deliberately unaligned
		for i := range raw {
			raw[i] = byte(i*43 + i/7 + 63)
		}
		base := sha256.Sum256(raw)
		view := split(raw)
		ref := referenceOutputs(view)
		guard := bytes.Repeat([]byte{0xA5}, width*2+2)
		pq := guard[1 : len(guard)-1]
		if err := encodeHorner(view, pq); err != nil || !bytes.Equal(pq, ref[2]) || guard[0] != 0xA5 || guard[len(guard)-1] != 0xA5 || sha256.Sum256(raw) != base {
			t.Fatalf("width %d", width)
		}
		view[1], view[255] = nil, nil
		got, err := restore(tab, view, pq, base)
		if err != nil || !bytes.Equal(got, raw) {
			t.Fatalf("restore width %d", width)
		}
		pq[width] ^= 1
		if bad, err := restore(tab, view, pq, base); err != errMismatch || bad != nil {
			t.Fatal("wrong parity accepted")
		}
		if err := encodeHorner(view, pq); err != errShape {
			t.Fatal("accepted missing input")
		}
		view[54] = nil
		if bad, err := restore(tab, view, pq, base); err != errCount || bad != nil {
			t.Fatal("accepted three erasures")
		}
		if err := encodeHorner(split(raw), pq[1:]); err != errShape {
			t.Fatal("accepted short output")
		}
	}
	t.Logf("power coefficients at positions 0, 2 and 255: %04x %04x %04x", tab[0].lo[1], tab[2].lo[1], tab[255].lo[1])
}
