//go:build windows && amd64

package zipui

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

type colour uint32

const (
	bg     colour = 0x0C1018
	panel  colour = 0x131924
	field  colour = 0x0F1520
	hover  colour = 0x202B3B
	line   colour = 0x293445
	edge   colour = 0x39475B
	quiet  colour = 0x93A5BE
	muted  colour = 0xB4C1D4
	white  colour = 0xF0F5FC
	accent colour = 0x61E3D0
	bright colour = 0x85F8E8
	night  colour = 0x072824
	deep   colour = 0x173A3D
	lake   colour = 0x17675F
	warn   colour = 0xFFC190
	hint   colour = 0xA9C8FF
)

func (c colour) ref() uintptr { return uintptr((c&0xff)<<16 | c&0xff00 | (c&0xff0000)>>16) }

var (
	choose     = gdi.NewProc("SelectObject")
	free       = gdi.NewProc("DeleteObject")
	newPen     = gdi.NewProc("CreatePen")
	newBrush   = gdi.NewProc("CreateSolidBrush")
	rounded    = gdi.NewProc("RoundRect")
	startLine  = gdi.NewProc("MoveToEx")
	finishLine = gdi.NewProc("LineTo")
	newFont    = gdi.NewProc("CreateFontW")
	setText    = gdi.NewProc("SetTextColor")
	paintText  = user.NewProc("DrawTextW")
)

type canvas struct {
	a     *window
	dc    uintptr
	w, h  int
	fonts map[[2]int]uintptr
}

func (c *canvas) px(i int) int    { return int(math.Round(c.a.scale * float64(i))) }
func (c *canvas) u(i int) uintptr { return uintptr(c.px(i)) }
func (c *canvas) box(x, y, w, h, r int, fill, stroke colour) {
	if w < 1 || h < 1 {
		return
	}
	p, _, _ := newPen.Call(0, c.u(1), stroke.ref())
	b, _, _ := newBrush.Call(fill.ref())
	oldP, _, _ := choose.Call(c.dc, p)
	oldB, _, _ := choose.Call(c.dc, b)
	rounded.Call(c.dc, c.u(x), c.u(y), c.u(x+w), c.u(y+h), c.u(r*2), c.u(r*2))
	choose.Call(c.dc, oldP)
	choose.Call(c.dc, oldB)
	free.Call(p)
	free.Call(b)
}
func (c *canvas) path(width int, stroke colour, xy ...int) {
	if len(xy) < 4 {
		return
	}
	p, _, _ := newPen.Call(0, c.u(width), stroke.ref())
	old, _, _ := choose.Call(c.dc, p)
	startLine.Call(c.dc, c.u(xy[0]), c.u(xy[1]), 0)
	for i := 2; i+1 < len(xy); i += 2 {
		finishLine.Call(c.dc, c.u(xy[i]), c.u(xy[i+1]))
	}
	choose.Call(c.dc, old)
	free.Call(p)
}
func (c *canvas) dot(x, y, d int, fill colour) { c.box(x-d/2, y-d/2, d, d, d, fill, fill) }

const (
	left   = 0
	center = 1
	right  = 2
	wrap   = 16
)

func (c *canvas) text(x, y, w, h, sz, weight int, col colour, align int, s string) {
	if w <= 0 || h <= 0 || s == "" {
		return
	}
	k := [2]int{sz, weight}
	f := c.fonts[k]
	if f == 0 {
		f, _, _ = newFont.Call(uintptr(-c.px(sz)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Segoe UI"))))
		c.fonts[k] = f
	}
	old, _, _ := choose.Call(c.dc, f)
	area := rect{int32(c.px(x)), int32(c.px(y)), int32(c.px(x + w)), int32(c.px(y + h))}
	flags := 0x800 | 0x8000 | align
	if align&wrap == 0 {
		flags |= 0x20 | 4
	}
	setText.Call(c.dc, col.ref())
	buf, _ := syscall.UTF16FromString(strings.ReplaceAll(s, "\x00", ""))
	paintText.Call(c.dc, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)-1), uintptr(unsafe.Pointer(&area)), uintptr(flags))
	choose.Call(c.dc, old)
}
func (c *canvas) target(id, x, y, w, h int) bool {
	if c.a.Busy {
		return false
	}
	c.a.targets = append(c.a.targets, target{id, bounds{x, y, w, h}})
	return c.a.hover == id
}
func (c *canvas) focus(id, x, y, w, h int) {
	if c.a.keyboard && c.a.focus == id && !c.a.Busy {
		c.path(2, hint, x-2, y+h-4, x-2, y+4)
		c.path(2, hint, x+w+1, y+h-4, x+w+1, y+4)
		c.path(1, hint, x+4, y-2, x+w-4, y-2)
		c.path(1, hint, x+4, y+h+1, x+w-4, y+h+1)
	}
}
func (c *canvas) button(id, x, y, w, h int, label string, primary, enabled bool) {
	fill, stroke, col := field, edge, white
	if primary {
		fill, stroke, col = accent, accent, night
	}
	if !enabled || c.a.Busy {
		fill, stroke, col = hover, line, quiet
	} else if c.target(id, x, y, w, h) {
		if primary {
			fill, stroke = bright, bright
		} else {
			fill, stroke = hover, quiet
		}
		if c.a.down == id {
			fill, stroke, col = deep, lake, bright
		}
	}
	c.box(x, y, w, h, 8, fill, stroke)
	if id == idAdd {
		cx, cy := x+w/2-42, y+h/2
		if label == "Choose files" {
			cx = x + w/2 - 52
		}
		c.path(2, col, cx-6, cy, cx+7, cy)
		c.path(2, col, cx, cy-6, cx, cy+7)
		c.text(x+17, y, w-17, h, 15, 600, col, center, label)
	} else {
		c.text(x+6, y, w-12, h, 16, 600, col, center, label)
	}
	if enabled {
		c.focus(id, x, y, w, h)
	}
}
func size(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	v := float64(n)
	for _, u := range []string{"KiB", "MiB", "GiB", "TiB", "PiB", "EiB"} {
		v /= 1024
		if v < 1024 {
			return fmt.Sprintf("%.1f %s", v, u)
		}
	}
	return ""
}
func quantity(n int, label string) string {
	suffix := "s"
	if n == 1 {
		suffix = ""
	}
	return strconv.Itoa(n) + " " + label + suffix
}
func (a *window) paint(dc uintptr) {
	var area rect
	user.NewProc("GetClientRect").Call(a.hwnd, uintptr(unsafe.Pointer(&area)))
	w, h := int(area.Right), int(area.Bottom)
	if w < 1 || h < 1 || dc == 0 {
		return
	}
	mem, _, _ := gdi.NewProc("CreateCompatibleDC").Call(dc)
	bmp, _, _ := gdi.NewProc("CreateCompatibleBitmap").Call(dc, uintptr(w), uintptr(h))
	if mem == 0 || bmp == 0 {
		if mem != 0 {
			gdi.NewProc("DeleteDC").Call(mem)
		}
		if bmp != 0 {
			free.Call(bmp)
		}
		a.render(dc, w, h)
		return
	}
	old, _, _ := choose.Call(mem, bmp)
	a.render(mem, w, h)
	gdi.NewProc("BitBlt").Call(dc, 0, 0, uintptr(w), uintptr(h), mem, 0, 0, 0x00CC0020)
	choose.Call(mem, old)
	free.Call(bmp)
	gdi.NewProc("DeleteDC").Call(mem)
}
func (a *window) render(dc uintptr, w, h int) {
	a.scale = min(float64(a.dpi)/96, float64(w)/865, float64(h)/650)
	if a.scale <= 0 {
		return
	}
	c := canvas{a, dc, int(math.Round(float64(w) / a.scale)), int(math.Round(float64(h) / a.scale)), make(map[[2]int]uintptr)}
	defer func() {
		for _, f := range c.fonts {
			free.Call(f)
		}
	}()
	a.targets = a.targets[:0]
	gdi.NewProc("SetBkMode").Call(dc, 1)
	c.box(-3, -3, c.w+6, c.h+6, 0, bg, bg)
	margin := max(24, (c.w-1320)/2)
	full := c.w - margin*2
	side := min(365, max(306, full*34/100))
	main := full - side - 18
	top, bottom := 88, c.h-112
	c.header(margin, full)
	c.files(margin, top, main, bottom-top)
	c.controls(margin+main+18, top, side, bottom-top)
	c.footer(margin, full)
}
func (c *canvas) header(x, w int) {
	a := c.a
	user.NewProc("DrawIconEx").Call(c.dc, c.u(x), c.u(20), a.icon, c.u(44), c.u(44), 0, 0, 3)
	c.text(x+59, 16, 150, 47, 27, 650, white, left, "ZChip Auto")
	c.path(1, edge, x+217, 27, x+217, 58)
	c.text(x+237, 20, 202, 44, 16, 400, muted, left, "ZIP workspace")
	c.dot(x+w-209, 42, 8, accent)
	c.text(x+w-196, 23, 115, 38, 14, 500, muted, left, "Local ZIPs")
	if c.target(idHelp, x+w-78, 24, 78, 36) {
		c.box(x+w-78, 24, 78, 36, 7, hover, line)
	}
	c.text(x+w-78, 24, 78, 36, 14, 600, hint, center, "Help  F1")
	c.focus(idHelp, x+w-78, 24, 78, 36)
}
func (c *canvas) hero(x, y int) {
	// A zip-file icon set inside four concentric corners.
	for _, i := range []int{-1, 1} {
		for _, j := range []int{-1, 1} {
			for p := 1; p <= 3; p++ {
				for q := 0; q < 3; q++ {
					col := line
					if p == 1 {
						col = edge
					}
					c.dot(x+i*(46+p*11), y+j*(q*11+5), 3, col)
				}
			}
			c.path(2, lake, x+i*30, y+j*39, x+i*44, y+j*39, x+i*44, y+j*25)
		}
	}
	c.box(x-23, y-30, 46, 60, 7, deep, lake)
	for i := 0; i < 5; i++ {
		c.box(x-5+(i%2)*5, y-29+i*5, 5, 5, 1, accent, accent)
	}
	c.box(x-5, y-2, 10, 13, 3, accent, accent)
	c.box(x-2, y+4, 4, 4, 1, deep, deep)
}
func (c *canvas) files(x, y, w, h int) {
	a := c.a
	n := len(a.Rows)
	c.box(x, y, w, h, 13, panel, line)
	c.text(x+21, y+13, 82, 40, 20, 600, white, left, "Files")
	c.box(x+77, y+21, 55, 25, 7, hover, line)
	c.text(x+77, y+21, 55, 25, 14, 600, muted, center, fmt.Sprintf("%d / 8", n))
	if n > 0 {
		if c.target(idClear, x+w-209, y+15, 65, 36) {
			c.box(x+w-209, y+15, 65, 36, 6, hover, hover)
		}
		c.text(x+w-209, y+15, 65, 36, 14, 500, muted, center, "Clear")
		c.focus(idClear, x+w-209, y+15, 65, 36)
		c.button(idAdd, x+w-134, y+15, 116, 36, "Add files", false, n < maxFiles)
	}
	c.path(1, line, x+1, y+65, x+w-1, y+65)
	if n == 0 {
		mid := y + 65 + (h-65)/2
		cx := x + w/2
		c.hero(cx, mid-84)
		c.text(x+16, mid-26, w-32, 34, 22, 600, white, center, "Create verified ZIPs")
		c.text(x+16, mid+10, w-32, 28, 16, 400, muted, center, "Choose or drop up to 8 local files.")
		c.text(x+14, mid+34, w-28, 28, 16, 400, muted, center, "Each ZIP is saved beside its original.")
		c.button(idAdd, cx-88, mid+84, 176, 45, "Choose files", true, true)
		c.text(x+20, mid+141, w-40, 22, 13, 400, quiet, center, "Ctrl + O")
		return
	}
	available := h - 74
	rh := min(72, available/max(n, 1))
	for i, f := range a.Rows {
		sy := y + 69 + i*rh
		cy := sy + rh/2
		current := a.Busy && i == a.Index
		saved := f.Output != ""
		failed := !a.Busy && a.Problem != "" && i == a.Index
		tone, chip, word := quiet, hover, "Queued"
		if saved {
			tone, chip, word = accent, deep, "Verified"
		} else if current {
			tone, chip, word = hint, 0x1F3351, "Working"
		} else if failed {
			tone, chip, word = warn, 0x422D26, "Stopped"
		}
		hit := c.target(idView+i, x+7, sy+2, w-57, rh-4)
		if current || hit {
			fill := hover
			if current {
				fill = 0x16243A
			}
			c.box(x+6, sy+2, w-12, rh-4, 7, fill, fill)
		}
		c.focus(idView+i, x+8, sy+3, w-59, rh-6)
		c.box(x+18, cy-14, 29, 29, 7, chip, chip)
		if saved {
			c.path(2, tone, x+26, cy, x+31, cy+5, x+39, cy-5)
		} else {
			c.text(x+18, cy-14, 29, 29, 14, 600, tone, center, fmt.Sprintf("%02d", i+1))
		}
		c.text(x+59, cy-20, w-197, 21, 15, 600, white, left, cleanMessage(filepath.Base(f.Path)))
		detail := size(f.Size) + "   ·   " + cleanMessage(filepath.Dir(f.Path))
		if saved {
			detail = cleanMessage(filepath.Base(f.Output))
		}
		c.text(x+59, cy+1, w-197, 18, 13, 400, muted, left, detail)
		c.text(x+w-128, cy-13, 76, 26, 14, 550, tone, center, word)
		if !a.Busy {
			col := quiet
			if c.target(idRemove+i, x+w-45, cy-15, 30, 30) {
				col = white
				c.box(x+w-45, cy-15, 30, 30, 6, edge, edge)
			}
			c.path(2, col, x+w-34, cy-4, x+w-25, cy+5)
			c.path(2, col, x+w-34, cy+4, x+w-25, cy-5)
			c.focus(idRemove+i, x+w-45, cy-15, 30, 30)
		}
		if i < n-1 {
			c.path(1, line, x+17, sy+rh, x+w-17, sy+rh)
		}
	}
	if available-rh*n > 41 {
		note := "Select a file to see its full path."
		if a.Busy {
			note = "Keep this window open until the batch finishes."
		}
		if a.Finished {
			note = "Select a file to see its verified ZIP path."
		}
		c.text(x+20, y+h-41, w-40, 31, 14, 400, quiet, center, note)
	}
}
func (c *canvas) controls(x, y, w, h int) {
	a := c.a
	upper := min(330, 307+(h-450)/3)
	c.box(x, y, w, upper, 13, panel, line)
	c.text(x+20, y+12, w-40, 40, 20, 600, white, left, "Worker limit")
	mode := a.opts.Workers
	for i, workers := range []int{0, 2, 4} {
		id := idAuto + i
		label := []string{"Automatic", "2 workers", "4 workers"}[i]
		bx, by, bw := x+17, y+57+i*48, w-34
		tone, fill, stroke := muted, field, line
		if c.target(id, bx, by, bw, 42) {
			fill, stroke = hover, edge
		}
		selected := workers == mode
		if selected {
			tone, fill, stroke = accent, deep, lake
		}
		c.box(bx, by, bw, 42, 8, fill, stroke)
		c.dot(bx+21, by+21, 16, tone)
		c.dot(bx+21, by+21, 12, fill)
		if selected {
			c.dot(bx+21, by+21, 8, accent)
		}
		c.text(bx+41, by, bw-113, 42, 16, 600, tone, left, label)
		sub := "Fixed"
		if workers == 0 {
			sub = "2 / 4 / 6"
		}
		c.text(bx+bw-72, by, 56, 42, 14, 400, tone, right, sub)
		c.focus(id, bx, by, bw, 42)
	}
	desc := "6 stays on only with spare CPU capacity and a measured speed gain."
	if mode != 0 {
		desc = "Small jobs may use fewer workers."
	}
	c.text(x+19, y+199, w-38, 38, 14, 400, muted, wrap, desc)
	c.path(1, line, x+19, y+237, x+w-19, y+237)
	by := y + 239 + (upper-304)/2
	if c.target(idStream, x+14, by, w-28, 58) {
		c.box(x+14, by, w-28, 58, 7, hover, hover)
	}
	c.text(x+21, by+4, w-86, 24, 16, 600, white, left, "Low memory")
	c.text(x+21, by+27, w-44, 22, 14, 400, muted, left, "Stream the verification step.")
	knob, track, pos := white, edge, 12
	if a.opts.Stream {
		knob, track, pos = night, accent, 30
	}
	c.box(x+w-62, by+7, 42, 23, 12, track, track)
	c.dot(x+w-62+pos, by+18, 15, knob)
	c.focus(idStream, x+14, by, w-28, 58)
	ly, lh := y+upper+15, h-upper-15
	c.box(x, ly, w, lh, 13, panel, line)
	c.text(x+20, ly+10, w-154, 31, 16, 600, white, left, "Engine")
	c.text(x+w-151, ly+10, 130, 31, 14, 400, muted, right, quantity(a.Changes, "change"))
	current, reason, ink := "Ready", "Worker limits update during compression.", quiet
	if a.Busy {
		current, reason, ink = "Preparing", a.Reason, hint
		if a.Cap > 0 {
			current, ink = fmt.Sprintf("Limit  %d", a.Cap), accent
			if a.Signal != "" {
				current += "   ·   " + a.Signal
			}
		}
	} else if a.Problem != "" {
		current, reason, ink = "Review needed", "Select Details to see what happened.", warn
	} else if a.Finished {
		current, reason, ink = "Complete", "All ZIPs passed verification.", accent
		if peak := peakLimit(a.Rows); peak > 0 {
			reason = fmt.Sprintf("Peak worker limit for this batch was %d.", peak)
		}
	}
	if a.Busy && a.Cap == 0 && a.Index < 0 && a.Reason == "Archive verified" {
		current = "Next file"
		if a.count() == len(a.Rows) {
			current = "Finishing"
		}
	}
	cells, step := 4, 20
	if mode == 0 {
		cells, step = 6, 16
	}
	c.text(x+20, ly+42, w-48-cells*step, 35, 18, 600, ink, left, current)
	for i := 0; i < cells; i++ {
		tone := edge
		if a.Busy && i < a.Cap {
			tone = accent
		}
		c.box(x+w-16-(cells-i)*step, ly+49, step-4, 20, 4, tone, tone)
	}
	c.text(x+20, ly+82, w-40, lh-88, 14, 400, muted, wrap, reason)
}
func (c *canvas) footer(x, w int) {
	a := c.a
	y := c.h - 94
	c.path(1, line, x, y, x+w, y)
	n := len(a.Rows)
	verified := a.count()
	primary, secondary, cta := "No files selected", "Your original files stay in place.", "Create ZIPs"
	if n > 0 {
		total := int64(0)
		for _, f := range a.Rows {
			total += f.Size
		}
		primary = quantity(n, "file") + "   ·   " + size(total)
		secondary = "One verified ZIP beside each original."
		if n == 1 {
			cta = "Create ZIP"
		}
	}
	color := white
	if a.Busy || verified > 0 {
		primary = fmt.Sprintf("%d of %d verified", verified, n)
		if a.Busy {
			cta = "Working…"
			secondary = a.Reason
			if a.Index >= 0 {
				secondary = "Processing " + cleanMessage(filepath.Base(a.Rows[a.Index].Path))
			}
			if a.closing {
				secondary = "Please wait for verification before closing."
			}
		} else if verified == n {
			color = accent
			secondary = "Saved beside the original files."
			cta = "New batch"
		}
	}
	textw := w - 232
	if a.Problem != "" && !a.Busy {
		color = warn
		primary = "Review the queue"
		if verified > 0 {
			primary = fmt.Sprintf("%d of %d verified  ·  Review the queue", verified, n)
		}
		secondary = cleanMessage(a.Problem)
		c.button(idDetails, x+w-328, y+26, 100, 42, "Details", false, true)
		textw = w - 348
		if n > verified && a.Index >= 0 {
			cta = "Retry unsaved"
		}
	}
	c.text(x, y+16, textw, 30, 19, 600, color, left, primary)
	c.text(x, y+47, textw, 26, 15, 400, muted, left, secondary)
	c.button(idStart, x+w-206, y+22, 206, 50, cta, true, n > 0 && !a.Busy)
}
