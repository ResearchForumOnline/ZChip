//go:build windows && amd64

package archive

import (
	"archive/zip"
	"bufio"
	"bytes"
	"compress/flate"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"sync"
)

// The local file header and the DEFLATE stream are standard. An optional
// central-directory extra field identifies independent byte-aligned parts.
// Older readers skip the field. Files over the bounded table size also use
// normal streaming extraction. The central CRC always covers the entire file.
const extraTag = 0x5a71
const maxParts = 16000

var magic = []byte{'Z', 'P', '1', '4', 2}

func addIndex(h *zip.FileHeader, size int, parts []uint32) {
	if len(parts) < 2 || len(parts) > maxParts {
		return
	}
	n := len(magic) + 8 + len(parts)*4
	if len(h.Extra)+n+4 > 65500 {
		return
	}
	b := binary.LittleEndian.AppendUint16(h.Extra, extraTag)
	b = binary.LittleEndian.AppendUint16(b, uint16(n))
	b = append(b, magic...)
	b = binary.LittleEndian.AppendUint32(b, uint32(size))
	for _, v := range parts {
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	h.Extra = binary.LittleEndian.AppendUint32(b, crc32.ChecksumIEEE(b[len(h.Extra)+4:]))
}

type span struct{ offset, compressed, decoded int64 }

func index(f *zip.File) ([]span, error) {
	if f.Method != zip.Deflate || f.Flags&1 != 0 {
		return nil, nil
	}
	var list []span
	for tail := f.Extra; len(tail) >= 4; {
		tag, l := binary.LittleEndian.Uint16(tail), int(binary.LittleEndian.Uint16(tail[2:]))
		tail = tail[4:]
		if len(tail) < l {
			break
		}
		b := tail[:l]
		tail = tail[l:]
		if tag != extraTag || len(b) < len(magic) || !bytes.HasPrefix(b, magic[:4]) || (b[4] != 1 && b[4] != 2) {
			continue
		}
		if list != nil {
			return nil, errors.New("duplicate part map")
		}
		if b[4] == 2 {
			if len(b) < len(magic)+4 || crc32.ChecksumIEEE(b[:len(b)-4]) != binary.LittleEndian.Uint32(b[len(b)-4:]) {
				return nil, errors.New("damaged ZIP part map")
			}
			b = b[:len(b)-4]
		}
		b = b[len(magic):]
		if len(b) < 12 || len(b)%4 != 0 {
			return nil, errors.New("invalid part map")
		}
		width := uint64(binary.LittleEndian.Uint32(b))
		b = b[4:]
		count := len(b) / 4
		if width < 131072 || width > 8388608 || count > maxParts || f.UncompressedSize64 > width*uint64(count) || f.UncompressedSize64 <= width*uint64(count-1) {
			return nil, errors.New("invalid part count")
		}
		var start uint64
		for i := 0; i < count; i++ {
			compressed := uint64(binary.LittleEndian.Uint32(b[4*i:]))
			decoded := min(width, f.UncompressedSize64-uint64(i)*width)
			if compressed == 0 || compressed > decoded*2+4096 {
				return nil, errors.New("invalid compressed part length")
			}
			list = append(list, span{int64(start), int64(compressed), int64(decoded)})
			start += compressed
		}
		if start != f.CompressedSize64 {
			return nil, errors.New("inconsistent ZIP sizes")
		}
	}
	return list, nil
}

type response struct {
	span  span
	last  bool
	data  []byte
	ready chan error
}
type inflater struct {
	buf     *bufio.Reader
	decoder io.ReadCloser
}

func (w *inflater) read(src io.ReaderAt, base int64, t *response) error {
	part := io.NewSectionReader(src, base+t.span.offset, t.span.compressed)
	var input io.Reader = part
	if !t.last {
		// A full flush ends on a byte boundary. For this private reader
		// append a zero-length final stored block. Never edit the ZIP.
		input = io.MultiReader(part, bytes.NewReader([]byte{1, 0, 0, 255, 255}))
	}
	if w.buf == nil {
		w.buf = bufio.NewReaderSize(input, 32<<10)
	} else {
		w.buf.Reset(input)
	}
	if w.decoder == nil {
		w.decoder = flate.NewReader(w.buf)
	} else if err := w.decoder.(flate.Resetter).Reset(w.buf, nil); err != nil {
		return err
	}
	n := int(t.span.decoded)
	if cap(t.data) < n {
		t.data = make([]byte, n)
	} else {
		t.data = t.data[:n]
	}
	if _, err := io.ReadFull(w.decoder, t.data); err != nil {
		return err
	}
	var b [1]byte
	if n, err := w.decoder.Read(b[:]); n != 0 || err != io.EOF {
		return errors.New("part is longer than declared or missing a terminator")
	}
	if _, err := w.buf.ReadByte(); err != io.EOF {
		return errors.New("unexpected data after part")
	}
	return w.decoder.Close()
}
func unpackEntry(ctx context.Context, src io.ReaderAt, f *zip.File, dst io.Writer, workers int, buf []byte) (int, error) {
	if f.Flags&1 != 0 {
		return 0, errors.New("password-protected ZIP is not supported")
	}
	if f.UncompressedSize64 > 1<<48 || f.CompressedSize64 > 1<<48 {
		return 0, errors.New("unsupported entry length")
	}
	// With one worker always use the independent standard ZIP reader. A
	// damaged optional index must never block recovery of a good stream.
	var pieces []span
	if workers > 1 {
		var err error
		pieces, err = index(f)
		if err != nil {
			return 0, fmt.Errorf("%w. Use -workers 1 to recover the standard stream", err)
		}
	}
	if workers < 2 || len(pieces) < 2 {
		rc, e := f.Open()
		if e != nil {
			return 0, e
		}
		defer rc.Close()
		remaining := int64(f.UncompressedSize64)
		// The standard ZIP reader already validates nonzero CRCs. Also
		// require a genuine zero checksum when no nonzero one is given.
		hash := crc32.NewIEEE()
		for {
			if e = ctx.Err(); e != nil {
				return 0, e
			}
			n, readErr := rc.Read(buf)
			if int64(n) > remaining {
				return 0, errors.New("entry too long")
			}
			if n > 0 {
				k, err := dst.Write(buf[:n])
				if err != nil {
					return 0, err
				}
				if k != n {
					return 0, io.ErrShortWrite
				}
				if f.CRC32 == 0 {
					hash.Write(buf[:n])
				}
				remaining -= int64(n)
			}
			if readErr == io.EOF {
				break
			}
			if readErr != nil {
				return 0, readErr
			}
			if n == 0 {
				return 0, io.ErrNoProgress
			}
		}
		if remaining != 0 || (f.CRC32 == 0 && hash.Sum32() != 0) {
			return 0, zip.ErrChecksum
		}
		return 1, nil
	}
	base, e := f.DataOffset()
	if e != nil {
		return 0, e
	}
	if base < 0 || base > 1<<58 {
		return 0, errors.New("invalid ZIP payload offset")
	}
	lanes := min(workers, len(pieces), 4)
	depth := min(len(pieces), lanes*2)
	jobs := make(chan *response, depth)
	ring := make([]response, depth)
	for i := range ring {
		ring[i].ready = make(chan error, 1)
	}
	var wg sync.WaitGroup
	for i := 0; i < lanes; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			engine := inflater{}
			for t := range jobs {
				if e := ctx.Err(); e != nil {
					t.ready <- e
					continue
				}
				t.ready <- engine.read(src, base, t)
			}
		}()
	}
	defer func() { close(jobs); wg.Wait() }()
	sum := uint32(0)
	for sent, done := 0, 0; done < len(pieces); done++ {
		if e := ctx.Err(); e != nil {
			return 0, e
		}
		for sent < len(pieces) && sent-done < depth {
			t := &ring[sent%depth]
			t.span, t.last = pieces[sent], sent == len(pieces)-1
			jobs <- t
			sent++
		}
		t := &ring[done%depth]
		if e := <-t.ready; e != nil {
			return 0, fmt.Errorf("part %d: %w", done+1, e)
		}
		if e := ctx.Err(); e != nil {
			return 0, e
		}
		sum = crc32.Update(sum, crc32.IEEETable, t.data)
		n, e := dst.Write(t.data)
		if e != nil {
			return 0, e
		}
		if n != len(t.data) {
			return 0, io.ErrShortWrite
		}
	}
	if sum != f.CRC32 {
		return 0, zip.ErrChecksum
	}
	return lanes, nil
}
