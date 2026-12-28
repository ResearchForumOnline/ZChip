package mind14

import (
	"crypto/sha256"
	"fmt"
	"math"
	"testing"
)

func TestEmbeddedTableAndDamageFallback(t *testing.T) {
	if len(embedded) != words || fmt.Sprintf("%x", sha256.Sum256(embedded)) != digest {
		t.Fatal("regenerate the Mind table with release/maketables")
	}
	var strict [words]int16
	var states [words]byte
	var tally [256]int
	for w, tag := range embedded {
		tally[tag]++
		strict[w] = -1
		switch {
		case tag < 32:
			strict[w] = int16(tag)
		case tag < 64:
			states[w] = tag - 31
		case tag == rejected:
			states[w] = rejected
		default:
			t.Fatalf("invalid state %d", tag)
		}
	}
	for p := 0; p < 32; p++ {
		if tally[p] != 1 || tally[32+p] != 105 {
			t.Fatalf("wrong population for payload %d", p)
		}
	}
	got := New(&strict, &states)
	if got.tags != (*[words]byte)(embedded) {
		t.Fatal("normal path did not use embedded ZMath table")
	}
	damaged := append([]byte(nil), embedded...)
	damaged[0] ^= 1
	for _, input := range [][]byte{nil, damaged, embedded[:words-1]} {
		if backup := load(input, &strict, &states); *backup.tags != *got.tags {
			t.Fatal("fallback disagrees with generated decoder")
		}
	}
}

func TestMalformedCountsDoNotReadOrWrite(t *testing.T) {
	d := New(new([words]int16), new([words]byte))
	for _, tc := range []struct{ n, bytes, output int }{
		{-1, 0, 0}, {math.MaxInt, 0, 0}, {1, 0, 1}, {4, 6, 4}, {4, 8, 4}, {4, 7, 3},
	} {
		if v, r, ok := d.Decode(make([]byte, tc.bytes), tc.n, make([]int8, tc.output)); ok || v != 0 || r != 0 {
			t.Fatalf("unexpected decode for %+v", tc)
		}
	}
	if v, r, ok := d.Decode(nil, 0, nil); !ok || v != 0 || r != 0 {
		t.Fatal("empty input")
	}
}
