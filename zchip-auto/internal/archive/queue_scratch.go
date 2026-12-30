//go:build windows && amd64

package archive

import "bytes"

// A serial queue owns this storage. Slots never carry file metadata, pending
// results, CRCs or worker statistics across files. Encoders are reset before
// each use and detached from the previous file after their workers finish.
type reusableSlot struct {
	input, output []byte
	codec         streamCodec
}
type queueScratch struct {
	work []reusableSlot
}

func newQueueScratch(files int, ram int64, low bool) *queueScratch {
	var flag int64
	if low {
		flag = 1
	}
	n, err := checked("queue_slots", int64(files), ram, flag)
	if err != nil || n < 1 || n > 2 {
		return nil
	}
	return &queueScratch{work: make([]reusableSlot, n)}
}

func (q *queueScratch) take(slots []block, size int64) {
	// The spare list is popped from the end. Reuse the first slots actually
	// admitted, even if the new file has a different number of blocks.
	for i := 0; i < min(len(q.work), len(slots)); i++ {
		t := &slots[len(slots)-1-i]
		w := &q.work[i]
		// A one- or two-block file can use these same two slots for the
		// entire native readback. Avoid growing each slot repeatedly on
		// a queue of increasing file sizes. Tiny files still grow on demand.
		if size >= lowRead && size <= 2*normalBlock && cap(w.input) < 2*normalBlock {
			w.input = make([]byte, 0, 2*normalBlock)
		}
		t.data = w.input
		t.out = *bytes.NewBuffer(w.output)
		w.input, w.output = nil, nil
	}
}

func (q *queueScratch) put(slots []block) {
	// All workers have stopped and the writer consumed every result.
	for i := 0; i < min(len(q.work), len(slots)); i++ {
		t := &slots[len(slots)-1-i]
		if cap(t.data) <= 2*normalBlock {
			q.work[i].input = t.data[:0]
		}
		if t.out.Cap() <= 2*normalBlock {
			q.work[i].output = t.out.Bytes()[:0]
		}
	}
}

// The writer has joined every worker before readback, so the input storage
// can serve both stages. Never retain another decoded copy alongside it.
// The native reader needs two distinct slices, each limited to its length.
func (q *queueScratch) readback(encoded, decoded int) ([]byte, []byte) {
	if q == nil || len(q.work) < 2 || encoded > 2*normalBlock || decoded > 2*normalBlock {
		return make([]byte, encoded), make([]byte, decoded)
	}
	return q.work[1].borrow(encoded), q.work[0].borrow(decoded)
}

func (w *reusableSlot) borrow(n int) []byte {
	if cap(w.input) < n {
		const step = normalBlock / 4
		size := (n + step - 1) / step * step
		w.input = make([]byte, 0, size)
	}
	return w.input[:n:n]
}
