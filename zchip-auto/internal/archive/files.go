//go:build windows && amd64

package archive

import (
	"archive/zip"
	"bufio"
	"context"
	"errors"
	"fmt"
	kflate "github.com/klauspost/compress/flate"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unicode/utf8"
)

func localName(path string) (string, error) {
	if path == "" || strings.HasPrefix(path, "//") || strings.HasPrefix(path, "\\\\") {
		return "", errors.New("choose a local file or folder")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		vol := filepath.VolumeName(absolute)
		if len(vol) != 2 || vol[1] != ':' || strings.Contains(absolute[2:], ":") {
			return "", errors.New("use an ordinary drive path")
		}
	}
	if !localVolume(absolute) {
		return "", errors.New("choose a local drive")
	}
	return absolute, nil
}
func safeComponent(name string) bool {
	if name == "" || name == "." || name == ".." || !utf8.ValidString(name) || strings.ContainsAny(name, "\\/:*?\"<>|") || strings.HasSuffix(name, " ") || strings.HasSuffix(name, ".") {
		return false
	}
	for _, r := range name {
		if r < 32 || r == 127 {
			return false
		}
	}
	stem, _, _ := strings.Cut(strings.ToUpper(name), ".")
	switch strings.TrimSpace(stem) {
	case "CON", "NUL", "AUX", "PRN", "CONIN$", "CONOUT$":
		return false
	}
	if len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && stem[3] >= '1' && stem[3] <= '9' {
		return false
	}
	return true
}

// Windows can supply an 8.3 name for a normal directory, including TEMP.
// Expand only a spelling that Windows itself confirms. Reject redirected
// components on both paths and require the same existing file identity.
func ordinarySpelling(path, resolved string) bool {
	resolved = filepath.Clean(resolved)
	if len(path) > 3 && CheckPath(path) != nil {
		return false
	}
	if strings.EqualFold(path, resolved) {
		return true
	}
	if !strings.Contains(path, "~") || CheckPath(resolved) != nil {
		return false
	}
	ptr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	buf := make([]uint16, 32768)
	n, err := syscall.GetLongPathName(ptr, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 || n >= uint32(len(buf)) ||
		!strings.EqualFold(syscall.UTF16ToString(buf[:n]), resolved) {
		return false
	}
	left, err := os.Lstat(path)
	if err != nil {
		return false
	}
	right, err := os.Lstat(resolved)
	return err == nil && os.SameFile(left, right)
}

func collect(ctx context.Context, paths []string, dest string) ([]entry, error) {
	if len(paths) == 0 {
		return nil, errors.New("no input")
	}
	output, err := localName(dest)
	if err != nil {
		return nil, err
	}
	parent := filepath.Dir(output)
	resolved, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return nil, err
	}
	if !ordinarySpelling(parent, resolved) {
		return nil, errors.New("output folder cannot be a link")
	}
	output = filepath.Join(resolved, filepath.Base(output))
	var items []entry
	used := make(map[string]bool)
	for _, input := range paths {
		src, err := localName(input)
		if err != nil {
			return nil, err
		}
		if filepath.Dir(src) == src {
			return nil, errors.New("select a folder inside the drive")
		}
		check, err := filepath.EvalSymlinks(src)
		if err != nil {
			return nil, err
		}
		if !ordinarySpelling(src, check) {
			return nil, errors.New("linked sources are not supported")
		}
		src = filepath.Clean(check)
		if strings.EqualFold(output, src) || strings.HasPrefix(strings.ToLower(output), strings.ToLower(src+string(os.PathSeparator))) {
			return nil, errors.New("choose an output outside the source")
		}
		err = filepath.WalkDir(src, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if e := ctx.Err(); e != nil {
				return e
			}
			fi, e := d.Info()
			if e != nil {
				return e
			}
			if !fi.IsDir() && !fi.Mode().IsRegular() || fi.Mode()&os.ModeSymlink != 0 || special(fi) {
				return fmt.Errorf("links and special files are not supported: %s", p)
			}
			if !safeComponent(d.Name()) {
				return fmt.Errorf("cannot safely store this file name: %q", d.Name())
			}
			relative, e := filepath.Rel(filepath.Dir(src), p)
			if e != nil {
				return e
			}
			name := filepath.ToSlash(relative)
			if !fs.ValidPath(name) || len(name) > 65000 || !filepath.IsLocal(relative) {
				return errors.New("unsafe or excessive name")
			}
			key := strings.ToLower(name)
			if used[key] {
				return fmt.Errorf("duplicate archive name %q", name)
			}
			used[key] = true
			if fi.IsDir() {
				name += "/"
			}
			items = append(items, entry{name, p, fi})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return items, nil
}
func verify(ctx context.Context, archive string, items []entry, count ...*int) error {
	return verifyWithScratch(ctx, archive, items, nil, count...)
}
func verifyWithScratch(ctx context.Context, archive string, items []entry, scratch *queueScratch, count ...*int) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	var proc *syscall.Proc
	var stream streamFunctions
	if fastReader && nativeCheck && availableRAM() >= minMemory {
		for _, f := range z.File {
			if eligible(f) || (nativeStream && incremental(f)) {
				var e error
				proc, e = verifiedReader()
				if e != nil {
					return fmt.Errorf("cannot validate the verification library. Restore the complete package or choose low memory: %w", e)
				}
				if proc == nil {
					break
				}
				defer proc.Dll.Release()
				if nativeStream {
					stream, e = loadStream(proc)
					if e != nil {
						return e
					}
				}
				break
			}
		}
	}
	if len(z.File) != len(items) {
		return errors.New("mismatched ZIP entry count")
	}
	b := make([]byte, 131072)
	for i, f := range z.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		if f.Name != items[i].name {
			return errors.New("entry out of order")
		}
		if items[i].info.IsDir() {
			if !f.FileInfo().IsDir() || f.UncompressedSize64 != 0 {
				return errors.New("incorrect folder record")
			}
			continue
		}
		if f.UncompressedSize64 != uint64(items[i].info.Size()) {
			return errors.New("file length mismatch")
		}
		if _, e := index(f); e != nil {
			return fmt.Errorf("verify part map of %q: %w", f.Name, e)
		}
		if fastReader {
			if proc != nil && nativeStream && incremental(f) {
				z.RegisterDecompressor(zip.Deflate, stream.reader(f.CompressedSize64))
			} else {
				z.RegisterDecompressor(zip.Deflate, boundedVerifier(proc, f, kflate.NewReader, scratch))
			}
		}
		// Always verify the full unbroken ZIP stream and CRC from disk.
		// The single-worker path uses f.Open and no random-access source.
		if _, e := unpackEntry(ctx, nil, f, io.Discard, 1, b); e != nil {
			return fmt.Errorf("verify %q: %w", f.Name, e)
		}
		if proc != nil && eligible(f) && len(count) > 0 {
			(*count[0])++
		} else if proc != nil && nativeStream && incremental(f) && len(count) > 1 {
			(*count[1])++
		}
	}
	return nil
}

// Output is staged in the destination directory. The no-replace commit never
// truncates an existing archive, even when another producer wins the race.
func publishLocal(ctx context.Context, paths []string, dest string, cfg options, check bool) (r report, err error) {
	target, e := localName(dest)
	if e != nil {
		return r, e
	}
	if !safeComponent(filepath.Base(target)) || !strings.EqualFold(filepath.Ext(target), ".zip") {
		return r, errors.New("choose a new name ending in .zip")
	}
	if _, e = os.Lstat(target); e == nil {
		return r, os.ErrExist
	} else if !os.IsNotExist(e) {
		return r, e
	}
	items, e := collect(ctx, paths, target)
	if e != nil {
		return r, e
	}
	if e = hasRoom(filepath.Dir(target), 0, 0, 0); e != nil {
		return r, e
	}
	f, e := os.CreateTemp(filepath.Dir(target), ".zchip-*.partial")
	if e != nil {
		return r, e
	}
	temp := f.Name()
	defer func() {
		f.Close()
		if e := os.Remove(temp); e != nil && !os.IsNotExist(e) {
			err = errors.Join(err, fmt.Errorf("could not remove staging file %q: %w", temp, e))
		}
	}()
	buffer := bufio.NewWriterSize(&spaceWriter{file: f, dir: filepath.Dir(target)}, 256<<10)
	r, err = pack(ctx, buffer, items, cfg)
	if err != nil {
		return
	}
	if err = buffer.Flush(); err != nil {
		return
	}
	if err = f.Sync(); err != nil {
		return
	}
	if err = f.Close(); err != nil {
		return
	}
	if check {
		if err = verifyWithScratch(ctx, temp, items, cfg.scratch, &r.NativeVerified, &r.StreamVerified); err != nil {
			return
		}
	}
	if err = ctx.Err(); err != nil {
		return
	}
	err = commitFile(temp, target)
	return
}

// Check every 8 MiB of output, including after expansion. Never reserve
// a whole input-sized archive before compression. Free space may change.
type spaceWriter struct {
	file   *os.File
	dir    string
	budget int
}

func (w *spaceWriter) Write(p []byte) (int, error) {
	if len(p) > w.budget {
		w.budget = max(8<<20, len(p))
		if e := hasRoom(w.dir, uint64(w.budget), 0, 0); e != nil {
			w.budget = len(p)
			if e = hasRoom(w.dir, uint64(len(p)), 0, 0); e != nil {
				return 0, e
			}
		}
	}
	n, err := w.file.Write(p)
	w.budget -= n
	return n, err
}
