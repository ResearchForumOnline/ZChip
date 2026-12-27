package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
)

// ScanPackedFile streams a uniform V14 file without modifying it. Each full
// block ends on both a word and a byte boundary. Reject trailing bytes,
// non-zero padding, changed metadata, partial reads and non-regular files.
func ScanPackedFile(path string, n int) (VaultCounters, error) {
	return localFileScans.scanFile(path, n)
}

func (p *packedFilePlan) scanFile(path string, n int) (VaultCounters, error) {
	size, err := packedSize(n)
	if err != nil {
		return VaultCounters{}, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return VaultCounters{}, err
	}
	if !info.Mode().IsRegular() || info.Size() != int64(size) {
		return VaultCounters{}, fmt.Errorf("expected a regular file with %d bytes for %d words", size, n)
	}
	f, err := os.Open(path)
	if err != nil {
		return VaultCounters{}, err
	}
	defer f.Close()
	same := func(st os.FileInfo, e error) bool {
		return e == nil && os.SameFile(info, st) && st.Size() == info.Size() && st.ModTime().Equal(info.ModTime())
	}
	if !same(f.Stat()) {
		return VaultCounters{}, fmt.Errorf("file changed before scan")
	}
	const blockWords = 1 << 20
	buf := make([]byte, min(size, blockWords*7/4))
	var total Vault
	for n > 0 {
		words := min(n, blockWords)
		bytes, _ := packedSize(words)
		if _, err := io.ReadFull(f, buf[:bytes]); err != nil {
			return VaultCounters{}, err
		}
		if err := checkPackedSize(buf[:bytes], words); err != nil {
			return VaultCounters{}, err
		}
		total.add(p.scan(buf[:bytes], words, size))
		n -= words
	}
	if !same(f.Stat()) || !same(os.Lstat(path)) {
		return VaultCounters{}, fmt.Errorf("file changed during scan")
	}
	c := total.Counters()
	c.Files = 1
	c.Bytes = int64(size)
	return c, nil
}

func cmdScan(args []string) int {
	if len(args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: vault scan FILE WORDS")
		return 2
	}
	n, err := strconv.Atoi(args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	c, err := ScanPackedFile(args[0], n)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("read-only: bytes=%d valid=%d detected=%d recoverable=%d rejected=%d\n", c.Bytes, c.Valid, c.Detected, c.Recovered, c.Rejected)
	if c.Rejected > 0 {
		return 1
	}
	if c.Detected > 0 {
		return 3
	}
	return 0
}
