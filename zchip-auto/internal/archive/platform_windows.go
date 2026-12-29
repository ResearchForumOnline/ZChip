//go:build windows && amd64

package archive

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

func special(fi os.FileInfo) bool {
	rec, ok := fi.Sys().(*syscall.Win32FileAttributeData)
	return ok && rec.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
func commitFile(src, dst string) error {
	a, err := syscall.UTF16PtrFromString(src)
	if err != nil {
		return err
	}
	b, err := syscall.UTF16PtrFromString(dst)
	if err != nil {
		return err
	}
	return syscall.MoveFile(a, b)
}

func commitFolder(src, dst string) error { return commitFile(src, dst) }
func hasRoom(dir string, required uint64, _ int64, files int) error {
	path, err := syscall.UTF16PtrFromString(dir + string(os.PathSeparator))
	if err != nil {
		return err
	}
	var free uint64
	code, _, e := syscall.NewLazyDLL("kernel32.dll").NewProc("GetDiskFreeSpaceExW").Call(uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(&free)), 0, 0)
	if code == 0 {
		return e
	}
	if required+(256<<20)+uint64(files)*4096 > free {
		return errors.New("operation would leave less than 256 MiB on the destination")
	}
	return nil
}

func localVolume(path string) bool {
	addr, err := syscall.UTF16PtrFromString(filepath.VolumeName(path) + string(os.PathSeparator))
	if err != nil {
		return false
	}
	n, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(addr)))
	return n == 2 || n == 3 || n == 6
}
