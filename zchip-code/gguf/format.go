// Package gguf protects the original bytes of a GGUF without re-encoding tensors.
// Version 1 uses SHA-256 and conventional interleaved XOR parity. The recovery
// file is private, like the weights. It is not a signature or an independent backup.
package gguf

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	magic    = "ZCGGUF01"
	block    = 64 << 10
	depth    = 128
	maxLanes = 128
	header   = 16
	digest   = sha256.Size
	maxBytes = int64(4) << 40
)

type layout struct {
	size, blocks, perGroup int64
}

func ceil(a, b int64) int64 { return (a + b - 1) / b }

func plan(n int64) (layout, error) {
	if n < 24 || n > maxBytes {
		return layout{}, fmt.Errorf("invalid model length %d (supported range 24 bytes to 4 TiB)", n)
	}
	blocks := ceil(n, block)
	perGroup, err := ZMathCall("blocks_per_group", []int64{n})
	if err != nil || perGroup < 1 || perGroup > min(blocks, int64(depth*maxLanes)) {
		return layout{}, fmt.Errorf("invalid recovery geometry for %d bytes", n)
	}
	return layout{n, blocks, perGroup}, nil
}

// Balance the groups so that the file tail also gets useful burst coverage.
func (l layout) group(first int64) (count, lanes int) {
	n := min(l.perGroup, l.blocks-first)
	return int(n), int(ceil(n, depth))
}
func (l layout) bytes() int64 {
	n := int64(header+2*digest) + l.blocks*digest
	for first := int64(0); first < l.blocks; first += l.perGroup {
		_, lanes := l.group(first)
		n += int64(lanes) * block
	}
	return n
}
func (l layout) length(index int64) int {
	return int(min(int64(block), l.size-index*block))
}

func openInput(path string) (*os.File, os.FileInfo, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return nil, nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("expected a regular file at %q", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil || !os.SameFile(before, info) || !info.Mode().IsRegular() {
		f.Close()
		return nil, nil, fmt.Errorf("input changed while opening %q", path)
	}
	return f, info, nil
}

func unchanged(f *os.File, before os.FileInfo) error {
	after, err := os.Lstat(f.Name())
	if err != nil || !os.SameFile(before, after) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return fmt.Errorf("input changed during operation: %s", f.Name())
	}
	return nil
}

// Estimate before allocating. A concurrent writer or quota can still
// exhaust space, so errors from Write and Sync remain authoritative.
func spaceFor(path string, needed int64, query func(string) (uint64, error)) error {
	dir := filepath.Dir(path)
	free, err := query(dir)
	if err != nil {
		return fmt.Errorf("could not check free space at %q: %w", dir, err)
	}
	if needed <= 0 || uint64(needed) > free {
		return fmt.Errorf("insufficient space at %q: need %d bytes and have %d", dir, needed, free)
	}
	return nil
}

func newStage(path string, needed int64) (*os.File, error) {
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("destination exists, leaving it unchanged: %s", path)
	}
	if err := spaceFor(path, needed, available); err != nil {
		return nil, err
	}
	return os.CreateTemp(filepath.Dir(path), ".zchip-partial-*")
}

// The final name appears in a single create-if-absent operation. Rename can
// overwrite a competing writer on Unix. Never fall back to a clobbering copy.
func publish(stage *os.File, path string) error {
	if err := stage.Sync(); err != nil {
		return err
	}
	if err := stage.Close(); err != nil {
		return err
	}
	if err := os.Link(stage.Name(), path); err != nil {
		return fmt.Errorf("cannot publish %q (use a fresh name on storage supporting hard links): %w", path, err)
	}
	return nil
}
func discard(f *os.File, result *error) {
	_ = f.Close() // publish closes the file before linking it
	if err := os.Remove(f.Name()); err != nil && !errors.Is(err, os.ErrNotExist) {
		*result = errors.Join(*result, fmt.Errorf("remove temporary recovery file: %w", err))
	}
}

type cancelReader struct {
	ctx context.Context
	in  io.Reader
}

type progressKey struct{}
type reportProgress func(phase string, completed, total int64)

// WithProgress lets a local monitor display real byte counts for each pass.
// Callbacks execute synchronously in the scanning goroutine.
func WithProgress(ctx context.Context, cb func(string, int64, int64)) context.Context {
	return context.WithValue(ctx, progressKey{}, reportProgress(cb))
}

type meter struct {
	io.Reader
	phase       string
	done, total int64
	update      reportProgress
}

func (m *meter) Read(p []byte) (int, error) {
	n, err := m.Reader.Read(p)
	m.done += int64(n)
	if n > 0 {
		m.update(m.phase, m.done, m.total)
	}
	return n, err
}

func measured(ctx context.Context, source io.Reader, phase string, total int64) io.Reader {
	r := cancelReader{ctx, source}
	cb, _ := ctx.Value(progressKey{}).(reportProgress)
	if cb == nil {
		return r
	}
	cb(phase, 0, total)
	return &meter{Reader: r, phase: phase, total: total, update: cb}
}

func (r cancelReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.in.Read(p)
}

func checkHeader(f *os.File) error {
	var buf [24]byte
	if _, err := f.ReadAt(buf[:], 0); err != nil {
		return err
	}
	version := binary.LittleEndian.Uint32(buf[4:])
	if string(buf[:4]) != "GGUF" || (version != 2 && version != 3) {
		return errors.New("expected a little-endian GGUF v2 or v3 header")
	}
	return nil
}

func validatePin(pin string) error {
	if pin == "" {
		return nil
	}
	b, err := hex.DecodeString(pin)
	if err != nil || len(b) != digest {
		return errors.New("sha256 requires exactly 64 hexadecimal digits")
	}
	return nil
}
func matches(pin string, sum []byte) bool {
	return pin == "" || strings.EqualFold(pin, hex.EncodeToString(sum))
}

func readFooter(f *os.File, info os.FileInfo, pin string) (layout, [digest]byte, error) {
	var h [header]byte
	var model [digest]byte
	if _, err := f.ReadAt(h[:], 0); err != nil {
		return layout{}, model, err
	}
	if string(h[:8]) != magic {
		return layout{}, model, errors.New("unknown recovery format")
	}
	l, err := plan(int64(binary.LittleEndian.Uint64(h[8:])))
	if err != nil {
		return layout{}, model, err
	}
	if info.Size() != l.bytes() {
		return layout{}, model, errors.New("recovery file has the wrong length")
	}
	if _, err = f.ReadAt(model[:], info.Size()-2*digest); err != nil {
		return layout{}, model, err
	}
	if !matches(pin, model[:]) {
		return layout{}, model, errors.New("recovery file disagrees with the expected model SHA-256")
	}
	return l, model, nil
}

func hashFile(ctx context.Context, f *os.File) ([digest]byte, error) {
	var result [digest]byte
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return result, err
	}
	h := sha256.New()
	info, err := f.Stat()
	if err != nil {
		return result, err
	}
	if _, err := io.CopyBuffer(h, measured(ctx, f, "readback", info.Size()), make([]byte, 1<<20)); err != nil {
		return result, err
	}
	copy(result[:], h.Sum(nil))
	return result, nil
}
