//go:build windows && amd64

package archive

import (
	"bytes"
	"compress/flate"
	"io"
	"math/rand"
	"testing"
)

func TestStoredBufferBoundaries(t *testing.T) {
	rng := rand.New(rand.NewSource(4883237))
	sizes := []int{1, 2, 25, 4096, 65530, 65534, 65535, 65536, 65540, 131069, 131070, 131071, 131072, 131073, 1 << 20, 8 << 20}
	for i := 0; i < 70; i++ {
		sizes = append(sizes, 1+rng.Intn(1<<20))
	}
	for _, n := range sizes {
		room := n + 5*((n+65534)/65535)
		extra, err := checked("literal_room", int64(n))
		if err != nil || (n >= 131072 && extra != room) || (n < 131072 && extra != n) {
			t.Fatal(n, room, extra, err)
		}
		original := make([]byte, n)
		_, _ = rng.Read(original)
		for _, last := range []bool{false, true} {
			var ref bytes.Buffer
			literals(&ref, original, last)
			pad := bytes.Repeat([]byte{0xd7}, 24)
			input := make([]byte, room+48)
			copy(input, pad)
			copy(input[24:], original)
			copy(input[24+room:], pad)
			buf := input[24 : 24+n : 24+room]
			encoded, err := installHeaders(buf, room, last)
			if err != nil || len(encoded) != room || !bytes.Equal(encoded, ref.Bytes()) {
				t.Fatalf("stored data changed at size %d final %v", n, last)
			}
			if !bytes.Equal(input[:24], pad) || !bytes.Equal(input[room+24:], pad) {
				t.Fatal("garbage outside declared storage")
			}
			var batch bytes.Buffer
			batch.Write(encoded)
			if !last {
				literals(&batch, nil, true)
			}
			reader := flate.NewReader(&batch)
			out, er := io.ReadAll(reader)
			if er != nil || reader.Close() != nil || !bytes.Equal(out, original) {
				t.Fatalf("flate mismatch n=%d last=%v", n, last)
			}
		}
	}
}
func TestStoredBufferGuard(t *testing.T) {
	for n := 0; n <= 40; n++ {
		buf := make([]byte, n, n+5)
		for _, bad := range []int{-1, 0, n, n + 1, n + 4, n + 6, 65536} {
			if _, err := installHeaders(buf, bad, true); err == nil {
				t.Fatal(n, bad)
			}
		}
	}
	for k := 2; k <= 128; k++ {
		for d := -1; d <= 1; d++ {
			n := k*65535 + d
			if n < 131072 {
				continue
			}
			room, err := checked("literal_room", int64(n))
			if err != nil || room != n+5*((n+65534)/65535) {
				t.Fatal(n, room, err)
			}
		}
	}
}
