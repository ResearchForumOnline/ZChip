//go:build linux || darwin

package gguf

import "syscall"

func available(dir string) (uint64, error) {
	var fs syscall.Statfs_t
	if err := syscall.Statfs(dir, &fs); err != nil {
		return 0, err
	}
	if fs.Bavail <= 0 || fs.Bsize <= 0 {
		return 0, nil
	}
	return uint64(fs.Bavail) * uint64(fs.Bsize), nil
}
