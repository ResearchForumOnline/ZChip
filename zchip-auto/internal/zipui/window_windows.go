//go:build windows && amd64

package zipui

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

func system(name string) *syscall.LazyDLL {
	return syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", name))
}

var user = system("user32.dll")
var gdi = system("gdi32.dll")
var kernel = system("kernel32.dll")

func wide(s string) *uint16 {
	v, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	return v
}

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }
type bounds struct{ X, Y, W, H int }

func (b bounds) hit(x, y int) bool { return x >= b.X && y >= b.Y && x < b.X+b.W && y < b.Y+b.H }

type msg struct {
	H       uintptr
	ID      uint32
	W, L    uintptr
	T       uint32
	P       point
	Private uint32
}
type class struct {
	Size, Style                   uint32
	Proc                          uintptr
	CS, WS                        int32
	Instance, Icon, Cursor, Brush uintptr
	Menu, Name                    *uint16
	Small                         uintptr
}
type paint struct {
	DC              uintptr
	Erase           int32
	Areas           rect
	Restore, Update int32
	Data            [32]byte
}
type openFile struct {
	Size                           uint32
	Owner, Instance                uintptr
	Filter, Custom                 *uint16
	CustomCap, Index               uint32
	File                           *uint16
	Cap                            uint32
	Display                        *uint16
	DisplayCap                     uint32
	Dir, Title                     *uint16
	Flags                          uint32
	Offset, Extension              uint16
	Ext                            *uint16
	User, Hook, Template, Reserved uintptr
	Unused, FlagsEx                uint32
}

func parseChoice(buf []uint16) ([]string, error) {
	var parts []string
	bad := errors.New("Choose up to 8 ordinary files on a local drive.")
	for {
		i := slices.Index(buf, uint16(0))
		if i < 0 {
			return nil, bad
		}
		if i == 0 {
			break
		}
		parts = append(parts, syscall.UTF16ToString(buf[:i]))
		buf = buf[i+1:]
		if len(parts) > maxFiles+1 {
			return nil, bad
		}
	}
	if len(parts) < 1 {
		return nil, bad
	}
	if len(parts) == 1 {
		return parts, nil
	}
	for i, v := range parts[1:] {
		if !filepath.IsLocal(v) || strings.ContainsAny(v, "\\/:") || v == "." {
			return nil, bad
		}
		parts[i+1] = filepath.Join(parts[0], v)
	}
	return parts[1:], nil
}
func pickFiles(owner uintptr) ([]string, error) {
	buf := make([]uint16, 65536)
	of := openFile{Owner: owner, Title: wide("Choose up to 8 files from a local drive"), File: &buf[0], Cap: uint32(len(buf)), Flags: 0x80000 | 0x200 | 4 | 8 | 0x800 | 0x1000 | 0x100000 | 0x2000000}
	of.Size = uint32(unsafe.Sizeof(of))
	dll := system("comdlg32.dll")
	ret, _, _ := dll.NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&of)))
	runtime.KeepAlive(of)
	if ret == 0 {
		code, _, _ := dll.NewProc("CommDlgExtendedError").Call()
		if code != 0 {
			return nil, fmt.Errorf("Could not select files (dialog error %d). Try a smaller selection.", code)
		}
		return nil, nil
	}
	return parseChoice(buf)
}

const (
	idAdd = 1 + iota
	idClear
	idAuto
	idTwo
	idFour
	idStream
	idStart
	idHelp
	idDetails
	idView   = 20
	idRemove = 40
	wmState  = 0x8001
)

type target struct {
	id int
	b  bounds
}
type window struct {
	hwnd, icon, arrow, hand uintptr
	program                 string
	checkOutput             string // set only by the explicit hidden check
	state
	opts                        options
	dpi                         int
	focus, hover, down          int
	keyboard, closing, tracking bool
	targets                     []target
	scale                       float64
	mu                          sync.Mutex
	latest                      *state
	pending                     bool
}

var active *window
var redraw = user.NewProc("InvalidateRect")
var post = user.NewProc("PostMessageW")

func (a *window) refresh() { redraw.Call(a.hwnd, 0, 0) }
func (a *window) postState(s state) {
	a.mu.Lock()
	a.latest = &s
	fresh := !a.pending
	a.pending = true
	a.mu.Unlock()
	// Coalesce repaints, never the engine's event accounting.
	if fresh {
		post.Call(a.hwnd, wmState, 0, 0)
	}
}
func (a *window) take() {
	a.mu.Lock()
	s := a.latest
	a.latest = nil
	a.pending = false
	a.mu.Unlock()
	if s == nil {
		return
	}
	a.state = *s
	if !s.Busy {
		a.closing = false
		if s.Problem != "" {
			a.focus = idDetails
		} else {
			a.focus = idStart
		}
	}
	a.refresh()
}
func (a *window) reset() {
	a.state = state{Index: -1}
	a.closing = false
	a.focus = idAdd
}
func (a *window) add(paths []string) {
	if a.Busy || len(paths) == 0 {
		return
	}
	var current []string
	for _, f := range a.Rows {
		current = append(current, f.Path)
	}
	rows, err := selected(append(current, paths...))
	if err != nil {
		a.Problem = err.Error()
		return
	}
	for i, row := range a.Rows {
		if row.Output != "" {
			rows[i] = row
		}
	}
	a.state = state{Rows: rows, Index: -1, Changes: switches(rows)}
	a.focus = idStart
}
func pendingRows(rows []item) (todo []item, indices []int) {
	for i, f := range rows {
		if f.Output == "" {
			todo = append(todo, f)
			indices = append(indices, i)
		}
	}
	return
}
func mergeProgress(previous []item, indices []int, s state) state {
	rows := slices.Clone(previous)
	for j, i := range indices {
		rows[i] = s.Rows[j]
	}
	s.Rows = rows
	s.Changes = switches(rows)
	if s.Index >= 0 {
		s.Index = indices[s.Index]
	}
	return s
}
func (a *window) begin() {
	if a.Busy {
		return
	}
	todo, indices := pendingRows(a.Rows)
	if len(todo) == 0 {
		return
	}
	pre := slices.Clone(a.Rows)
	a.state = state{Rows: pre, Busy: true, Index: -1, Changes: switches(pre), Reason: "Checking app files"}
	a.focus = 0
	a.down = 0
	a.hover = 0
	a.refresh()
	go func(program string, o options, out string) {
		emit := func(s state) { a.postState(mergeProgress(pre, indices, s)) }
		emit(run(program, o, todo, out, emit))
	}(a.program, a.opts, a.checkOutput)
}

// Windows gives us paths only. A drop never starts a job.
func (a *window) drop(handle uintptr) {
	dll := system("shell32.dll")
	defer dll.NewProc("DragFinish").Call(handle)
	if a.Busy {
		return
	}
	query := dll.NewProc("DragQueryFileW")
	count, _, _ := query.Call(handle, 0xffffffff, 0, 0)
	if count == 0 || int(count) > maxFiles-len(a.Rows) {
		a.Problem = "Choose up to 8 files in total."
		a.refresh()
		return
	}
	var paths []string
	for i := uintptr(0); i < count; i++ {
		n, _, _ := query.Call(handle, i, 0, 0)
		if n == 0 || n > 32767 {
			a.Problem = "This selection is unsupported."
			a.refresh()
			return
		}
		buf := make([]uint16, n+1)
		got, _, _ := query.Call(handle, i, uintptr(unsafe.Pointer(&buf[0])), n+1)
		if got != n {
			a.Problem = "Windows could not read a dropped filename."
			a.refresh()
			return
		}
		paths = append(paths, syscall.UTF16ToString(buf))
	}
	a.add(paths)
	a.refresh()
}
func (a *window) message(title, text string) {
	user.NewProc("MessageBoxW").Call(a.hwnd, uintptr(unsafe.Pointer(wide(text))), uintptr(unsafe.Pointer(wide(title))), 0x40)
}
func (a *window) action(id int) {
	if a.Busy {
		return
	}
	switch {
	case id == idAdd:
		paths, err := pickFiles(a.hwnd)
		if err != nil {
			a.Problem = err.Error()
		} else {
			a.add(paths)
		}
	case id == idClear:
		a.reset()
	case id == idAuto:
		a.opts.Workers = 0
	case id == idTwo:
		a.opts.Workers = 2
	case id == idFour:
		a.opts.Workers = 4
	case id == idStream:
		a.opts.Stream = !a.opts.Stream
	case id == idHelp:
		a.message("Using ZChip Auto", "Select or drop up to 8 files from a local drive. Create one verified ZIP beside each original. Existing files stay in place.\n\nAutomatic normally chooses 2 or 4 workers for new blocks. It may briefly try 6 when capacity permits. Keeping 6 requires a measured gain over both four-worker samples. Short files may use just one. Low memory streams the verification step.\n\nCtrl+O    Add files\nCtrl+Enter    Create ZIPs\nTab or Shift+Tab    Move focus\nSpace or Enter    Select\nDelete    Remove a focused file from the list\n\nSelect a file in the list for its full input and output paths. This app only manages its own ZIP work.")
	case id == idDetails && a.Problem != "":
		a.message("ZChip Auto  ·  Details", a.Problem+"\n\nAny ZIPs already marked verified stay saved. Review the output folders before retrying.")
	case id == idStart:
		if len(a.Rows) > 0 && a.count() == len(a.Rows) {
			a.reset()
		} else {
			a.begin()
		}
	case id >= idView && id < idView+len(a.Rows):
		row := a.Rows[id-idView]
		text := "Original\n" + row.Path + "\n\nSize\n" + size(row.Size)
		if row.Output != "" {
			text += "\n\nVerified ZIP\n" + row.Output
		} else {
			text += "\n\nZIP destination\n" + filepath.Dir(row.Path)
		}
		if row.First != 0 {
			text += fmt.Sprintf("\n\nWorker limit\nStarted at %d, peaked at %d and finished at %d.\n%s during this file.", row.First, row.Peak, row.Last, quantity(row.Switches, "change"))
			if row.Signal != "" {
				text += "\nFinal work signal: " + row.Signal
			}
		}
		a.message("File details", text)
	case id >= idRemove && id < idRemove+len(a.Rows):
		a.Rows = slices.Delete(a.Rows, id-idRemove, id-idRemove+1)
		a.Problem = ""
		a.Index = -1
		a.Changes = switches(a.Rows)
		a.Finished = len(a.Rows) > 0 && a.count() == len(a.Rows)
		if len(a.Rows) == 0 {
			a.reset()
		} else {
			a.focus = idStart
		}
	}
	a.refresh()
}
func (a *window) moveFocus(delta int) {
	if len(a.targets) == 0 {
		return
	}
	n := len(a.targets)
	i := slices.IndexFunc(a.targets, func(t target) bool { return t.id == a.focus })
	if i < 0 && delta < 0 {
		i = 0
	}
	a.focus = a.targets[(i+delta+n)%n].id
	a.keyboard = true
	a.refresh()
}
func (a *window) at(lp uintptr) int {
	if a.scale <= 0 || a.Busy {
		return 0
	}
	x, y := int(float64(int16(lp))/a.scale), int(float64(int16(lp>>16))/a.scale)
	for _, t := range a.targets {
		if t.b.hit(x, y) {
			return t.id
		}
	}
	return 0
}
func heldKey(key uintptr) bool { v, _, _ := user.NewProc("GetKeyState").Call(key); return int16(v) < 0 }
func (a *window) key(k, lp uintptr) {
	if a.Busy {
		return
	}
	if lp&(1<<30) != 0 && k != 9 {
		return
	}
	a.keyboard = true
	switch k {
	case 9:
		if heldKey(16) {
			a.moveFocus(-1)
		} else {
			a.moveFocus(1)
		}
	case 0x25, 0x26:
		a.moveFocus(-1)
	case 0x27, 0x28:
		a.moveFocus(1)
	case 13, 32:
		if k == 13 && heldKey(17) {
			if a.count() < len(a.Rows) {
				a.begin()
			}
			return
		}
		if slices.ContainsFunc(a.targets, func(t target) bool { return t.id == a.focus }) {
			a.action(a.focus)
		}
	case 0x2e:
		if a.focus >= idView && a.focus < idView+len(a.Rows) {
			a.action(a.focus - idView + idRemove)
		} else if a.focus >= idRemove {
			a.action(a.focus)
		}
	case 'O':
		if heldKey(17) && len(a.Rows) < maxFiles {
			a.action(idAdd)
		}
	case 0x70:
		a.action(idHelp)
	}
}

type track struct {
	Size, Flags uint32
	H           uintptr
	MS          uint32
}

func windowProc(h uintptr, m uint32, w, l uintptr) uintptr {
	a := active
	if a != nil && (a.hwnd == 0 || a.hwnd == h) {
		a.hwnd = h
		switch m {
		case wmState:
			a.take()
			return 0
		case 0x233:
			a.drop(w)
			return 0
		case 0x24: // WM_GETMINMAXINFO
			if l != 0 {
				var info [5]point
				kernel.NewProc("RtlMoveMemory").Call(uintptr(unsafe.Pointer(&info)), l, unsafe.Sizeof(info))
				work := workSize()
				info[3] = point{int32(min(890*a.dpi/96, int(work.X))), int32(min(703*a.dpi/96, int(work.Y)))}
				kernel.NewProc("RtlMoveMemory").Call(l, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
			}
			return 0
		case 0x2E0: // WM_DPICHANGED
			a.dpi = int(w & 0xffff)
			var r rect
			kernel.NewProc("RtlMoveMemory").Call(uintptr(unsafe.Pointer(&r)), l, unsafe.Sizeof(r))
			user.NewProc("SetWindowPos").Call(h, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0x14)
			a.refresh()
			return 0
		case 5, 7, 8:
			a.refresh()
			return 0
		case 0x14:
			return 1
		case 0x0F:
			var ps paint
			dc, _, _ := user.NewProc("BeginPaint").Call(h, uintptr(unsafe.Pointer(&ps)))
			a.paint(dc)
			user.NewProc("EndPaint").Call(h, uintptr(unsafe.Pointer(&ps)))
			return 0
		case 0x318:
			a.paint(w)
			return 0 // WM_PRINTCLIENT
		case 0x100:
			a.key(w, l)
			return 0
		case 0x200:
			id := a.at(l)
			if id != a.hover {
				a.hover = id
				a.refresh()
			}
			if !a.tracking {
				t := track{Flags: 2, H: h}
				t.Size = uint32(unsafe.Sizeof(t))
				ok, _, _ := user.NewProc("TrackMouseEvent").Call(uintptr(unsafe.Pointer(&t)))
				a.tracking = ok != 0
			}
			cursor := a.arrow
			if id != 0 {
				cursor = a.hand
			}
			user.NewProc("SetCursor").Call(cursor)
			return 0
		case 0x2a3:
			a.hover = 0
			a.tracking = false
			a.refresh()
			return 0
		case 0x201:
			id := a.at(l)
			if id > 0 {
				a.focus = id
				a.down = id
				a.keyboard = false
				user.NewProc("SetCapture").Call(h)
				a.refresh()
			}
			return 0
		case 0x202:
			id := a.down
			a.down = 0
			if id > 0 {
				user.NewProc("ReleaseCapture").Call()
				if id == a.at(l) {
					a.action(id)
				}
				a.refresh()
			}
			return 0
		case 0x215:
			a.down = 0
			a.refresh()
			return 0
		case 0x10:
			if a.Busy {
				a.closing = true
				a.refresh()
				return 0
			}
			user.NewProc("DestroyWindow").Call(h)
			return 0
		case 2:
			user.NewProc("PostQuitMessage").Call(0)
			return 0
		}
	}
	ret, _, _ := user.NewProc("DefWindowProcW").Call(h, uintptr(m), w, l)
	return ret
}
func workSize() point {
	var r rect
	if ok, _, _ := user.NewProc("SystemParametersInfoW").Call(48, 0, uintptr(unsafe.Pointer(&r)), 0); ok == 0 {
		return point{1024, 768}
	}
	return point{r.Right - r.Left, r.Bottom - r.Top}
}
func newWindow(program string) (*window, error) {
	if proc := user.NewProc("SetProcessDpiAwarenessContext"); proc.Find() == nil {
		proc.Call(^uintptr(3))
	}
	dpi := uintptr(96)
	if proc := user.NewProc("GetDpiForSystem"); proc.Find() == nil {
		dpi, _, _ = proc.Call()
	}
	a := &window{program: program, dpi: int(dpi)}
	a.reset()
	inst, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	a.icon, _, _ = user.NewProc("LoadIconW").Call(inst, 1)
	a.arrow, _, _ = user.NewProc("LoadCursorW").Call(0, 32512)
	a.hand, _, _ = user.NewProc("LoadCursorW").Call(0, 32649)
	c := class{Style: 3, Proc: syscall.NewCallback(windowProc), Instance: inst, Cursor: a.arrow, Name: wide("ZChipAutoArchiveDesktop"), Icon: a.icon, Small: a.icon}
	c.Size = uint32(unsafe.Sizeof(c))
	registered, _, err := user.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&c)))
	if registered == 0 && err != syscall.Errno(1410) {
		return nil, err
	}
	active = a
	ws := workSize()
	width := min(int(ws.X), int(math.Round(1010*float64(dpi)/96)))
	height := min(int(ws.Y), int(math.Round(754*float64(dpi)/96)))
	h, _, err := user.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(c.Name)), uintptr(unsafe.Pointer(wide("ZChip Auto  ·  ZIP workspace"))), 0x00CF0000, uintptr((int(ws.X)-width)/2), uintptr((int(ws.Y)-height)/2), uintptr(width), uintptr(height), 0, 0, inst, 0)
	if h == 0 {
		active = nil
		return nil, err
	}
	a.hwnd = h
	// Keep the small class icon for the taskbar and load a high-resolution frame for the header.
	if big, _, _ := user.NewProc("LoadImageW").Call(inst, 1, 1, 256, 256, 0x8000); big != 0 {
		a.icon = big
	}
	enabled := int32(1)
	if attr := system("dwmapi.dll").NewProc("DwmSetWindowAttribute"); attr.Find() == nil {
		attr.Call(h, 20, uintptr(unsafe.Pointer(&enabled)), 4)
	}
	return a, nil
}

// Open runs on the foreground archive process. A drop only preselects files.
func Open(files []string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	self, err := os.Executable()
	if err != nil {
		return err
	}
	a, err := newWindow(self)
	if err != nil {
		return err
	}
	if len(files) > 0 {
		a.add(files)
	}
	system("shell32.dll").NewProc("DragAcceptFiles").Call(a.hwnd, 1)
	user.NewProc("ShowWindow").Call(a.hwnd, 5)
	user.NewProc("UpdateWindow").Call(a.hwnd)
	var m msg
	next := user.NewProc("GetMessageW")
	translate := user.NewProc("TranslateMessage")
	dispatch := user.NewProc("DispatchMessageW")
	for {
		ret, _, _ := next.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		translate.Call(uintptr(unsafe.Pointer(&m)))
		dispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
	return nil
}

func SelfCheck(folder string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	self, err := os.Executable()
	if err != nil {
		return err
	}
	return selfCheck(self, folder)
}
