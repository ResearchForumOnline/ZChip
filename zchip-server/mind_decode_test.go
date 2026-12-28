package main

import (
	"bytes"
	"math"
	"slices"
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

func TestMindDecodeAndValidationOnlyAgree(t *testing.T) {
	// Place every raw word in each lane of a full group and a short tail.
	// Earlier and later faults check the exact counter boundary on rejection.
	for raw := 0; raw < 1<<14; raw++ {
		payload := Recover14(uint16(raw))
		for lane := 4; lane < 11; lane++ {
			words := [11]uint16{Codewords[22], Codewords[11] ^ 3, Codewords[31], Codewords[8] ^ 1,
				Codewords[1], Codewords[27], Codewords[13], Codewords[4], Codewords[14], Codewords[19], Codewords[30]}
			words[lane] = uint16(raw)
			data := PackWords(words[:])
			original := bytes.Clone(data)
			want := AgentStatus{Valid: 10, Recovered: 5}
			n := len(words)
			if payload < 0 {
				n = lane
				want.Rejected++
			} else if !Valid14(uint16(raw)) {
				want.Recovered++
				want.Valid--
			}
			want.Valid += n - 2
			for _, output := range [][]int8{nil, make([]int8, len(words))} {
				stats := AgentStatus{Valid: 10, Recovered: 3}
				bad := checkMindWords(data, len(words), output, &stats)
				if stats != want || (payload < 0 && bad != lane) || (payload >= 0 && bad != -1) {
					t.Fatalf("raw %d lane %d: bad %d stats %+v want %+v", raw, lane, bad, stats, want)
				}
				if output != nil {
					for i, v := range output[:n] {
						if int(v) != Recover14(words[i])-16 {
							t.Fatalf("value changed at %d for raw %d lane %d", i, raw, lane)
						}
					}
					if slices.ContainsFunc(output[n:], func(x int8) bool { return x != 0 }) {
						t.Fatal("wrote past a rejected word")
					}
				}
				if !bytes.Equal(original, data) {
					t.Fatal("input changed")
				}
			}
		}
	}
}
