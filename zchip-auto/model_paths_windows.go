//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"
	"unsafe"

	"zchip-code/gguf"
)

var (
	errModelUnsafe  = errors.New("model checks require an ordinary file on a fixed local drive without linked or offline paths")
	errModelDisk    = errors.New("Windows could not identify one safe local disk for this model. Check postponed")
	errModelHistory = errors.New("Windows disk retry history could not be verified. Check postponed")
	errModelRetry   = errors.New("Windows logged a disk retry for this model drive in the past 24 hours. Check postponed")
	errModelRoots   = errors.New("some model locations could not be inspected safely")
)

// Reserved device basenames remain unsafe with an extension or a space
// before the extension. This check is lexical and never probes a device.
func modelDeviceName(part string) bool {
	name, _, _ := strings.Cut(part, ".")
	name = strings.ToUpper(strings.TrimRight(name, " "))
	switch name {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$", "CLOCK$":
		return true
	}
	if strings.HasPrefix(name, "COM") || strings.HasPrefix(name, "LPT") {
		suffix := name[3:]
		return suffix != "" && strings.Contains("0123456789¹²³", suffix) && utf8.RuneCountInString(suffix) == 1
	}
	return false
}

// Decline UNC, device paths, ADS, traversal, reserved names and Win32 aliases
// before normalisation. Allow only a canonical drive-letter path.
func modelDrive(path string) (string, error) {
	if len(path) < 3 || len(path) > 4096 || !utf8.ValidString(path) ||
		!((path[0] >= 'A' && path[0] <= 'Z') || (path[0] >= 'a' && path[0] <= 'z')) ||
		path[1:3] != ":\\" || strings.Count(path, "\\") > 48 {
		return "", errModelUnsafe
	}
	if len(path) > 3 {
		for _, part := range strings.Split(path[3:], "\\") {
			if modelDeviceName(part) || part == "" || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") ||
				strings.ContainsAny(part, "/:*?\"<>|") || strings.IndexFunc(part, func(r rune) bool { return r < 32 }) >= 0 {
				return "", errModelUnsafe
			}
		}
	}
	return path[:3], nil
}

// A drive letter can alias a UNC share or a SUBST path. Check the local
// object-manager binding first, before attempting to open that drive.
func modelFixedDrive(root string) bool {
	name, _ := syscall.UTF16PtrFromString(root[:2])
	var buf [1024]uint16
	ok, _, _ := kernel32w.NewProc("QueryDosDeviceW").Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if ok == 0 {
		return false
	}
	n, found := strings.CutPrefix(syscall.UTF16ToString(buf[:]), "\\Device\\HarddiskVolume")
	if !found || n == "" || strings.Trim(n, "0123456789") != "" {
		return false
	}
	dir, _ := syscall.UTF16PtrFromString(root)
	kind, _, _ := kernel32w.NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(dir)))
	return kind == 3 // DRIVE_FIXED
}

// Walk from the drive root, opening each component itself, never its reparse
// target. Hold the ancestors without delete sharing during descent. Only
// configuration and approved revision directories request read access.
// The caller owns the final handle.
func openModelPath(path string, read bool) (*os.File, bool, error) {
	root, err := modelDrive(path)
	if err != nil || !modelFixedDrive(root) {
		return nil, false, errModelUnsafe
	}
	var ancestors []syscall.Handle
	defer func() {
		for _, h := range ancestors {
			syscall.CloseHandle(h)
		}
	}()
	for end := 3; ; {
		last := end == len(path)
		ptr, err := syscall.UTF16PtrFromString("\\\\?\\" + path[:end])
		if err != nil {
			return nil, false, errModelUnsafe
		}
		access := uint32(0x80) // FILE_READ_ATTRIBUTES
		if last && read {
			access = syscall.GENERIC_READ
		}
		h, err := syscall.CreateFile(ptr, access, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil,
			syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS|syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
		if err != nil {
			return nil, false, err
		}
		var info syscall.ByHandleFileInformation
		kind, typeErr := syscall.GetFileType(h)
		infoErr := syscall.GetFileInformationByHandle(h, &info)
		dir := info.FileAttributes&syscall.FILE_ATTRIBUTE_DIRECTORY != 0
		// Reparse points include junctions, mounted volumes and cloud
		// placeholders. Do not hydrate a file as part of discovery.
		const blocked = syscall.FILE_ATTRIBUTE_REPARSE_POINT | 0x40 | 0x1000 | 0x40000 | 0x400000
		if typeErr != nil || kind != syscall.FILE_TYPE_DISK || infoErr != nil || info.FileAttributes&blocked != 0 ||
			(!dir && (!last || info.NumberOfLinks != 1)) {
			syscall.CloseHandle(h)
			return nil, false, errModelUnsafe
		}
		if last {
			return os.NewFile(uintptr(h), path), dir, nil
		}
		ancestors = append(ancestors, h)
		start := end
		if start != 3 {
			start++
		}
		offset := strings.IndexByte(path[start:], '\\')
		if offset < 0 {
			end = len(path)
		} else {
			end = start + offset
		}
	}
}

func modelIsDir(path string) (bool, error) {
	f, dir, err := openModelPath(path, false)
	if err != nil {
		return false, err
	}
	return dir, f.Close()
}

func ensureLocalPath(path string) error {
	_, err := modelIsDir(path)
	return err
}

// Load non-core Windows libraries by their absolute system paths.
func modelSystemDLL(base string) (*syscall.DLL, error) {
	var buf [512]uint16
	n, _, _ := kernel32w.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 || n >= uintptr(len(buf)) {
		return nil, errModelDisk
	}
	return syscall.LoadDLL(filepath.Join(syscall.UTF16ToString(buf[:n]), base))
}

type modelLocations struct{ downloads, local, home, ollama, talkHome string }

func currentModelLocations() (modelLocations, error) {
	loc := modelLocations{talkHome: os.Getenv("TALKTOAI_CODE_HOME")}
	ole, err := modelSystemDLL("ole32.dll")
	if err != nil {
		return loc, errModelRoots
	}
	defer ole.Release()
	free, err := ole.FindProc("CoTaskMemFree")
	folder := shell32.NewProc("SHGetKnownFolderPath")
	if err != nil || folder.Find() != nil {
		return loc, errModelRoots
	}
	var incomplete error
	get := func(id syscall.GUID) string {
		var value *uint16
		// KF_FLAG_DONT_VERIFY lets us reject redirected network locations
		// without asking the shell to open or create them.
		result, _, _ := folder.Call(uintptr(unsafe.Pointer(&id)), 0x4000, 0, uintptr(unsafe.Pointer(&value)))
		if value != nil {
			defer free.Call(uintptr(unsafe.Pointer(value)))
		}
		if result != 0 || value == nil {
			incomplete = errModelRoots
			return ""
		}
		n, _, _ := kernel32w.NewProc("lstrlenW").Call(uintptr(unsafe.Pointer(value)))
		if n == 0 || n > 4096 {
			incomplete = errModelRoots
			return ""
		}
		return syscall.UTF16ToString(unsafe.Slice(value, int(n)))
	}
	loc.downloads = get(syscall.GUID{Data1: 0x374de290, Data2: 0x123f, Data3: 0x4565, Data4: [8]byte{0x91, 0x64, 0x39, 0xc4, 0x92, 0x5e, 0x46, 0x7b}})
	loc.local = get(syscall.GUID{Data1: 0xf1b32785, Data2: 0x6fba, Data3: 0x4fcf, Data4: [8]byte{0x9d, 0x55, 0x7b, 0x8e, 0x7f, 0x15, 0x70, 0x91}})
	loc.ollama = os.Getenv("OLLAMA_MODELS")
	if loc.ollama == "" {
		loc.home = get(syscall.GUID{Data1: 0x5e6c858f, Data2: 0x0e22, Data3: 0x4760, Data4: [8]byte{0x9a, 0xfe, 0xea, 0x33, 0x17, 0xb6, 0x71, 0x73}})
	}
	return loc, incomplete
}

// Only the two model location fields are used. Never log configuration
// contents, accept an arbitrary filename or read a model during discovery.
func talkModelRoots(state string) ([]string, error) {
	// Check the original spelling before filepath.Join can remove traversal
	// or reinterpret a drive-relative location.
	if _, err := modelDrive(state); err != nil || len(state) == 3 {
		return nil, errModelRoots
	}
	roots := []string{filepath.Join(state, "models")}
	f, dir, err := openModelPath(filepath.Join(state, "config.json"), true)
	if errors.Is(err, os.ErrNotExist) {
		return roots, nil
	}
	if err != nil {
		return roots, errModelRoots
	}
	defer f.Close()
	if dir {
		return roots, errModelRoots
	}
	const max = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil || len(raw) > max || !utf8.Valid(raw) {
		return roots, errModelRoots
	}
	var cfg struct {
		Root string `json:"model_download_root"`
		Qwen string `json:"qwen4_model_root"`
	}
	// TalkToAi's desktop settings reader accepts UTF-8 with an optional BOM.
	if json.Unmarshal(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf}), &cfg) != nil {
		return roots, errModelRoots
	}
	var incomplete error
	for _, path := range []string{cfg.Root, cfg.Qwen} {
		if path == "" {
			continue
		}
		if _, err := modelDrive(path); err != nil {
			incomplete = errModelRoots
			continue
		}
		roots = append(roots, path)
	}
	return roots, incomplete
}

const talkFitRevision = "2f5f32af3dc60094c353c0866d1c215429d9804d"

func modelHex(s string, n int) bool { return len(s) == n && strings.Trim(s, "0123456789abcdef") == "" }

// The only enumeration is one bounded level immediately inside an exact
// model repository. No traversal of Downloads or the user's model library.
func modelRevisions(repo string) ([]string, error) {
	f, dir, err := openModelPath(repo, true)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errModelRoots
	}
	defer f.Close()
	if !dir {
		return nil, errModelRoots
	}
	const limit = 32
	names, err := f.Readdirnames(limit + 1)
	if err != nil && err != io.EOF {
		return nil, errModelRoots
	}
	var incomplete error
	if len(names) > limit {
		names = names[:limit]
		incomplete = errModelRoots
	}
	var out []string
	for _, rev := range names {
		if modelHex(rev, 40) && (rev != talkFitRevision || filepath.Base(repo) != "SpectraMind-Q-ZChip-GGUF") {
			out = append(out, rev)
		}
	}
	sort.Strings(out)
	if filepath.Base(repo) == "SpectraMind-Q-ZChip-GGUF" {
		out = append([]string{talkFitRevision}, out...)
	}
	return out, incomplete
}

func discoverModelPaths(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	loc, err := currentModelLocations()
	paths, scanErr := discoverAtModelLocations(ctx, loc)
	if scanErr != nil {
		return paths, scanErr
	}
	return paths, err
}

// Restrict an explicit preview to one profile. In particular, do not look
// up Downloads, Ollama or the default desktop and Store locations here.
func discoverTalkProfile(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	home := os.Getenv("TALKTOAI_CODE_HOME")
	if home == "" {
		return nil, errors.New("set TALKTOAI_CODE_HOME to the local TalkToAi profile directory")
	}
	return discoverAtModelLocations(ctx, modelLocations{talkHome: home})
}

// Recheck all components and inspect the same attributes-only handle.
// Do not reopen the discovered pathname with os.Stat or read model data.
func talkModelBytes(path string) (int64, error) {
	f, dir, err := openModelPath(path, false)
	if err != nil {
		return 0, errModelRoots
	}
	defer f.Close()
	if dir {
		return 0, errModelRoots
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return 0, errModelRoots
	}
	return info.Size(), nil
}

func discoverAtModelLocations(ctx context.Context, loc modelLocations) ([]string, error) {
	var paths []string
	var incomplete error
	seen := map[string]bool{}
	probe := func(dir string, names []string) {
		if ctx.Err() != nil || dir == "" {
			return
		}
		if _, err := modelDrive(dir); err != nil {
			incomplete = errModelRoots
			return
		}
		isDir, err := modelIsDir(dir)
		if errors.Is(err, os.ErrNotExist) {
			return
		}
		if err != nil || !isDir {
			incomplete = errModelRoots
			return
		}
		for _, name := range names {
			if ctx.Err() != nil {
				return
			}
			if len(paths) >= maxModelPaths {
				incomplete = errModelRoots
				return
			}
			path := filepath.Join(dir, name)
			key := strings.ToLower(path)
			if seen[key] {
				continue
			}
			seen[key] = true
			isDir, err := modelIsDir(path)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil || isDir {
				incomplete = errModelRoots
				continue
			}
			paths = append(paths, path)
		}
	}
	all := gguf.ModelNames()
	probe(loc.downloads, all)
	ollama := loc.ollama
	if ollama == "" && loc.home != "" {
		if _, err := modelDrive(loc.home); err == nil {
			ollama = filepath.Join(loc.home, ".ollama", "models")
		} else {
			incomplete = errModelRoots
		}
	}
	if ollama != "" {
		if _, err := modelDrive(ollama); err == nil {
			var hashes []string
			for _, name := range ollamaModelNames() {
				if strings.HasPrefix(name, "sha256-") && modelHex(name[7:], 64) {
					hashes = append(hashes, name)
				}
			}
			probe(filepath.Join(ollama, "blobs"), hashes)
		} else {
			incomplete = errModelRoots
		}
	}
	var states []string
	if loc.talkHome != "" {
		// The portable desktop can set this independently of Windows known
		// folders. Apply the same drive and reparse checks to the profile.
		if len(loc.talkHome) <= 3 {
			incomplete = errModelRoots
		} else if dir, err := modelIsDir(loc.talkHome); err != nil || !dir {
			incomplete = errModelRoots
		} else {
			states = append(states, loc.talkHome)
		}
	}
	if loc.local != "" {
		if _, err := modelDrive(loc.local); err != nil {
			incomplete = errModelRoots
		} else {
			const storeFamily = "talktoai.TalkToAiCode-AICodingStudio_hj8h1ht46zkh6"
			states = append(states,
				filepath.Join(loc.local, "TalkToAiCode"),
				filepath.Join(loc.local, "TalkToAiCodeStore"),
				filepath.Join(loc.local, "Packages", storeFamily, "LocalCache", "Local", "TalkToAiCodeStore"))
		}
	}
	if len(states) > 0 {
		repos := []string{"SpectraMind-Q-ZChip-GGUF", "Muse-Q-ZChip-Glimmer-1.5-30B-GGUF"}
		visited := map[string]bool{}
		remaining := 32 // bound even a library with many revisions
		for _, state := range states {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			roots, err := talkModelRoots(state)
			if err != nil {
				incomplete = errModelRoots
			}
			for _, root := range roots {
				key := strings.ToLower(root)
				if visited[key] {
					continue
				}
				visited[key] = true
				for _, repo := range repos {
					var names []string
					for _, name := range all {
						if strings.HasPrefix(name, strings.TrimSuffix(repo, "-GGUF")+"-") {
							names = append(names, name)
						}
					}
					for _, dir := range []string{filepath.Join(root, "shafire", repo), filepath.Join(root, repo)} {
						if err := ctx.Err(); err != nil {
							return nil, err
						}
						revs, err := modelRevisions(dir)
						if err != nil {
							incomplete = errModelRoots
						}
						for _, rev := range revs {
							if remaining == 0 {
								return paths, errModelRoots
							}
							remaining--
							probe(filepath.Join(dir, rev), names)
						}
					}
				}
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return paths, incomplete
}

// IOCTL_VOLUME_GET_VOLUME_DISK_EXTENTS gives the physical disk number
// without opening that physical disk or reading any model data. Decline
// multi-extent, unknown or read-only volumes. Publication needs hard links.
func modelDiskNumber(root string) (uint32, error) {
	if !modelFixedDrive(root) {
		return 0, errModelDisk
	}
	rootPtr, _ := syscall.UTF16PtrFromString(root)
	var flags uint32
	ok, _, _ := kernel32w.NewProc("GetVolumeInformationW").Call(uintptr(unsafe.Pointer(rootPtr)), 0, 0, 0, 0, uintptr(unsafe.Pointer(&flags)), 0, 0)
	if ok == 0 || flags&0x80000 != 0 || flags&0x400000 == 0 {
		return 0, errModelDisk
	}
	ptr, _ := syscall.UTF16PtrFromString("\\\\.\\" + root[:2])
	h, err := syscall.CreateFile(ptr, 0, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return 0, errModelDisk
	}
	defer syscall.CloseHandle(h)
	var extent [32]byte
	var n uint32
	err = syscall.DeviceIoControl(h, 0x00560000, nil, 0, &extent[0], uint32(len(extent)), &n, nil)
	if err != nil || n != uint32(len(extent)) || binary.LittleEndian.Uint32(extent[:]) != 1 {
		return 0, errModelDisk
	}
	number := binary.LittleEndian.Uint32(extent[8:])
	if number == ^uint32(0) || binary.LittleEndian.Uint64(extent[24:]) == 0 {
		return 0, errModelDisk
	}
	return number, nil
}

// Provider and timestamp are filtered in the Windows System channel.
// Event 153's third user property contains the physical disk number.
// Reading XML avoids dependence on localised display messages.
const retryQuery = "*[System[Provider[@Name='disk'] and EventID=153 and TimeCreated[timediff(@SystemTime) <= 86400000]]]"

func retryDiskNumber(record string) (uint32, error) {
	var event struct {
		XMLName xml.Name `xml:"Event"`
		System  struct {
			Provider struct {
				Name string `xml:"Name,attr"`
			} `xml:"Provider"`
			ID uint32 `xml:"EventID"`
		} `xml:"System"`
		Data []string `xml:"EventData>Data"`
	}
	if xml.Unmarshal([]byte(record), &event) != nil || !strings.EqualFold(event.System.Provider.Name, "disk") || event.System.ID != 153 || len(event.Data) < 3 {
		return 0, errModelHistory
	}
	n, err := strconv.ParseUint(strings.TrimSpace(event.Data[2]), 10, 32)
	if err != nil {
		return 0, errModelHistory
	}
	return uint32(n), nil
}

func modelRetryGuard(ctx context.Context, disk uint32) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	api, err := modelSystemDLL("wevtapi.dll")
	if err != nil {
		return errModelHistory
	}
	defer api.Release()
	var procs [4]*syscall.Proc
	for i, name := range []string{"EvtQuery", "EvtNext", "EvtRender", "EvtClose"} {
		procs[i], err = api.FindProc(name)
		if err != nil {
			return errModelHistory
		}
	}
	query, next, render, closeEvt := procs[0], procs[1], procs[2], procs[3]
	channel, _ := syscall.UTF16PtrFromString("System")
	filter, _ := syscall.UTF16PtrFromString(retryQuery)
	// Windows requires the query handle to be consumed on its creating thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	handle, _, _ := query.Call(0, uintptr(unsafe.Pointer(channel)), uintptr(unsafe.Pointer(filter)), 0x201)
	if handle == 0 {
		return errModelHistory
	}
	defer closeEvt.Call(handle)
	buf := make([]uint16, 32<<10)
	for i := 0; i < 4096; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		var item uintptr
		var count uint32
		ok, _, nextErr := next.Call(handle, 1, uintptr(unsafe.Pointer(&item)), 500, 0, uintptr(unsafe.Pointer(&count)))
		if ok == 0 {
			if nextErr == syscall.Errno(259) {
				return ctx.Err()
			} // ERROR_NO_MORE_ITEMS
			return errModelHistory
		}
		if count != 1 || item == 0 {
			return errModelHistory
		}
		var used, props uint32
		ok, _, _ = render.Call(0, item, 1, uintptr(2*len(buf)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&used)), uintptr(unsafe.Pointer(&props)))
		closeEvt.Call(item)
		if ok == 0 || used < 4 || used > uint32(len(buf))*2 || used%2 != 0 || buf[used/2-1] != 0 {
			return errModelHistory
		}
		number, err := retryDiskNumber(syscall.UTF16ToString(buf[:used/2]))
		if err != nil {
			return err
		}
		if number == disk {
			return errModelRetry
		}
	}
	return errModelHistory
}

func diskCheckAllowed(ctx context.Context, path string) error {
	return checkModelDisk(ctx, path, modelDiskNumber, modelRetryGuard)
}

func checkModelDisk(ctx context.Context, path string, number func(string) (uint32, error), history func(context.Context, uint32) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	root, err := modelDrive(path)
	if err != nil {
		return err
	}
	target, ok := targetFor(path)
	if !ok {
		return errModelUnsafe
	}
	disk, err := number(root)
	if err != nil {
		return errModelDisk
	}
	if err := history(ctx, disk); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if dir, err := modelIsDir(path); err != nil || dir {
		return errModelUnsafe
	}
	// The worker only creates a missing Ollama recovery directory. Existing
	// sidecars and outputs must be ordinary files on the same local volume.
	for _, p := range []string{target.record, target.out} {
		if filepath.VolumeName(p) != filepath.VolumeName(path) {
			return errModelUnsafe
		}
		dir, err := modelIsDir(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || dir {
			return errModelUnsafe
		}
	}
	return ctx.Err()
}
