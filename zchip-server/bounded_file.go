package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

// Bounds apply to metadata and the small ZCMIND14 assistant, independently
// of the size of a raw packed vault stream or a server's hosted model.
const (
	maxStateBytes       = 64 << 10
	maxConfigBytes      = 1 << 20
	maxCalibrationBytes = 4 << 20
	maxCertificateBytes = 8 << 20
	maxLegacyLogBytes   = 16 << 20
	maxMindBytes        = 64 << 20
	maxMindHeaderBytes  = 1 << 20
)

var errFileLimit = errors.New("exceeds file size limit")

// Check before opening so a named pipe cannot block startup. Check the
// opened handle too, since another process may have replaced the path.
// No read grows its buffer if the file changes after Stat.
func readBoundedFile(path string, limit int64) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: expected a regular file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: expected a regular file", path)
	}
	if info.Size() < 0 || info.Size() > limit {
		return nil, fmt.Errorf("%s: %w of %d bytes", path, errFileLimit, limit)
	}
	data := make([]byte, info.Size())
	if _, err := io.ReadFull(f, data); err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	var extra [1]byte
	if n, err := f.Read(extra[:]); n != 0 || err != io.EOF {
		if err != nil && err != io.EOF {
			return nil, err
		}
		return nil, fmt.Errorf("%s: file grew while reading", path)
	}
	return data, nil
}

func readMindFile(path string) ([]byte, error) {
	data, err := readBoundedFile(path, maxMindBytes)
	if err != nil {
		return nil, err
	}
	// Bound JSON decoding separately from binary weight storage.
	if len(data) >= 12 && string(data[:8]) == agentMagic && binary.LittleEndian.Uint32(data[8:12]) > maxMindHeaderBytes {
		return nil, fmt.Errorf("%s: ZCMIND14 header %w of %d bytes", path, errFileLimit, maxMindHeaderBytes)
	}
	return data, nil
}

func legacyFileLimit(name string) int64 {
	switch name {
	case "state.json":
		return maxStateBytes
	case "calibration.json":
		return maxCalibrationBytes
	case "decisions.jsonl":
		return maxLegacyLogBytes
	default:
		return maxConfigBytes
	}
}

// Concurrent first launches must not overwrite a state file that appeared
// between the destination check and the end of the legacy read.
func writeLegacyCopy(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}
