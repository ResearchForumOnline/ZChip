package main

import (
	"errors"
	"io"
	"os"
)

// Derive only the first group's geometry from the production layout rules
// in gguf/format.go. The experiment never opens the sidecar.
const sampleBytes int64 = 30130932032

type geometry struct {
	SourceBytes  int64 `json:"source_bytes"`
	SourceBlocks int64 `json:"source_blocks"`
	Groups       int64 `json:"groups"`
	GroupBlocks  int64 `json:"first_group_blocks"`
	Lanes        int64 `json:"first_group_lanes"`
}

func layout(size int64) geometry {
	ceil := func(a, b int64) int64 { return (a + b - 1) / b }
	count := ceil(size, blockBytes)
	groups := ceil(count, 128*128)
	per := ceil(count, groups)
	return geometry{size, count, groups, per, ceil(per, 128)}
}

func readPair(r io.ReaderAt, g geometry) ([]byte, error) {
	if g != layout(sampleBytes) || 127*g.Lanes+1 >= g.GroupBlocks {
		return nil, errors.New("unexpected lane geometry")
	}
	raw := make([]byte, blocks*blockBytes)
	for row := int64(0); row < blocks/2; row++ {
		from := row * 2 * blockBytes
		dst := raw[from : from+2*blockBytes]
		n, err := r.ReadAt(dst, row*g.Lanes*blockBytes)
		if n != len(dst) || err != nil {
			return nil, errors.New("short or failed lane read")
		}
	}
	return raw, nil
}

func sample(path string) ([]byte, geometry, error) {
	fail := errors.New("expected an unchanged regular Fit 3 IQ3_S file of the specified size")
	before, err := os.Lstat(path)
	if err != nil || !before.Mode().IsRegular() || before.Size() != sampleBytes {
		return nil, geometry{}, fail
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, geometry{}, fail
	}
	defer f.Close()
	same := func(current os.FileInfo, err error) bool {
		return err == nil && current.Mode().IsRegular() && os.SameFile(before, current) &&
			before.Size() == current.Size() && before.ModTime().Equal(current.ModTime())
	}
	if !same(f.Stat()) {
		return nil, geometry{}, fail
	}
	g := layout(before.Size())
	raw, err := readPair(f, g)
	if err != nil || string(raw[:4]) != "GGUF" || !same(f.Stat()) || !same(os.Lstat(path)) {
		return nil, geometry{}, fail
	}
	return raw, g, nil
}
