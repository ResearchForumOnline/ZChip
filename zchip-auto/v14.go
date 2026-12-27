package main

// V14 codebook and word operations.
//
// The 32-word table is Brady's V14 codebook (ZMath Code codebook.go,
// Quantum Seal V, CC BY 4.0 — see ZMath-Code/NOTICE). This file mirrors
// the semantics of his valid14 / recover14 exactly:
//
//   - a word is a 14-bit value; payloads are indices 0..31 into Codewords;
//   - strict decode accepts only words that are in the table;
//   - recover14 returns the payload of the (unique, because the minimum
//     distance is six) codeword within two bit flips, else -1.
//
// ZCMIND14 uses zchip-offset16 (payload = value + 16). ZMath pack5 uses
// zmath-twos5 (payload = value & 31). Both assign all 32 V14 words, so
// the word alone cannot identify the signed convention.

import "math/bits"

// Codewords is Brady's V14 table, payload index -> 14-bit word.
var Codewords = [32]uint16{
	0b00111000101101, 0b01110001011001, 0b01100010110101, 0b01000101101101,
	0b00001011011101, 0b00010110111001, 0b00101101110001, 0b01011011100001,
	0b01100100111010, 0b00101101001110, 0b00111110100010, 0b00011001111010,
	0b01010111001010, 0b01001010101110, 0b01110001100110, 0b00000111110110,
	0b11111000001010, 0b10001110011010, 0b10110101010010, 0b10101000110110,
	0b11100110000110, 0b11000001011110, 0b11010010110010, 0b10011011000110,
	0b10100100011101, 0b11010010001101, 0b11101001000101, 0b11110100100001,
	0b10111010010001, 0b10011101001001, 0b10001110100101, 0b11000111010001,
}

var wordToPayload = func() (t [1 << 14]int16) {
	for i := range t {
		t[i] = -1
	}
	for p, w := range Codewords {
		t[w] = int16(p)
	}
	return
}()

// Valid14 reports whether w is exactly a codeword.
func Valid14(w uint16) bool {
	return w < 1<<14 && wordToPayload[w] >= 0
}

// PayloadOf strictly decodes w: the payload, or -1 if w is not a codeword.
func PayloadOf(w uint16) int {
	if w >= 1<<14 {
		return -1
	}
	return int(wordToPayload[w])
}

// Recover14 mirrors Brady's recover14 (machine.go): the payload of the
// codeword within two bit flips of w, or -1. Words >= 2^14 are rejected.
func Recover14(w uint16) int {
	if w >= 1<<14 {
		return -1
	}
	for i, candidate := range Codewords {
		if bits.OnesCount16(w^candidate) <= 2 {
			return i
		}
	}
	return -1
}

// ---------------------------------------------------------------------------
// F'-524 and the stored-form v2 per-role assignment (ARCHITECTURE.md,
// amendment of 25 Dec 2026). R3 — Brady's adopted stock configuration —
// stores each row under one of two codebooks: V14 (role bit 0) or
// F'-524 (role bit 1, the P10 challenger table: mirror law only,
// weights {3,5,7,9,11}). Validity is per row and per assignment: a
// word is validated, recovered or rejected ONLY against its row's
// assigned table; membership in the other codebook confers nothing.
// ---------------------------------------------------------------------------

// Codebook role bits, as carried in a stored form v2 role map.
const (
	CodebookV14 = 0
	CodebookFp  = 1
)

// CodewordsFp is the F'-524 table, payload index -> 14-bit word
// (P10 challenger, runs/p10_cand_Fp_challenger.json in the ZChip
// harness; the same table the R3 artefact's manifest hash-pins).
var CodewordsFp = [32]uint16{
	145, 493, 607, 1190, 1905, 3042, 3550, 3596, 5003, 5821, 5958, 6251,
	6423, 6772, 7360, 7480, 8900, 9020, 9608, 9963, 10135, 10426, 10561,
	11383, 12784, 12834, 13342, 14477, 15194, 15779, 15889, 16237,
}

var wordToPayloadFp = func() (t [1 << 14]int16) {
	for i := range t {
		t[i] = -1
	}
	for p, w := range CodewordsFp {
		t[w] = int16(p)
	}
	return
}()

// codebookTables indexes both tables by role bit.
var codebookTables = [2][32]uint16{Codewords, CodewordsFp}

var codebookPayloadLUTs = [2]*[1 << 14]int16{&wordToPayload, &wordToPayloadFp}

// ValidFp reports whether w is exactly an F'-524 codeword.
func ValidFp(w uint16) bool {
	return w < 1<<14 && wordToPayloadFp[w] >= 0
}

// PayloadOfFp strictly decodes w under F'-524: the payload, or -1.
func PayloadOfFp(w uint16) int {
	if w >= 1<<14 {
		return -1
	}
	return int(wordToPayloadFp[w])
}

// RecoverFp mirrors Recover14 against the F'-524 table (its minimum
// distance is also six — P15's gates verified its 1–3-flip ledgers
// are identical to V14's — so the within-two-flips codeword is
// unique when it exists).
func RecoverFp(w uint16) int {
	if w >= 1<<14 {
		return -1
	}
	for i, candidate := range CodewordsFp {
		if bits.OnesCount16(w^candidate) <= 2 {
			return i
		}
	}
	return -1
}

// ValidFor reports whether w is a codeword of the codebook selected
// by role bit cb (CodebookV14 or CodebookFp). Any other cb value
// selects no table and validates nothing.
func ValidFor(cb int, w uint16) bool {
	if cb != CodebookV14 && cb != CodebookFp {
		return false
	}
	return w < 1<<14 && codebookPayloadLUTs[cb][w] >= 0
}

// PayloadFor strictly decodes w under the codebook selected by cb:
// the payload, or -1.
func PayloadFor(cb int, w uint16) int {
	if cb != CodebookV14 && cb != CodebookFp {
		return -1
	}
	if w >= 1<<14 {
		return -1
	}
	return int(codebookPayloadLUTs[cb][w])
}

// RecoverFor mirrors recover14 against the codebook selected by cb:
// the payload of its codeword within two bit flips of w, or -1.
func RecoverFor(cb int, w uint16) int {
	switch cb {
	case CodebookV14:
		return Recover14(w)
	case CodebookFp:
		return RecoverFp(w)
	}
	return -1
}

// CodewordFor returns the word for payload p under the codebook
// selected by cb. p must be in 0..31 and cb a valid role bit; the
// caller guarantees both (stored-form code paths validate first).
func CodewordFor(cb int, p int) uint16 {
	return codebookTables[cb][p]
}

// Pack5 encodes -16..15 as primary V14 using ZChip's zchip-offset16.
// Values outside this range return ok=false.
func Pack5(value int) (word uint16, ok bool) {
	if value < -16 || value > 15 {
		return 0, false
	}
	return Codewords[value+16], true
}

// Unpack5 strictly decodes a zchip-offset16 primary V14 word.
func Unpack5(w uint16) (value int, ok bool) {
	p := PayloadOf(w)
	if p < 0 {
		return 0, false
	}
	return p - 16, true
}

// FromZMathWord converts a known zmath-twos5 word to zchip-offset16.
// Only exact primary V14 words are accepted. No masking or error recovery.
func FromZMathWord(w uint16) (uint16, bool) {
	return remapSignedV14(w)
}

// ToZMathWord converts a known zchip-offset16 word to zmath-twos5.
// The same strict primary V14 checks apply in both directions.
func ToZMathWord(w uint16) (uint16, bool) {
	return remapSignedV14(w)
}

func remapSignedV14(w uint16) (uint16, bool) {
	p := PayloadOf(w)
	if p < 0 {
		return 0, false
	}
	// The conventions differ by the top bit of the five-bit payload.
	// Toggle that bit after strict decoding, then encode the new payload.
	return Codewords[p^16], true
}

// PackWords bit-packs 14-bit words LSB-first, the packing used by the
// ZChip Mind store (v14store.pack_words): ceil(n*14/8) bytes.
func PackWords(words []uint16) []byte {
	out := make([]byte, 0, (len(words)*14+7)/8)
	var acc uint32
	var nbits uint
	for _, w := range words {
		acc |= uint32(w&0x3FFF) << nbits
		nbits += 14
		for nbits >= 8 {
			out = append(out, byte(acc))
			acc >>= 8
			nbits -= 8
		}
	}
	if nbits > 0 {
		out = append(out, byte(acc))
	}
	return out
}

// UnpackWords reads n LSB-first bit-packed 14-bit words from buf.
func UnpackWords(buf []byte, n int) ([]uint16, error) {
	words := make([]uint16, n)
	var acc uint32
	var nbits uint
	pos := 0
	for i := 0; i < n; i++ {
		for nbits < 14 {
			if pos >= len(buf) {
				return nil, errShortBuffer
			}
			acc |= uint32(buf[pos]) << nbits
			pos++
			nbits += 8
		}
		words[i] = uint16(acc & 0x3FFF)
		acc >>= 14
		nbits -= 14
	}
	return words, nil
}
