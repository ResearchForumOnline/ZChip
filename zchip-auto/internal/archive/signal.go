//go:build windows && amd64

package archive

import "errors"

// Normal limits the queue to two outstanding blocks per active worker.
func admissionPlan(workers int, signal string) (slots [20]int, limit int, err error) {
	if signal == "" {
		signal = "normal"
	}
	words, ok := signalROM[signal]
	if !ok {
		return slots, 0, errors.New("unknown work signal")
	}
	for i, word := range words {
		n, e := checked("admission", int64(workers), word)
		if e != nil || n < workers || n > 3*workers {
			return slots, 0, errors.New("V14 admission plan outside the queue limit")
		}
		slots[i] = n
		limit = max(limit, n)
	}
	return
}
