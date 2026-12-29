//go:build windows && amd64

package archive

import (
	"archive/zip"
	"io"
	"runtime"
	"syscall"
	"unsafe"
)

// Only a just-created entry under verification may select this decoder.
// Do not use for importing external ZIPs. The Go ZIP reader above us still
// checks uncompressed length, descriptor and CRC, including the zero CRC case.
type streamFunctions struct{ create, step, free *syscall.Proc }

func loadStream(p *syscall.Proc) (streamFunctions, error) {
	var v streamFunctions
	var err error
	for _, item := range []struct {
		dst  **syscall.Proc
		name string
	}{
		{&v.create, "zc_create"}, {&v.step, "zc_check"}, {&v.free, "zc_destroy"},
	} {
		*item.dst, err = p.Dll.FindProc(item.name)
		if err != nil {
			return streamFunctions{}, err
		}
	}
	return v, nil
}
func incremental(f *zip.File) bool {
	return f.Method == zip.Deflate && f.UncompressedSize64 >= lowRead && f.CompressedSize64 > 0 && !eligible(f)
}

type streamingRead struct {
	api       streamFunctions
	input     io.Reader
	state     uintptr
	remaining uint64
	buffer    []byte
	at, n     int
	done      bool
}

func (api streamFunctions) reader(size uint64) zip.Decompressor {
	return func(r io.Reader) io.ReadCloser {
		handle, _, _ := api.create.Call()
		if handle == 0 {
			return checkFailure{zip.ErrFormat}
		}
		return &streamingRead{api: api, input: r, state: handle, remaining: size, buffer: make([]byte, 128<<10)}
	}
}
func (d *streamingRead) Close() error {
	if d.state == 0 {
		return nil
	}
	handle := d.state
	d.state = 0
	ok, _, _ := d.api.free.Call(handle)
	if ok != 0 {
		return zip.ErrFormat
	}
	return nil
}
func (d *streamingRead) Read(out []byte) (int, error) {
	if d.state == 0 {
		return 0, io.ErrClosedPipe
	}
	if d.done {
		return 0, io.EOF
	}
	if len(out) == 0 {
		return 0, nil
	}
	if len(out) > 256<<10 {
		out = out[:256<<10]
	}
	for {
		if d.at == d.n {
			d.at = 0
			d.n = int(min(uint64(len(d.buffer)), d.remaining))
			if d.n > 0 {
				if _, err := io.ReadFull(d.input, d.buffer[:d.n]); err != nil {
					return 0, err
				}
				d.remaining -= uint64(d.n)
			}
		}
		var counts [2]uint32
		ok, _, _ := d.api.step.Call(d.state,
			uintptr(unsafe.Pointer(&d.buffer[d.at])), uintptr(d.n-d.at),
			uintptr(unsafe.Pointer(&out[0])), uintptr(len(out)),
			uintptr(unsafe.Pointer(&counts[0])))
		runtime.KeepAlive(d.buffer)
		runtime.KeepAlive(out)
		if ok > 1 || int(counts[0]) > d.n-d.at || int(counts[1]) > len(out) {
			return 0, zip.ErrFormat
		}
		d.at += int(counts[0])
		written := int(counts[1])
		if ok == 1 {
			if d.at != d.n || d.remaining != 0 {
				return 0, zip.ErrFormat
			}
			var check [1]byte
			if n, err := d.input.Read(check[:]); n != 0 || err != io.EOF {
				return 0, zip.ErrFormat
			}
			d.done = true
			return written, io.EOF
		}
		if written > 0 {
			return written, nil
		}
		if counts[0] == 0 {
			return 0, io.ErrNoProgress
		}
	}
}
