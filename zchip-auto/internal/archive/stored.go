//go:build windows && amd64

package archive

import (
	"encoding/binary"
	"errors"
	"io"
)

// An ordinary codec returns its output buffer. A stored block can reuse
// the input only after CRC computation, while the writer owns this slot.
func (t *block) packedSize() int {
	if t.shifted {
		return t.reserved
	}
	return t.out.Len()
}

// Make room for five-byte stored-block headers. Copy backwards so writing
// the suffix cannot destroy an unread prefix. The reader has transferred
// exclusive ownership. The original bytes on disk are never written here.
func installHeaders(src []byte, limit int, last bool) ([]byte, error) {
	size := len(src)
	if size < 1 || size > 8388608 || limit > cap(src) || limit != size+5*((size+65534)/65535) {
		return nil, errors.New("invalid space for stored DEFLATE blocks")
	}
	dst := src[:limit]
	for block := (size - 1) / 65535; block >= 0; block-- {
		lo := 65535 * block
		n := min(65535, size-lo)
		index := lo + 5*block
		copy(dst[index+5:index+5+n], src[lo:lo+n])
		h := dst[index : index+5]
		h[0] = 0
		if last && lo+n == size {
			h[0] = 1
		}
		binary.LittleEndian.PutUint16(h[1:], uint16(n))
		binary.LittleEndian.PutUint16(h[3:], ^uint16(n))
	}
	return dst, nil
}

func (t *block) writeParts(w io.Writer) (int, error) {
	if !t.shifted {
		return w.Write(t.out.Bytes())
	}
	output, err := installHeaders(t.data, t.reserved, t.last)
	if err != nil {
		return 0, err
	}
	return w.Write(output)
}
