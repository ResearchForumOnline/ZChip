//go:build windows && amd64

package zipui

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// This mode processes only its own deterministic fixtures, requires a separate
// empty local directory, never shows a window and never removes anything.
func selfCheck(program, folder string) error {
	if _, err := inspect(folder, true); err != nil {
		return err
	}
	path, err := syscall.UTF16PtrFromString(folder)
	if err != nil {
		return err
	}
	// Keep the selected directory open without delete sharing during the check.
	handle, err := syscall.CreateFile(path, syscall.GENERIC_READ, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS|syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(handle)
	if _, err := inspect(folder, true); err != nil {
		return err
	}
	f, err := os.Open(folder)
	if err != nil {
		return err
	}
	_, readErr := f.Readdirnames(1)
	f.Close()
	if readErr != io.EOF {
		return errors.New("an empty test directory is required")
	}
	dest := filepath.Join(folder, "ZIPs")
	if err := os.Mkdir(dest, 0700); err != nil {
		return err
	}
	expected := [][]byte{bytes.Repeat([]byte("ZChip Auto 0123456789\n"), 55000), []byte("Second local file\n")}
	names := []string{filepath.Join(folder, "Demo & test.bin"), filepath.Join(folder, "Notes α.txt")}
	for i, p := range names {
		if err := createCheckFile(p, expected[i]); err != nil {
			return err
		}
	}
	a, err := newWindow(program)
	if err != nil {
		return err
	}
	defer func() { user.NewProc("DestroyWindow").Call(a.hwnd); active = nil }()
	if visible, _, _ := user.NewProc("IsWindowVisible").Call(a.hwnd); visible != 0 {
		return errors.New("hidden check was visible")
	}
	a.checkOutput = dest
	a.add(names)
	if a.Problem != "" || len(a.Rows) != 2 {
		return errors.New("could not queue both check files")
	}
	// Exercise the actual renderer and action binding without reading the screen.
	dc, _, err := gdi.NewProc("CreateCompatibleDC").Call(0)
	if dc == 0 {
		return err
	}
	bmp, _, err := gdi.NewProc("CreateBitmap").Call(995, 715, 1, 32, 0)
	if bmp == 0 {
		gdi.NewProc("DeleteDC").Call(dc)
		return err
	}
	old, _, _ := choose.Call(dc, bmp)
	user.NewProc("SendMessageW").Call(a.hwnd, 0x318, dc, 0)
	choose.Call(dc, old)
	free.Call(bmp)
	gdi.NewProc("DeleteDC").Call(dc)
	found := false
	for _, t := range a.targets {
		if t.id == idStart {
			found = true
		}
	}
	if !found {
		return errors.New("missing create action")
	}
	a.action(idStart)
	peek, dispatch := user.NewProc("PeekMessageW"), user.NewProc("DispatchMessageW")
	for a.Busy {
		var m msg
		if n, _, _ := peek.Call(uintptr(unsafe.Pointer(&m)), a.hwnd, wmState, wmState, 1); n != 0 {
			dispatch.Call(uintptr(unsafe.Pointer(&m)))
		} else {
			time.Sleep(5 * time.Millisecond)
		}
	}
	if a.Problem != "" {
		return errors.New(a.Problem)
	}
	if !a.Finished || a.count() != len(expected) {
		return errors.New("incomplete save sequence")
	}
	var log strings.Builder
	log.WriteString("PASS\r\nHidden desktop and local ZIP engine\r\n")
	for i, f := range a.Rows {
		if f.Path != names[i] || f.First < 1 || f.Last < 1 {
			return errors.New("incomplete worker assignment")
		}
		if err := verifyCheckFile(f, expected[i]); err != nil {
			return err
		}
		fmt.Fprintf(&log, "File %d matched all %d bytes. Worker limit %d to %d, %d changes.\r\n", i+1, len(expected[i]), f.First, f.Last, f.Switches)
	}
	return createCheckFile(filepath.Join(folder, "check.txt"), []byte(log.String()))
}
func createCheckFile(name string, data []byte) error {
	out, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err = out.Write(data); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
func verifyCheckFile(f item, want []byte) error {
	same := func(r io.Reader) bool {
		got, err := io.ReadAll(io.LimitReader(r, int64(len(want))+1))
		return err == nil && bytes.Equal(got, want)
	}
	source, err := os.Open(f.Path)
	if err != nil {
		return err
	}
	intact := same(source)
	source.Close()
	if !intact {
		return errors.New("the original changed")
	}
	z, err := zip.OpenReader(f.Output)
	if err != nil {
		return err
	}
	defer z.Close()
	if len(z.File) != 1 || z.File[0].Name != filepath.Base(f.Path) {
		return errors.New("unexpected ZIP entry")
	}
	entry, err := z.File[0].Open()
	if err != nil {
		return err
	}
	valid := same(entry)
	entry.Close()
	if !valid {
		return errors.New("ZIP data differs from the fixture")
	}
	return nil
}
