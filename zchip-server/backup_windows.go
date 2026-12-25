//go:build windows

package main

import (
	"os"
	"path/filepath"
	"syscall"
)

// On a volume supporting hard links, retain the original file itself under
// a new exclusive name. Renaming the staged replacement onto the old name
// then leaves two independent files. If another link or writer exists, use
// the ordinary verified copy. Hold the no-write handle through the last pre-swap check.
func linkOriginal(path, staged string, info os.FileInfo) (string, *os.File) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return "", nil
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_DELETE, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return "", nil
	}
	f := os.NewFile(uintptr(h), path)
	var meta syscall.ByHandleFileInformation
	current, err := f.Stat()
	if err != nil || !os.SameFile(info, current) || syscall.GetFileInformationByHandle(h, &meta) != nil || meta.NumberOfLinks != 1 {
		f.Close()
		return "", nil
	}
	name := path + ".bak-" + filepath.Base(staged)[len(".zchip-repair-"):]
	if err := os.Link(path, name); err != nil {
		f.Close()
		return "", nil
	}
	st, err := os.Lstat(name)
	if err != nil || !os.SameFile(info, st) {
		os.Remove(name)
		f.Close()
		return "", nil
	}
	return name, f
}
