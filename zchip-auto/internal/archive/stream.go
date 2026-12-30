//go:build windows && amd64

package archive

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"context"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

type entry struct {
	name string
	src  string
	info os.FileInfo
}
type report struct {
	ReuseEnabled                              bool              `json:",omitempty"`
	Wide                                      *comparisonReport `json:"Wide,omitempty"`
	StreamVerified                            int
	NativeVerified                            int
	FirstUnits, FinalUnits, Switches, Samples int
	Signal                                    string
	History                                   []change `json:"History,omitempty"`
	PeakRunning, PeakQueue                    int
	Schedule                                  [20]int
	Chips                                     [6]unitMetrics
	Bytes                                     int64
	Entries, Parts, Plain, Units              int
}
type block struct {
	reserved    int
	shifted     bool
	seq, index  int
	last, plain bool
	data        []byte
	out         bytes.Buffer
	ready       chan error
}

func header(x entry) *zip.FileHeader {
	h := &zip.FileHeader{Name: x.name, ReaderVersion: 20, CreatorVersion: 20, Flags: 0x800, Method: zip.Deflate}
	stamp := x.info.ModTime().UTC()
	if stamp.Year() < 1980 || stamp.Year() > 2107 {
		stamp = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	h.SetModTime(stamp)
	h.SetMode(x.info.Mode())
	if x.info.IsDir() {
		h.Method = zip.Store
	} else {
		h.UncompressedSize64 = uint64(x.info.Size())
		if x.info.Size() >= 0xff000000 {
			h.ReaderVersion = 45
		}
	}
	return h
}
func unchanged(x entry, f *os.File) error {
	a, err := f.Stat()
	if err != nil {
		return err
	}
	if !a.Mode().IsRegular() || !os.SameFile(x.info, a) || a.Size() != x.info.Size() || !x.info.ModTime().Equal(a.ModTime()) {
		return fmt.Errorf("input changed while packing %q", x.name)
	}
	return nil
}
func visit(ctx context.Context, x entry, payload []byte, take func([]byte, bool) error) error {
	return visitSlots(ctx, x, func(n int64) ([]byte, error) { return payload[:min(int64(len(payload)), n)], nil }, take)
}
func visitSlots(ctx context.Context, x entry, acquire func(int64) ([]byte, error), take func([]byte, bool) error) error {
	if x.info.IsDir() {
		if _, err := acquire(0); err != nil {
			return err
		}
		return take(nil, true)
	}
	f, err := os.Open(x.src)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = unchanged(x, f); err != nil {
		return err
	}
	remaining := x.info.Size()
	for {
		if err = ctx.Err(); err != nil {
			return err
		}
		payload, er := acquire(remaining)
		if er != nil {
			return er
		}
		n := len(payload)
		if int64(n) > remaining || n == 0 && remaining > 0 {
			return errors.New("invalid input length")
		}
		if _, err = io.ReadFull(f, payload[:n]); err != nil {
			return err
		}
		remaining -= int64(n)
		if err = take(payload[:n], remaining == 0); err != nil {
			return err
		}
		if remaining == 0 {
			break
		}
	}
	var extra [1]byte
	if n, err := f.Read(extra[:]); n != 0 || err != io.EOF {
		return fmt.Errorf("source length changed %q", x.name)
	}
	return unchanged(x, f)
}
func pack(ctx context.Context, dst io.Writer, items []entry, cfg options) (report, error) {
	var r report
	r.ReuseEnabled = cfg.scratch != nil
	if err := cfg.validate(); err != nil {
		return r, err
	}
	if len(items) == 0 {
		return r, errors.New("no files selected")
	}
	var jobs int64
	for _, x := range items {
		if x.info.IsDir() {
			continue
		}
		n := x.info.Size()
		if n < 0 || n > 1<<48 || r.Bytes > (1<<56)-n {
			return r, errors.New("unsupported size")
		}
		r.Bytes += n
		jobs += max(1, (n+int64(cfg.block)-1)/int64(cfg.block))
	}
	workers, err := cfg.units(max(1, jobs), r.Bytes)
	if err != nil {
		return r, err
	}
	if workers < 1 || workers > 4 {
		return r, errors.New("incorrect worker count")
	}
	if cfg.control != nil && workers == 3 {
		workers = 2
	}
	if cfg.baseline {
		r.Units = 1
	}
	zw := zip.NewWriter(dst)
	if cfg.baseline {
		payload := make([]byte, cfg.block)
		// Same level as the workers, one ordinary unbroken stream per file.
		zw.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, cfg.level) })
		for _, x := range items {
			if err = ctx.Err(); err != nil {
				return r, err
			}
			writer, e := zw.CreateHeader(header(x))
			if e != nil {
				return r, e
			}
			if e = visit(ctx, x, payload, func(b []byte, _ bool) error {
				if len(b) == 0 {
					return nil
				}
				_, e := writer.Write(b)
				r.Parts++
				return e
			}); e != nil {
				return r, e
			}
			r.Entries++
		}
		return r, zw.Close()
	}
	// The signal controls outstanding work, never the system's power state.
	begin := time.Now()
	dispatch := dispatcher{cfg: cfg, ceiling: workers}
	poolWorkers := workers
	if workers == 4 && len(items) == 1 && cfg.control != nil && cfg.control.sixOK && cfg.control.profile == 0 && cfg.signal == "auto" && cfg.block == normalBlock && jobs >= 128 {
		poolWorkers = 6
		r.Wide = &comparisonReport{Result: "Waiting for capacity"}
		dispatch.trial = &comparison{result: r.Wide}
	}
	if e := dispatch.adjust(&r, 0, int(jobs), begin, true); e != nil {
		return r, e
	}
	depth := min(dispatch.ceilingDepth, len(items)+int(r.Bytes/int64(cfg.block))+1)
	var active, peak atomic.Int32
	slots := make([]block, depth)
	// A returned buffer can immediately handle the next block, irrespective
	// of its sequence number. Two active workers need not allocate memory
	// for twelve slots just because promotion to four is possible later.
	spare := make([]*block, depth)
	pending := make([]*block, depth)
	work := makePool(depth, dispatch.active)
	var wg sync.WaitGroup
	for i := range slots {
		slots[i].ready = make(chan error, 1)
		spare[i] = &slots[i]
	}
	if cfg.scratch != nil {
		cfg.scratch.take(slots, r.Bytes)
	}
	var stats [6]unitMetrics
	for i := 0; i < poolWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			e := encoder{cfg: cfg}
			if cfg.scratch != nil && i < len(cfg.scratch.work) {
				cell := &cfg.scratch.work[i]
				e.codec = cell.codec
				defer func() {
					if e.codec != nil {
						// A compressor can still point into the whole slot array.
						// Detach the previous destination before keeping it.
						e.codec.Reset(io.Discard)
						cell.codec = e.codec
					}
				}()
			}
			defer func() { stats[i] = e.chip.mu }()
			for {
				t, limit := work.next(i)
				if t == nil {
					return
				}
				if limit == 2 {
					e.chip.mu.InTwo++
				}
				if limit == 6 {
					e.chip.mu.InSix++
				}
				if limit == 4 {
					e.chip.mu.InFour++
				}

				if stop := ctx.Err(); stop != nil {
					t.ready <- stop
					continue
				}
				count := active.Add(1)
				for n := peak.Load(); n < count && !peak.CompareAndSwap(n, count); n = peak.Load() {
				}
				result := e.measured(t, begin)
				active.Add(-1)
				t.ready <- result
			}
		}()
	}
	defer func() {
		if work != nil {
			work.stop()
			wg.Wait()
		}
	}()
	sent, drained := 0, 0
	var cur *zip.FileHeader
	var output io.Writer
	var crc uint32
	var outputSize uint64
	var sizes []uint32
	consume := func() error {
		t := pending[drained%depth]
		if err := <-t.ready; err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if t.seq != drained || t.index != r.Entries {
			return errors.New("out of order result")
		}
		if cur == nil {
			cur = header(items[t.index])
			if !items[t.index].info.IsDir() {
				cur.Flags |= 8
			}
			var err error
			output, err = zw.CreateRaw(cur)
			if err != nil {
				return err
			}
			crc, outputSize = 0, 0
			sizes = sizes[:0]
		}
		if !items[t.index].info.IsDir() {
			crc = crc32.Update(crc, crc32.IEEETable, t.data)
			n, err := t.writeParts(output)
			if err != nil {
				return err
			}
			if n != t.packedSize() {
				return io.ErrShortWrite
			}
			outputSize += uint64(n)
			if len(sizes) <= maxParts {
				sizes = append(sizes, uint32(n))
			}
			if t.plain {
				r.Plain++
			}
			r.Parts++
		}
		if t.last {
			addIndex(cur, cfg.block, sizes)
			cur.CRC32 = crc
			cur.CompressedSize64 = outputSize
			cur.CompressedSize = uint32(min(outputSize, 0xffffffff))
			if cur.CompressedSize64 >= 0xffffffff || cur.UncompressedSize64 >= 0xffffffff {
				cur.ReaderVersion = 45
			}
			cur = nil
			output = nil
			r.Entries++
		}
		if dispatch.trial != nil {
			dispatch.trial.output(t)
		}
		pending[drained%depth] = nil
		spare = append(spare, t)
		drained++
		return nil
	}
	for i, x := range items {
		if err = ctx.Err(); err != nil {
			return r, err
		}
		if err = visitSlots(ctx, x, func(n int64) ([]byte, error) {
			for {
				old := dispatch.active
				if e := dispatch.adjust(&r, sent, max(0, int(jobs)-sent), begin, false); e != nil {
					return nil, e
				}
				if old != dispatch.active {
					work.set(dispatch.active)
				}
				// Drain equal windows at block boundaries. Prior work cannot inflate
				// a later window. Every measured byte belongs to the requested ZIP.
				if trial := dispatch.trial; trial != nil && trial.boundary(cfg.control, dispatch.active, sent, int(jobs)-sent) {
					for drained < sent {
						if err := consume(); err != nil {
							return nil, err
						}
					}
					trial.step(cfg.control, sent)
					previous := dispatch.active
					if e := dispatch.adjust(&r, sent, int(jobs)-sent, begin, false); e != nil {
						return nil, e
					}
					if previous != dispatch.active {
						work.set(dispatch.active)
					}
				}
				if sent-drained < min(depth, dispatch.plan[sent%20]) {
					break
				}
				if err := consume(); err != nil {
					return nil, err
				}
			}
			t := spare[len(spare)-1]
			spare = spare[:len(spare)-1]
			pending[sent%depth] = t
			size := int(min(n, int64(cfg.block)))
			t.reserved = size
			if cfg.tuned && cfg.route == "orbit" && size >= 131072 {
				needed, er := checked("literal_room", int64(size))
				if er != nil {
					return nil, er
				}
				if needed <= size || needed > size+5*129 {
					return nil, errors.New("stored capacity out of range")
				}
				t.reserved = needed
			}
			if cap(t.data) < t.reserved {
				t.data = make([]byte, size, t.reserved)
			} else {
				t.data = t.data[:size]
			}
			return t.data, nil
		}, func(b []byte, last bool) error {
			t := pending[sent%depth]
			t.seq, t.index, t.last = sent, i, last
			work.add(t)
			sent++
			r.PeakQueue = max(r.PeakQueue, sent-drained)
			return nil
		}); err != nil {
			return r, err
		}
	}
	for drained < sent {
		if err = consume(); err != nil {
			return r, err
		}
	}
	work.stop()
	wg.Wait()
	work = nil
	r.Chips = stats
	r.PeakRunning = int(peak.Load())
	if cur != nil || r.Entries != len(items) {
		return r, errors.New("incomplete archive")
	}
	if cfg.scratch != nil {
		cfg.scratch.put(slots)
	}
	return r, zw.Close()
}
