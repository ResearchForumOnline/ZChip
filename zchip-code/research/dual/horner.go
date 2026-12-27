package main

import (
	"encoding/binary"
	"errors"
)

// The coefficient t is the polynomial x, represented by the integer 2.
// Carry flags land at bits 0,16,32,48. Multiplying those flags by 0x100b
// places a disjoint reduction polynomial into each flagged 16-bit lane.
// Mask before shifting the data so a carry cannot enter the next lane.
func timesTFour(v uint64) uint64 {
	const low = uint64(0x7fff7fff7fff7fff)
	const ones = uint64(0x0001000100010001)
	return ((v & low) << 1) ^ (((v >> 15) & ones) * 0x100b)
}

// Starting with P=Q=0 and processing positions in order makes the implicit
// coefficients of Q equal to t^(255-i). No multiplier table is required
// for this encoder. All loads use complete, little-endian byte slices.
func encodeHorner(data [][]byte, parity []byte) error {
	if len(data) != blocks || len(parity) == 0 || len(parity) > 2*blockBytes || len(parity)%4 != 0 {
		return errShape
	}
	width := len(parity) / 2
	for _, src := range data {
		if len(src) != width {
			return errShape
		}
	}
	clear(parity)
	for _, src := range data {
		p, q := parity[:width], parity[width:]
		for len(src) >= 8 {
			word := binary.LittleEndian.Uint64(src)
			p0 := binary.LittleEndian.Uint64(p)
			q0 := binary.LittleEndian.Uint64(q)
			binary.LittleEndian.PutUint64(p, p0^word)
			binary.LittleEndian.PutUint64(q, timesTFour(q0)^word)
			src, p, q = src[8:], p[8:], q[8:]
		}
		for len(src) > 0 {
			word := binary.LittleEndian.Uint16(src)
			p0 := binary.LittleEndian.Uint16(p)
			q0 := binary.LittleEndian.Uint16(q)
			binary.LittleEndian.PutUint16(p, p0^word)
			binary.LittleEndian.PutUint16(q, multiply(q0, 2)^word)
			src, p, q = src[2:], p[2:], q[2:]
		}
	}
	return nil
}

// Build a separate table for the untimed decoder. Weights use scalar
// multiplication rather than the four-symbol encoder recurrence.
func powers() (*tables, error) {
	tab := new(tables)
	seen := make(map[uint16]bool, blocks)
	weight := uint16(1)
	for i := blocks - 1; i >= 0; i-- {
		if weight == 0 || seen[weight] {
			return nil, errors.New("duplicate or zero coefficient")
		}
		seen[weight] = true
		tab[i].init(weight)
		weight = multiply(weight, 2)
	}
	return tab, nil
}

// The reference sum calculates all three parity allocations without the
// encoders, lookup tables or timesTFour. It includes every input symbol.
func referenceOutputs(data [][]byte) [3][]byte {
	width := len(data[0])
	var out [3][]byte
	for i := range out {
		out[i] = make([]byte, 2*width)
	}
	for i, src := range data {
		power := uint16(1)
		for j := i + 1; j < blocks; j++ {
			power = reference(power, 2)
		}
		base := (i % 2) * width
		for j := 0; j < width; j += 2 {
			v := uint16(src[j]) | uint16(src[j+1])<<8
			out[0][base+j] ^= src[j]
			out[0][base+j+1] ^= src[j+1]
			for k, a := range [2]uint16{uint16(i + 1), power} {
				q := reference(a, v)
				out[k+1][j] ^= src[j]
				out[k+1][j+1] ^= src[j+1]
				out[k+1][width+j] ^= byte(q)
				out[k+1][width+j+1] ^= byte(q >> 8)
			}
		}
	}
	return out
}

// Independent reference: form the carry-free polynomial product and
// reduce its high terms by long division, without encoder tables.
func reference(a, b uint16) uint16 {
	var p uint32
	for i := 0; i < 16; i++ {
		if b&(1<<i) != 0 {
			p ^= uint32(a) << i
		}
	}
	for i := 30; i >= 16; i-- {
		if p&(1<<i) != 0 {
			p ^= uint32(0x1100b) << (i - 16)
		}
	}
	return uint16(p)
}
