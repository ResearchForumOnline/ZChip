package main

import "zchip-code/mind14"

var mindDecoder = mind14.New(&wordToPayload, &packedStates[CodebookV14])

// Returns the first rejected index, or -1 for a complete decode.
func unpackMind(data []byte, out []int8, status *AgentStatus) int {
	return checkMindWords(data, len(out), out, status)
}

func checkMindWords(data []byte, count int, out []int8, status *AgentStatus) int {
	valid, recovered, ok := mindDecoder.Decode(data, count, out)
	status.Valid += valid
	status.Recovered += recovered
	if !ok {
		status.Rejected++
		return valid + recovered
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
