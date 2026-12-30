//go:build windows && amd64

package archive

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

// Only used during post-write verification of our own new ZIP. Reading an
// imported third-party archive always uses the existing streaming reader.
// ZMath bounds the staging buffers for one-shot verification. Single-file installations
// without the native library use Go read-back and still check the full CRC.
const readbackHash = "253fd7eb536c113fe8a8c61d9d39c65f39d7ee6fce53d9ef15a9e990d9e941ac"
const lowRead = 1 << 20
const highRead = 32 << 20

type checkFailure struct{ err error }

func (e checkFailure) Read(b []byte) (int, error) { return 0, e.err }
func (e checkFailure) Close() error               { return nil }

func verifiedReader() (*syscall.Proc, error) {
	exe, e := os.Executable()
	if e != nil {
		return nil, e
	}
	p := filepath.Join(filepath.Dir(exe), "zchip-readback.dll")
	if e = allowLocalFile(p); e != nil {
		return nil, e
	}
	info, e := os.Lstat(p)
	if errors.Is(e, fs.ErrNotExist) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	if special(info) || !info.Mode().IsRegular() || info.Size() > 4<<20 {
		return nil, fmt.Errorf("invalid read-back library")
	}
	ptr, e := syscall.UTF16PtrFromString(p)
	if e != nil {
		return nil, e
	}
	handle, e := syscall.CreateFile(ptr, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if e != nil {
		return nil, e
	}
	file := os.NewFile(uintptr(handle), p)
	defer file.Close()
	actual, e := file.Stat()
	if e != nil || !os.SameFile(actual, info) || actual.Size() != info.Size() || !actual.Mode().IsRegular() {
		return nil, fmt.Errorf("verification library changed")
	}
	data, e := io.ReadAll(io.LimitReader(file, (4<<20)+1))
	if e != nil {
		return nil, e
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != readbackHash {
		return nil, fmt.Errorf("unexpected read-back library")
	}
	dll, e := syscall.LoadDLL(p)
	if e != nil {
		return nil, e
	}
	proc, e := dll.FindProc("check_stream")
	if e != nil {
		dll.Release()
		return nil, e
	}
	return proc, nil
}
func eligible(f *zip.File) bool {
	// Guard the unsigned ZIP fields before converting them for the ZMath host.
	if f.Method != zip.Deflate || f.UncompressedSize64 > highRead || f.CompressedSize64 > highRead {
		return false
	}
	mode, err := checked("bounded_readback", int64(f.UncompressedSize64), int64(f.CompressedSize64))
	return err == nil && mode == 1
}
func boundedVerifier(proc *syscall.Proc, f *zip.File, fallback zip.Decompressor, scratch *queueScratch) zip.Decompressor {
	if proc == nil || !eligible(f) {
		return fallback
	}
	return func(r io.Reader) io.ReadCloser {
		var compressed, data []byte
		if scratch == nil {
			compressed = make([]byte, int(f.CompressedSize64))
		} else {
			compressed, data = scratch.readback(int(f.CompressedSize64), int(f.UncompressedSize64))
		}
		if _, e := io.ReadFull(r, compressed); e != nil {
			return checkFailure{e}
		}
		var b [1]byte
		if n, e := r.Read(b[:]); n != 0 || e != io.EOF {
			return checkFailure{zip.ErrFormat}
		}
		if data == nil {
			data = make([]byte, int(f.UncompressedSize64))
		}
		status, _, _ := proc.Call(uintptr(unsafe.Pointer(&compressed[0])), uintptr(len(compressed)), uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
		runtime.KeepAlive(compressed)
		runtime.KeepAlive(data)
		if status != 1 {
			return checkFailure{zip.ErrFormat}
		}
		// zip.File.Open will still verify the original descriptor, size and CRC.
		return io.NopCloser(bytes.NewReader(data))
	}
}
