package main

import "encoding/binary"

// Four 14-bit codes occupy seven bytes. Decode into the zchip-offset16
// signed values directly. The scrubber table handles faults by payload.
// Returns the first rejected index, or -1 for a complete decode.
func unpackMind(data []byte, out []int8, status *AgentStatus) int {
	table := &packedStates[CodebookV14]
	i := 0
	for i+4 <= len(out) {
		lo := binary.LittleEndian.Uint32(data)
		hi := binary.LittleEndian.Uint32(data[3:])
		a, b, c, d := wordToPayload[lo&0x3fff], wordToPayload[lo>>14&0x3fff], wordToPayload[hi>>4&0x3fff], wordToPayload[hi>>18]
		if a|b|c|d < 0 {
			break
		}
		out[i], out[i+1], out[i+2], out[i+3] = int8(a)-16, int8(b)-16, int8(c)-16, int8(d)-16
		i += 4
		data = data[7:]
	}
	status.Valid += i
	// Only a tail or a tensor containing damage needs this path.
	var bits uint
	var buf uint32
	for ; i < len(out); i++ {
		for bits < 14 {
			buf |= uint32(data[0]) << bits
			bits += 8
			data = data[1:]
		}
		w := buf & 0x3fff
		buf >>= 14
		bits -= 14
		switch state := table[w]; state {
		case 0:
			status.Valid++
			out[i] = int8(wordToPayload[w]) - 16
		case packedReject:
			status.Rejected++
			return i
		default:
			status.Recovered++
			out[i] = int8(state) - 17
		}
	}
	return -1
}

func expandRows(ints []int8, scales []float32) []float32 {
	values := make([]float32, len(ints))
	width := len(ints) / len(scales)
	for row, scale := range scales {
		start := row * width
		dst := values[start : start+width]
		for i, v := range ints[start : start+width] {
			dst[i] = float32(v) * scale
		}
	}
	return values
}
