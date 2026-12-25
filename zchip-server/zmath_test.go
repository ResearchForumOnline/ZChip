package main

import (
	"crypto/sha256"
	"fmt"
	"testing"
)

func TestEmbeddedZMathTables(t *testing.T) {
	if len(zmathStates) != 32768 || fmt.Sprintf("%x", sha256.Sum256(zmathStates)) != zmathStatesSHA {
		t.Fatal("rebuild codebooks.lut with ZMath Code")
	}
	damaged := append([]byte(nil), zmathStates...)
	damaged[0] ^= 1
	if loadPackedStates(damaged) != packedStates || loadPackedStates(nil) != packedStates {
		t.Fatal("fallback data disagrees with ZMath Code")
	}
	for cb := 0; cb < 2; cb++ {
		for w, state := range packedStates[cb] {
			if state != zmathStates[cb*16384+w] {
				t.Fatal("lookup mismatch")
			}
		}
	}
}
