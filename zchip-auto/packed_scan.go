package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"fmt"
	"math"
)

// A byte per 14-bit input, per codebook. Zero is a strict match, 1..32
// identifies the recoverable payload plus one, and 255 is a rejection.
// Distance six keeps the radius-two neighbourhoods disjoint. The tests
// compare every entry with the independent scalar decoder in v14.go.
const packedReject = 255

// The normal production path uses the ZMath Code output. Regenerate
// from the repository root with go run ./release/maketables/main.go -write.
// Keep the separate construction below for recovery from damaged table data.
//
//go:embed codebooks.lut
var zmathStates []byte

const zmathStatesSHA = "51e2c4fae8d8088d080cefced4785562ec8b5c4b57cb73b7e0d3139e4368a60d"

var packedStates = loadPackedStates(zmathStates)

func loadPackedStates(data []byte) (states [2][1 << 14]byte) {
	if len(data) == 2*(1<<14) && fmt.Sprintf("%x", sha256.Sum256(data)) == zmathStatesSHA {
		copy(states[0][:], data[:1<<14])
		copy(states[1][:], data[1<<14:])
		return
	}
	for cb, book := range codebookTables {
		table := &states[cb]
		for w := range table {
			table[w] = packedReject
		}
		for p, word := range book {
			table[word] = 0
			for i := 0; i < 14; i++ {
				one := word ^ (1 << i)
				table[one] = byte(p + 1)
				for j := 0; j < i; j++ {
					table[one^(1<<j)] = byte(p + 1)
				}
			}
		}
	}
	return
}

// ScanPackedV14 reports the same word counters as UnpackWords followed by
// ScrubWords, without allocating a word slice or changing any input byte.
// Recovered counts words that can be recovered. Only ScrubPackedFile commits
// repairs. A raw stream has an exact byte count and zero high padding bits.
func ScanPackedV14(data []byte, wordCount int) (VaultCounters, error) {
	if err := checkPackedSize(data, wordCount); err != nil {
		return VaultCounters{}, err
	}
	return packedLayout{}.scan(data, wordCount, nil), nil
}

func packedSize(n int) (int, error) {
	if n < 0 || n > (math.MaxInt-7)/14 {
		return 0, fmt.Errorf("invalid packed word count %d", n)
	}
	return (n*14 + 7) / 8, nil
}

func checkPackedSize(data []byte, n int) error {
	want, err := packedSize(n)
	if err != nil {
		return err
	}
	if len(data) != want {
		return fmt.Errorf("expected %d bytes for %d packed words, got %d", want, n, len(data))
	}
	if bits := (n * 14) % 8; bits != 0 && data[want-1]>>bits != 0 {
		return fmt.Errorf("nonzero padding in packed stream")
	}
	return nil
}

// The zero layout is a uniform V14 stream. For v2, the caller validates row
// lengths and role map size once before scanning the file.
type packedLayout struct {
	rows  []int
	roles []byte
}

// scan expects checked sizes. If supplied, repaired must be a private copy
// of data. Only the bits of recoverable words are changed in the copy.
func (layout packedLayout) scan(data []byte, n int, repaired []byte) VaultCounters {
	var c VaultCounters
	if layout.rows == nil {
		scanPackedSpan(data, 0, n, CodebookV14, &c.ByCodebook[CodebookV14], repaired)
	} else {
		first := 0
		for i, length := range layout.rows {
			cb := int(layout.roles[i/8] >> (i % 8) & 1)
			scanPackedSpan(data, first, length, cb, &c.ByCodebook[cb], repaired)
			first += length
		}
	}
	for _, split := range c.ByCodebook {
		c.Valid += split.Valid
		c.Detected += split.Detected
		c.Recovered += split.Recovered
		c.Rejected += split.Rejected
	}
	return c
}

// Four 14-bit words occupy exactly seven bytes. Use a 64-bit load when
// another byte is available, ignoring its upper eight bits. Two 32-bit
// loads cover the final group without reading beyond the slice.
// Keep counter updates and repairs out of this hot loop. Inlining the
// group check into scanPackedSpan caused stack spills on amd64.
//
//go:noinline
func cleanPackedPrefix(groups []byte, table *[1 << 14]byte) int {
	_ = table[0] // Hoist the nil check out of the loop.
	clean := 0
	for len(groups) > 7 {
		v := binary.LittleEndian.Uint64(groups)
		if table[v&0x3fff]|table[(v>>14)&0x3fff]|table[(v>>28)&0x3fff]|table[(v>>42)&0x3fff] != 0 {
			return clean
		}
		groups = groups[7:]
		clean += 4
	}
	if len(groups) == 7 {
		lo := binary.LittleEndian.Uint32(groups)
		hi := binary.LittleEndian.Uint32(groups[3:])
		if table[lo&0x3fff]|table[(lo>>14)&0x3fff]|table[(hi>>4)&0x3fff]|table[hi>>18] == 0 {
			clean += 4
		}
	}
	return clean
}

// No group crosses a row boundary, even when the next row selects a
// different codebook. Partial groups are handled one word at a time.
func scanPackedSpan(data []byte, first, n, cb int, counts *CodebookCounters, repaired []byte) {
	counts.Valid += int64(n)
	end := first + n
	for first < end && first%4 != 0 {
		scanPackedWord(data, first, cb, counts, repaired)
		first++
	}
	limit := end &^ 3
	for first < limit {
		first += cleanPackedPrefix(data[first/4*7:limit/4*7], &packedStates[cb])
		if first == limit {
			break
		}
		for j := first; j < first+4; j++ {
			scanPackedWord(data, j, cb, counts, repaired)
		}
		first += 4
	}
	for ; first < end; first++ {
		scanPackedWord(data, first, cb, counts, repaired)
	}
}

// A word starts at bit 0, 6, 4 or 2 in its first byte. The middle two
// cases span three bytes. XORing just the changed bits keeps adjacent
// repairs intact even when words share a byte.
func scanPackedWord(data []byte, index, cb int, counts *CodebookCounters, repaired []byte) {
	pos := (index * 14) / 8
	shift := uint(index * 14 % 8)
	x := uint32(binary.LittleEndian.Uint16(data[pos:]))
	if shift > 2 {
		x |= uint32(data[pos+2]) << 16
	}
	word := (x >> shift) & 0x3fff
	state := packedStates[cb][word]
	if state == 0 {
		return
	}
	counts.Valid--
	counts.Detected++
	if state == packedReject {
		counts.Rejected++
		return
	}
	counts.Recovered++
	if repaired != nil {
		delta := (word ^ uint32(codebookTables[cb][state-1])) << shift
		repaired[pos] ^= byte(delta)
		repaired[pos+1] ^= byte(delta >> 8)
		if shift > 2 {
			repaired[pos+2] ^= byte(delta >> 16)
		}
	}
}
