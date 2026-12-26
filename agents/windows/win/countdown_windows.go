package win

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/Cerothen/themis/agents/windows/core"
	"github.com/Cerothen/themis/agents/windows/rules"
)

// bar is a small window on top of every program that counts the child's last minutes down. It can be
// dragged anywhere and stays there, and never takes the keyboard. It belongs to the windows' thread.
type bar struct {
	window uintptr
	look   rules.Look
	runs   bool
	left   time.Duration // while time stands still
	ends   time.Time     // while it runs
	held   bool          // it is being dragged
	grip   point         // where
}

const (
	barName                          = Product + "Countdown"
	barWidth, barHeight              = 210, 32
	wmMouseActivate, wmCaptureChange = 0x21, 0x215
	wmMouseMove, wmPress, wmRelease  = 0x200, 0x201, 0x202
	swpNoSize, swpNoFocus            = 0x1, 0x10
)

// theBar is the one its window procedure works for: a helper has a single one.
var theBar *bar

// show puts up what is left, or takes the bar away.
func (b *bar) show(l *core.Last) {
	if l == nil {
		if b.window != 0 {
			u32("KillTimer", b.window, 1)
			u32("ShowWindow", b.window, windows.SW_HIDE)
		}
		b.runs = false
		return
	}
	left := time.Duration(l.Seconds) * time.Second
	// Whole seconds arrive, so a small difference is no news and would make the bar stutter.
	if ends := time.Now().Add(left); !b.runs || !l.Runs || ends.Sub(b.ends).Abs() > 2*time.Second {
		b.ends = ends
	}
	b.look, b.runs, b.left = l.Look, l.Runs, left
	if b.window == 0 && !b.make() {
		return
	}
	if u32("IsWindowVisible", b.window) == 0 {
		b.place()
		u32("SetTimer", b.window, 1, uintptr(rules.FlashEvery/time.Millisecond), 0)
	}
	u32("InvalidateRect", b.window, 0, 0)
}

func (b *bar) now() time.Duration {
	if b.runs {
		return max(time.Until(b.ends), 0)
	}
	return b.left
}

func (b *bar) make() bool {
	theBar = b
	instance := call(kernel32.NewProc("GetModuleHandleW"), 0)
	c := wndClass{proc: windows.NewCallback(barProc), instance: instance, cursor: u32("LoadCursorW", 0, 32646), name: ptr(barName)} // the pointer for moving
	c.size = uint32(unsafe.Sizeof(c))
	u32("RegisterClassExW", uintptr(unsafe.Pointer(&c)))
	const onTop, toolWindow, layered, noActivate = 0x8, 0x80, 0x80000, 0x8000000
	b.window = u32("CreateWindowExW", onTop|toolWindow|layered|noActivate, uintptr(unsafe.Pointer(ptr(barName))), uintptr(unsafe.Pointer(ptr(Product))), 0x80000000, 0, 0, scaled(barWidth), scaled(barHeight), 0, 0, instance, 0)
	if b.window == 0 {
		return false
	}
	const byAlpha = 2
	u32("SetLayeredWindowAttributes", b.window, 0, 240, byAlpha)
	w, h := scaled(barWidth), scaled(barHeight)
	u32("SetWindowRgn", b.window, call(gdi32.NewProc("CreateRoundRectRgn"), 0, 0, w+1, h+1, h, h), 0)
	return true
}

func barFile() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, Product, "countdown")
}

// place puts the bar where the child left it, if that is still on a monitor; at first in the
// middle at the top of the main one.
func (b *bar) place() {
	w, h := int32(scaled(barWidth)), int32(scaled(barHeight))
	var on *monitor
	var x, y int32
	data, _ := os.ReadFile(barFile())
	_, err := fmt.Sscan(string(data), &x, &y)
	all := monitors()
	for i, m := range all {
		if cx, cy := x+w/2, y+h/2; err == nil && cx >= m.r.Left && cx < m.r.Right && cy >= m.r.Top && cy < m.r.Bottom {
			on = &all[i]
		}
	}
	for i := range all {
		if on == nil && all[i].primary {
			on = &all[i]
			x, y = on.r.Left+(on.r.w()-w)/2, on.r.Top+int32(scaled(10))
		}
	}
	if on != nil {
		x, y = max(min(x, on.r.Right-w), on.r.Left), max(min(y, on.r.Bottom-h), on.r.Top)
	}
	u32("SetWindowPos", b.window, topmost, uintptr(x), uintptr(y), 0, 0, swpNoSize|swpNoFocus|swpShow)
}

func barProc(w, m, wp, lp uintptr) uintptr {
	const noActivate = 3
	mouse := func() (p point) {
		u32("GetCursorPos", uintptr(unsafe.Pointer(&p)))
		return p
	}
	corner := func() (r rect) {
		u32("GetWindowRect", w, uintptr(unsafe.Pointer(&r)))
		return r
	}
	switch m {
	case wmMouseActivate:
		return noActivate
	case wmClose:
		return 0
	// Moved by hand: when Windows does it, the bar takes the keyboard from the program in front.
	case wmPress:
		p, r := mouse(), corner()
		theBar.held, theBar.grip = true, point{p.X - r.Left, p.Y - r.Top}
		u32("SetCapture", w)
		return 0
	case wmMouseMove:
		if theBar.held {
			p := mouse()
			u32("SetWindowPos", w, topmost, uintptr(p.X-theBar.grip.X), uintptr(p.Y-theBar.grip.Y), 0, 0, swpNoSize|swpNoFocus)
		}
		return 0
	case wmRelease:
		u32("ReleaseCapture")
		return 0
	case wmCaptureChange:
		if theBar.held {
			theBar.held = false
			r := corner()
			_ = os.WriteFile(barFile(), fmt.Appendf(nil, "%d %d", r.Left, r.Top), 0o600)
			if u32("IsWindowVisible", w) != 0 {
				theBar.place() // all of it on the monitor it is on
			}
		}
		return 0
	case wmDisplayChange:
		if u32("IsWindowVisible", w) != 0 {
			theBar.place()
		}
	case wmTimer:
		// Another program may have put itself on top since.
		u32("SetWindowPos", w, topmost, 0, 0, 0, 0, swpNoMove|swpNoFocus)
		u32("InvalidateRect", w, 0, 0)
		return 0
	case wmPaint:
		var ps [128]byte
		dc := u32("BeginPaint", w, uintptr(unsafe.Pointer(&ps)))
		theBar.paint(dc)
		u32("EndPaint", w, uintptr(unsafe.Pointer(&ps)))
		return 0
	}
	return u32("DefWindowProcW", w, m, wp, lp)
}

func rgb(c [3]uint8) uintptr { return uintptr(c[0]) | uintptr(c[1])<<8 | uintptr(c[2])<<16 }

func (b *bar) paint(to uintptr) {
	gdi := func(name string, args ...uintptr) uintptr { return call(gdi32.NewProc(name), args...) }
	w, h := int32(scaled(barWidth)), int32(scaled(barHeight))
	left := b.now()
	// Drawn aside first, so that it doesn't flicker.
	dc := gdi("CreateCompatibleDC", to)
	defer gdi("DeleteDC", dc)
	bmp := gdi("CreateCompatibleBitmap", to, uintptr(w), uintptr(h))
	defer gdi("DeleteObject", bmp)
	defer gdi("SelectObject", dc, gdi("SelectObject", dc, bmp))
	box := func(r rect, c [3]uint8) {
		brush := gdi("CreateSolidBrush", rgb(c))
		u32("FillRect", dc, uintptr(unsafe.Pointer(&r)), brush)
		gdi("DeleteObject", brush)
	}
	white := [3]uint8{255, 255, 255}
	box(rect{0, 0, w, h}, b.look.Back(left, b.runs))
	box(rect{0, 0, int32(float64(w) * b.look.Part(left)), h}, b.look.Color(left, b.runs))

	line := int32(scaled(2))
	pen, none := gdi("CreatePen", 0, uintptr(line), rgb(white)), gdi("GetStockObject", 5)
	oldPen, oldBrush := gdi("SelectObject", dc, pen), gdi("SelectObject", dc, none)
	gdi("RoundRect", dc, uintptr(line/2), uintptr(line/2), uintptr(w-line/2+1), uintptr(h-line/2+1), uintptr(h), uintptr(h))
	gdi("SelectObject", dc, oldPen)
	gdi("SelectObject", dc, oldBrush)
	gdi("DeleteObject", pen)

	font := call(gdi32.NewProc("CreateFontW"), scaled(21), 0, 0, 0, 700, 0, 0, 0, 1, 0, 0, 4, 0, uintptr(unsafe.Pointer(ptr("Segoe UI"))))
	old := gdi("SelectObject", dc, font)
	gdi("SetBkMode", dc, 1)
	text := func(dx, dy int32, c [3]uint8) {
		r := rect{dx, dy, w + dx, h + dy}
		gdi("SetTextColor", dc, rgb(c))
		u32("DrawTextW", dc, uintptr(unsafe.Pointer(ptr(rules.CountdownText(left)))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x25) // one line in the middle
	}
	// A dark edge keeps it readable on every colour.
	for _, d := range [][2]int32{{-1, -1}, {0, -1}, {1, -1}, {-1, 0}, {1, 0}, {-1, 1}, {0, 1}, {1, 1}} {
		text(d[0], d[1], [3]uint8{0x24, 0x1a, 0x16})
	}
	text(0, 0, white)
	gdi("SelectObject", dc, old)
	gdi("DeleteObject", font)
	if !b.runs { // time stands still
		for i := range int32(2) {
			x := int32(scaled(16)) + i*int32(scaled(6))
			box(rect{x, h/2 - int32(scaled(5)), x + int32(scaled(3)), h/2 + int32(scaled(5))}, white)
		}
	}
	const copyAll = 0xCC0020
	gdi("BitBlt", to, 0, 0, uintptr(w), uintptr(h), dc, 0, 0, copyAll)
}
