// This is a conventional, known-erasure experiment. It does not read or
// write a recovery sidecar and does not participate in production recovery.
package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"errors"
)

const (
	blocks     = 256
	blockBytes = 64 << 10
)

// One coefficient for each little-endian pair of bytes. Bit zero represents
// the constant term. The m=16 polynomial is x^16 + x^12 + x^3 + x + 1.
func multiply(a, b uint16) (result uint16) {
	for b != 0 {
		if b&1 != 0 {
			result ^= a
		}
		high := a >> 15
		a <<= 1
		if high != 0 {
			a ^= 0x100b
		}
		b >>= 1
	}
	return result
}

func inverse(a uint16) uint16 {
	if a == 0 {
		panic("zero has no multiplicative inverse")
	}
	// a^(2^16 - 2) in the multiplicative group of the field.
	r := uint16(1)
	for exponent := 65534; exponent > 0; exponent >>= 1 {
		if exponent&1 != 0 {
			r = multiply(r, a)
		}
		a = multiply(a, a)
	}
	return r
}

// Linearity permits two byte lookups for a word times a fixed coefficient.
type product struct{ lo, hi [256]uint16 }
type tables [blocks]product

func (t *product) init(weight uint16) {
	for i := range t.lo {
		t.lo[i] = multiply(uint16(i), weight)
		t.hi[i] = multiply(uint16(i)<<8, weight)
	}
}

func products() *tables {
	t := new(tables)
	for i := range t {
		t[i].init(uint16(i + 1))
	}
	return t
}

func (t *product) add(dst, src []byte) {
	for i := 0; i < len(src); i += 2 {
		value := binary.LittleEndian.Uint16(dst[i:])
		value ^= t.lo[src[i]] ^ t.hi[src[i+1]]
		binary.LittleEndian.PutUint16(dst[i:], value)
	}
}

// A nil table denotes the independent XOR control. Both encoders use the
// production scanner's XOR primitive. Output is separate from all inputs.
func accumulate(t *tables, data [][]byte, parity []byte) {
	p, q := parity[:len(parity)/2], parity[len(parity)/2:]
	if t == nil {
		lanes := [2][]byte{p, q}
		for i, src := range data {
			if src != nil {
				lane := lanes[i%2]
				subtle.XORBytes(lane, lane, src)
			}
		}
		return
	}
	for i, src := range data {
		if src != nil {
			subtle.XORBytes(p, p, src)
			t[i].add(q, src)
		}
	}
}

var (
	errShape    = errors.New("invalid block or parity shape")
	errCount    = errors.New("expected one or two known erasures")
	errLane     = errors.New("both missing blocks use the same XOR lane")
	errMismatch = errors.New("inconsistent parity or reference digest")
)

func encode(t *tables, data [][]byte, parity []byte) error {
	if len(data) != blocks || len(parity) == 0 || len(parity) > 2*blockBytes || len(parity)%4 != 0 {
		return errShape
	}
	for _, src := range data {
		if len(src) != len(parity)/2 {
			return errShape
		}
	}
	clear(parity)
	accumulate(t, data, parity)
	return nil
}

// restore receives only the surviving slices, the two parity blocks and an
// independent reference digest. Missing positions must be explicitly nil.
// Unknown errors are outside the code's guarantee. Never return partial data.
func restore(t *tables, data [][]byte, parity []byte, want [32]byte) ([]byte, error) {
	if len(data) != blocks || len(parity) == 0 || len(parity) > 2*blockBytes || len(parity)%4 != 0 {
		return nil, errShape
	}
	width := len(parity) / 2
	var missing [2]int
	n := 0
	for i, src := range data {
		if src == nil {
			if n == 2 {
				return nil, errCount
			}
			missing[n] = i
			n++
		} else if len(src) != width {
			return nil, errShape
		}
	}
	if n == 0 {
		return nil, errCount
	}
	i, j := missing[0], missing[1]
	if t == nil && n == 2 && i%2 == j%2 {
		return nil, errLane
	}
	residual := append([]byte(nil), parity...)
	accumulate(t, data, residual)
	s, u := residual[:width], residual[width:]
	if t == nil {
		if i%2 == 1 {
			s, u = u, s
		}
	} else if n == 1 {
		// S = D_i. The unused second equation must agree with it.
		t[i].add(u, s)
	} else {
		// Solve D_i=(T + a_j S)/(a_i + a_j), then D_j=S + D_i.
		t[j].add(u, s)
		var divide product
		// The coefficient is its own product by 1. This keeps each
		// decoder paired with the exact weights used by its encoder.
		denominator := t[i].lo[1] ^ t[j].lo[1]
		if denominator == 0 {
			return nil, errShape
		}
		divide.init(inverse(denominator))
		for k := 0; k < width; k += 2 {
			x := divide.lo[u[k]] ^ divide.hi[u[k+1]]
			y := binary.LittleEndian.Uint16(s[k:]) ^ x
			binary.LittleEndian.PutUint16(s[k:], x)
			binary.LittleEndian.PutUint16(u[k:], y)
		}
	}
	if n == 1 {
		for _, b := range u {
			if b != 0 {
				return nil, errMismatch
			}
		}
	}
	reconstructed := make([]byte, 0, blocks*width)
	for k, src := range data {
		switch {
		case k == i:
			src = s
		case n == 2 && k == j:
			src = u
		}
		reconstructed = append(reconstructed, src...)
	}
	if sha256.Sum256(reconstructed) != want {
		return nil, errMismatch
	}
	return reconstructed, nil
}

// Each survivor is individually capacity-limited. It cannot be resliced
// to reveal a neighbouring block. Only known erasures are passed as nil.
func split(raw []byte) [][]byte {
	if len(raw) == 0 || len(raw) > blocks*blockBytes || len(raw)%(blocks*2) != 0 {
		return nil
	}
	width := len(raw) / blocks
	result := make([][]byte, blocks)
	for i := range result {
		off := i * width
		result[i] = raw[off : off+width : off+width]
	}
	return result
}
