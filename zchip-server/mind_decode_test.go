package main

import (
	"math"
	"testing"
)

func TestMindDecodeEveryInput(t *testing.T) {
	for v := 0; v < 16384; v++ {
		words := [9]uint16{Codewords[0], Codewords[15], Codewords[31], Codewords[20], Codewords[1], Codewords[9], Codewords[17], Codewords[3], Codewords[0]}
		i := 4 + v%5
		words[i] = uint16(v)
		var stats AgentStatus
		var out [9]int8
		rejected := unpackMind(PackWords(words[:]), out[:], &stats)
		payload := Recover14(uint16(v))
		if payload < 0 {
			if rejected != i || stats.Valid != i || stats.Rejected != 1 {
				t.Fatalf("unexpected rejection for %d", v)
			}
		} else {
			if rejected != -1 || int(out[i]) != payload-16 || stats.Valid+stats.Recovered != 9 || out[0] != -16 || out[2] != 15 {
				t.Fatalf("word %d: %v %+v", v, out, stats)
			}
			if (stats.Recovered == 0) != ValidFor(CodebookV14, uint16(v)) {
				t.Fatalf("wrong class for %d", v)
			}
			vals := expandRows(out[:], []float32{0.5, 1, 0.8125})
			for j, w := range words {
				want := float32(Recover14(w)-16) * []float32{0.5, 1, 0.8125}[j/3]
				if math.Float32bits(vals[j]) != math.Float32bits(want) {
					t.Fatalf("scale mismatch %d", v)
				}
			}
		}
	}
}
