package gguf

import (
	"crypto/sha256"
	stdhash "hash"
	"runtime"
)

// One optional worker per process. Other scans proceed immediately in the
// caller. There is still only one sequential read of the model per pass.
var wholeSlot = make(chan struct{}, 1)

const (
	parallelBytes = 32 << 20
	chunkBytes    = 512 << 10
)

// wholeDigest overlaps the ordered, whole-file digest with the independent
// block checks and parity work. The caller owns pending. Only the worker can
// touch a submitted slice until it returns that slice through free.
type wholeDigest struct {
	h          stdhash.Hash
	pending    []byte
	work, free chan []byte
	done       chan struct{}
}

func newWholeDigest(size int64) *wholeDigest {
	d := &wholeDigest{h: sha256.New()}
	if size < parallelBytes || runtime.GOMAXPROCS(0) < 2 {
		return d
	}
	select {
	case wholeSlot <- struct{}{}:
	default:
		return d
	}
	d.pending = make([]byte, 0, chunkBytes)
	d.free = make(chan []byte, 2)
	d.free <- make([]byte, 0, chunkBytes)
	d.work = make(chan []byte, 1)
	d.done = make(chan struct{})
	go func() {
		defer close(d.done)
		for part := range d.work {
			d.h.Write(part)
			d.free <- part[:0]
		}
	}()
	return d
}

func (d *wholeDigest) add(b []byte) {
	if d.work == nil {
		d.h.Write(b)
		return
	}
	for len(b) > 0 {
		n := min(len(b), cap(d.pending)-len(d.pending))
		d.pending = append(d.pending, b[:n]...)
		b = b[n:]
		if len(d.pending) == cap(d.pending) {
			d.work <- d.pending
			d.pending = <-d.free
		}
	}
}

// stop is safe to defer on every exit including cancellation. No background
// work may outlive the scan or a failed attempt to enrol a file.
func (d *wholeDigest) stop() {
	if d.work != nil {
		close(d.work)
		<-d.done
		d.work = nil
		<-wholeSlot
	}
}

func (d *wholeDigest) sum() []byte {
	d.stop()
	if len(d.pending) > 0 {
		d.h.Write(d.pending)
		d.pending = nil
	}
	return d.h.Sum(nil)
}
