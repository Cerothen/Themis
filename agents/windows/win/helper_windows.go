package win

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"

	"github.com/Cerothen/themis/agents/windows/core"
	"github.com/Cerothen/themis/agents/windows/rules"
	"github.com/Cerothen/themis/agents/windows/tiles"
)

// Helper is what the service starts in each signed-in account. It does what it is told and reports
// what it sees; it knows no rules.
func Helper(pipe string) error {
	noteFile()
	for _, e := range os.Environ() { // set by the child, these would let another program into our pages
		if name, _, _ := strings.Cut(e, "="); steering(e) {
			_ = os.Unsetenv(name)
		}
	}
	conn, err := dialPipe(pipe, 10*time.Second)
	if err != nil {
		return err
	}
	h := &helper{jobs: make(chan func(), 64), quiet: map[uint32]bool{}}
	h.wire = newWire(conn, h.handle)
	go func() {
		h.wire.listen()
		// Without the service nothing may stay on the screen; it starts a new helper when it is back.
		os.Exit(0)
	}()
	go h.watch()
	go h.volume.run()
	return h.windows()
}

// Note keeps why the helper ended, and what Go prints when it breaks, in the account's own folder.
func Note(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, time.Now().Format(time.DateTime), err)
	}
}

func noteFile() {
	dir, err := os.UserCacheDir()
	if err != nil {
		return
	}
	dir = filepath.Join(dir, Product)
	_ = os.MkdirAll(dir, 0o700)
	name := filepath.Join(dir, "helper.log")
	if st, err := os.Stat(name); err == nil && st.Size() > 0 { // why the last one ended
		_ = os.Rename(name, name+".1")
	}
	f, err := os.OpenFile(name, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err == nil {
		os.Stderr = f
		_ = debug.SetCrashOutput(f, debug.CrashOptions{})
	}
}

type helper struct {
	wire *wire
	jobs chan func()

	// Everything below belongs to the thread that owns the windows.
	window  uintptr
	note    string // what a parent is doing on this computer now
	web     *edge.Chromium
	making  bool
	noWeb   bool
	next    string // the address to show
	covered bool
	visible bool // before the screen was covered
	text    string
	shades  []uintptr
	hook    uintptr
	quiet   map[uint32]bool // programs that were silenced
	held    int
	bar     bar

	ears   ears
	volume limiter
	radio  bluetoothSwitch

	mu    sync.Mutex
	cover bool
	still map[uint32]bool // suspended programs: calls into them don't return
	stop  *time.Timer     // of the ringing
}

const (
	wmDestroy, wmSize, wmClose, wmPaint     = 0x2, 0x5, 0x10, 0xf
	wmDisplayChange, wmTimer, wmActivate    = 0x7e, 0x113, 0x6
	wmQueryEndSession                       = 0x11
	wmJob, wmTray, wmDPIChanged, wmSetFocus = 0x8001, 0x8002, 0x2e0, 0x7
	styleWindow, stylePopup                 = 0xcf0000 | 0x2000000, 0x80000000 | 0x2000000 // with WS_CLIPCHILDREN
	topmost, swpShow, swpFrame, swpNoMove   = ^uintptr(0), 0x40, 0x20, 0x3
	noTopmost                               = ^uintptr(1)
)

// do runs f on the windows' thread and waits for it.
func (h *helper) do(f func()) {
	done := make(chan struct{})
	h.jobs <- func() { defer close(done); f() }
	u32("PostMessageW", h.window, wmJob, 0, 0)
	select {
	case <-done:
	case <-time.After(30 * time.Second):
	}
}

func (h *helper) handle(kind string, data json.RawMessage) (any, error) {
	read := func(v any) error { return json.Unmarshal(data, v) }
	switch kind {
	case "show":
		var p showPage
		if err := read(&p); err != nil {
			return nil, err
		}
		var err error
		h.do(func() { err = h.show(p) })
		return nil, err
	case "uncover":
		h.do(h.uncover)
	case "notify":
		var n notice
		if err := read(&n); err != nil {
			return nil, err
		}
		h.do(func() { h.tray(1, &n) })
	case "status": // what the icon beside the clock says
		var note string
		if err := read(&note); err != nil {
			return nil, err
		}
		h.do(func() { h.note = note; h.tray(1, nil) })
	case "last": // what is left of the last minutes, or nothing
		var l *core.Last
		if err := read(&l); err != nil {
			return nil, err
		}
		h.do(func() { h.bar.show(l) })
	case "volume": // how loud it may get, or nothing
		var v *rules.Volume
		if err := read(&v); err != nil {
			return nil, err
		}
		h.volume.limit(v)
	case "bluetooth": // it has to be on, or off
		var on bool
		if err := read(&on); err != nil {
			return nil, err
		}
		return h.radio.keep(on)
	case "loudness": // a parent sets it once
		var percent int
		if err := read(&percent); err != nil {
			return nil, err
		}
		var (
			said string
			err  error
		)
		h.do(func() { said, err = h.volume.set(percent) })
		return said, err
	case "dark": // nobody is there
		darken()
	case "lock":
		if u32("LockWorkStation") == 0 {
			return nil, errors.New("Windows didn't lock")
		}
	case "launch":
		var l launch
		if err := read(&l); err != nil {
			return nil, err
		}
		return nil, start(l)
	case "close": // asks a program to end, so that it can offer to save
		var pid uint32
		if err := read(&pid); err != nil {
			return nil, err
		}
		n := 0
		for _, w := range topWindows() {
			if owner := windowPID(w); owner == pid && u32("IsWindowVisible", w) != 0 {
				u32("PostMessageW", w, wmClose, 0, 0)
				n++
			}
		}
		return n, nil
	case "windows": // the programs that somebody can see or switch to
		return shownPIDs(), nil
	case "still":
		var pids []uint32
		if err := read(&pids); err != nil {
			return nil, err
		}
		still := map[uint32]bool{}
		for _, p := range pids {
			still[p] = true
		}
		// On the windows' thread, so that nothing is in the middle of a call into one of them.
		h.do(func() {
			h.mu.Lock()
			h.still = still
			h.mu.Unlock()
		})
	case "shot":
		if onSecure() {
			return nil, errSecure
		}
		var p core.Picture
		if err := read(&p); err != nil {
			return nil, err
		}
		return screenshot(p)
	case "view":
		if onSecure() {
			return nil, errSecure
		}
		var p core.Picture
		if err := read(&p); err != nil {
			return nil, err
		}
		return view(p)
	case "sound":
		return h.ears.take()
	case "input":
		var i input
		if err := read(&i); err != nil {
			return nil, err
		}
		if onSecure() {
			return nil, errSecure
		}
		i.play()
	case "ring":
		var r ringing
		if err := read(&r); err != nil {
			return nil, err
		}
		h.ring(r)
	case "names": // what the account calls its Store apps
		var ask []string
		if err := read(&ask); err != nil {
			return nil, err
		}
		out := map[string]string{}
		for _, s := range ask {
			if t := indirect(s); t != "" {
				out[s] = t
			}
		}
		return out, nil
	default:
		return nil, errors.New("unknown request: " + kind)
	}
	return nil, nil
}

func (h *helper) ring(r ringing) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stop != nil {
		h.stop.Stop()
		h.stop = nil
	}
	h.volume.loud(r.On && r.Loud)
	ring(r.On)
	if r.On {
		h.stop = time.AfterFunc(time.Minute, func() { ring(false); h.volume.loud(false) })
	}
}

func start(l launch) error {
	if l.Store {
		l.File, l.Args = "explorer.exe", `shell:AppsFolder\`+l.File
	}
	return windows.ShellExecute(0, ptr("open"), ptr(l.File), ptr(l.Args), ptr(filepath.Dir(l.File)), windows.SW_SHOWNORMAL)
}

func indirect(s string) string {
	buf := make([]uint16, 512)
	f := shlwapi.NewProc("SHLoadIndirectString")
	if f.Find() != nil {
		return ""
	}
	if r, _, _ := f.Call(uintptr(unsafe.Pointer(ptr(s))), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0); r != 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

// --- Windows ------------------------------------------------------------------------------------------

type wndClass struct {
	size, style                        uint32
	proc                               uintptr
	clsExtra, wndExtra                 int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
	small                              uintptr
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	w, l    uintptr
	time    uint32
	pt      point
	_       uint32
}

const className = Product + "Page"

func (h *helper) windows() error {
	runtime.LockOSThread()
	u32("SetProcessDpiAwarenessContext", ^uintptr(3)) // each monitor in its own size, version 2
	const apartment = 2
	call(ole32.NewProc("CoInitializeEx"), 0, apartment)
	instance := call(kernel32.NewProc("GetModuleHandleW"), 0)
	icon := u32("LoadIconW", instance, 1)
	if icon == 0 {
		icon = u32("LoadIconW", 0, 32516) // a plain "information" one
	}
	c := wndClass{proc: windows.NewCallback(h.proc), instance: instance, icon: icon, small: icon, cursor: u32("LoadCursorW", 0, 32512), background: call(gdi32.NewProc("CreateSolidBrush"), 0x1f1610), name: ptr(className)}
	c.size = uint32(unsafe.Sizeof(c))
	if r := u32("RegisterClassExW", uintptr(unsafe.Pointer(&c))); r == 0 {
		return errors.New("no window class")
	}
	h.window = u32("CreateWindowExW", 0, uintptr(unsafe.Pointer(ptr(className))), uintptr(unsafe.Pointer(ptr(Product))), styleWindow, 0x80000000, 0x80000000, scaled(1100), scaled(780), 0, 0, instance, 0)
	if h.window == 0 {
		return errors.New("no window")
	}
	h.tray(0, nil)
	call(kernel32.NewProc("SetProcessShutdownParameters"), 0x3ff, 0) // is told of the end before all others
	u32("SetTimer", h.window, 1, 400, 0)
	u32("PostMessageW", h.window, wmJob, 0, 0) // for what the service asked before there was a window
	pump()
	return nil
}

func pump() {
	var m winMsg
	for int32(u32("GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0)) > 0 {
		u32("TranslateMessage", uintptr(unsafe.Pointer(&m)))
		u32("DispatchMessageW", uintptr(unsafe.Pointer(&m)))
	}
}

func scaled(n uintptr) uintptr {
	d := u32("GetDpiForSystem")
	if d == 0 {
		d = 96
	}
	return n * d / 96
}

func (h *helper) proc(w, m, wp, lp uintptr) uintptr {
	switch m {
	case wmJob:
		for {
			select {
			case f := <-h.jobs:
				f()
				continue
			default:
			}
			return 0
		}
	case wmClose:
		if w == h.window && !h.covered {
			u32("ShowWindow", w, windows.SW_HIDE)
			h.blank()
		}
		return 0
	case wmSize:
		if w == h.window && h.web != nil {
			h.web.Resize()
		}
	case wmSetFocus:
		if w == h.window && h.web != nil {
			h.web.Focus()
		}
	case wmDPIChanged:
		if r := (*rect)(unsafe.Pointer(lp)); w == h.window && !h.covered { //nolint:govet // Windows' own rectangle
			u32("SetWindowPos", w, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.w()), uintptr(r.h()), 0x14)
		}
		return 0
	case wmDisplayChange:
		if w == h.window && h.covered {
			h.spread()
		}
	case wmTimer:
		if w == h.window && h.covered {
			h.hold()
		}
		return 0
	case wmPaint:
		h.paint(w)
		return 0
	case wmTray:
		if lp&0xffff == 0x202 || lp&0xffff == 0x205 || lp&0xffff == 0x405 { // clicked, or the notice was
			go func() { _ = h.wire.tell("home", nil) }()
		}
		return 0
	case wmQueryEndSession:
		if w == h.window { // suspended programs couldn't answer this, and Windows would end them
			_ = h.wire.ask("leaving", nil, nil, 3*time.Second)
		}
		return 1
	case wmDestroy:
		if w == h.window {
			h.tray(2, nil)
			u32("PostQuitMessage", 0)
		}
		return 0
	}
	return u32("DefWindowProcW", w, m, wp, lp)
}

// paint shows the text behind the page, for as long as there is no page.
func (h *helper) paint(w uintptr) {
	var ps [128]byte
	dc := u32("BeginPaint", w, uintptr(unsafe.Pointer(&ps)))
	defer u32("EndPaint", w, uintptr(unsafe.Pointer(&ps)))
	if w != h.window || h.text == "" {
		return
	}
	var r rect
	u32("GetClientRect", w, uintptr(unsafe.Pointer(&r)))
	font := call(gdi32.NewProc("CreateFontW"), scaled(34), 0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(ptr("Segoe UI"))))
	old := call(gdi32.NewProc("SelectObject"), dc, font)
	call(gdi32.NewProc("SetTextColor"), dc, 0xf6eee8)
	call(gdi32.NewProc("SetBkMode"), dc, 1)
	r.Top = r.h() / 3
	r.Left, r.Right = r.w()/8, r.w()*7/8
	u32("DrawTextW", dc, uintptr(unsafe.Pointer(ptr(h.text))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x11) // centred, more than one line
	call(gdi32.NewProc("SelectObject"), dc, old)
	call(gdi32.NewProc("DeleteObject"), font)
}

func (h *helper) show(p showPage) error {
	if h.noWeb && !p.Cover {
		return errors.New("WebView2 is missing")
	}
	h.text = p.Text
	if p.Cover && !h.covered {
		h.visible = u32("IsWindowVisible", h.window) != 0
		h.covered = true
		h.mu.Lock()
		h.cover = true
		h.mu.Unlock()
		h.spread()
		h.hook = u32("SetWindowsHookExW", 13, keyFilter, call(kernel32.NewProc("GetModuleHandleW"), 0), 0)
		hush(true, h.quiet)
	}
	if !h.covered {
		if u32("IsIconic", h.window) != 0 || u32("IsWindowVisible", h.window) == 0 {
			u32("ShowWindow", h.window, windows.SW_SHOWNORMAL)
		}
	}
	u32("InvalidateRect", h.window, 0, 1)
	h.front()
	h.next = p.URL
	switch {
	case h.web != nil:
		h.navigate()
	case h.noWeb:
		return errors.New("WebView2 is missing")
	case !h.making:
		// Making the web view takes a second or more, and handles other messages meanwhile.
		h.making = true
		go h.do(h.browser)
		time.AfterFunc(30*time.Second, func() {
			h.do(func() {
				if h.web == nil && !h.noWeb {
					h.noWeb = true
					go func() { _ = h.wire.tell("noweb", "the web view doesn't start") }()
				}
			})
		})
	}
	return nil
}

func (h *helper) navigate() {
	h.web.Navigate(h.next)
	h.web.Resize()
	h.web.Focus()
}

// browser puts the web view into the window.
func (h *helper) browser() {
	without := func(err error) {
		h.noWeb = true
		Note(err)
		go func() { _ = h.wire.tell("noweb", err.Error()) }()
	}
	if v, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString(""); err != nil || v == "" {
		h.noWeb = true
		go func() { _ = h.wire.tell("noruntime", nil) }()
		return
	}
	w := edge.NewChromium()
	w.SetErrorCallback(func(err error) {
		if h.web != nil {
			Note(err)
			return // the library ends the program now, and the service starts a new helper
		}
		// It couldn't be made. The cover has to stay without it, so this never returns.
		without(err)
		pump()
		os.Exit(0)
	})
	if dir, err := os.UserCacheDir(); err == nil {
		w.DataPath = filepath.Join(dir, Product, "WebView")
	}
	w.AdditionalBrowserArgs = []string{"--autoplay-policy=no-user-gesture-required"} // sounds of games
	w.MessageCallback = func(m string, _ *edge.ICoreWebView2, _ *edge.ICoreWebView2WebMessageReceivedEventArgs) {
		if m == "close" {
			u32("PostMessageW", h.window, wmClose, 0, 0)
		}
	}
	w.ProcessFailedCallback = func(_ *edge.ICoreWebView2, a *edge.ICoreWebView2ProcessFailedEventArgs) {
		if kind, err := a.GetProcessFailedKind(); err == nil && (kind == 0 || kind == 1) {
			os.Exit(1) // the browser itself, or our page: the service starts a new helper
		}
	}
	// A page only gets a frame that asks for the camera when a parent allowed it for the game.
	w.SetGlobalPermission(edge.CoreWebView2PermissionStateAllow)
	w.Embed(h.window)
	w.SetBackgroundColour(0x10, 0x16, 0x1f, 255)
	if s, err := w.GetSettings(); err == nil {
		for _, set := range []func(bool) error{s.PutAreDevToolsEnabled, s.PutAreDefaultContextMenusEnabled, s.PutIsStatusBarEnabled, s.PutIsZoomControlEnabled, s.PutAreBrowserAcceleratorKeysEnabled, s.PutIsBuiltInErrorPageEnabled} {
			_ = set(false)
		}
	}
	h.web = w
	h.navigate()
}

// blank ends whatever the page does while its window is closed.
func (h *helper) blank() {
	if h.web != nil {
		h.web.Navigate("about:blank")
	}
}

// spread lays the page over the main monitor and dark windows over the others.
func (h *helper) spread() {
	u32("SetWindowLongPtrW", h.window, ^uintptr(15), stylePopup)
	for _, s := range h.shades {
		u32("DestroyWindow", s)
	}
	h.shades = nil
	for _, m := range monitors() {
		if m.primary {
			u32("SetWindowPos", h.window, topmost, uintptr(m.r.Left), uintptr(m.r.Top), uintptr(m.r.w()), uintptr(m.r.h()), swpShow|swpFrame)
			continue
		}
		const toolWindow, noActivate = 0x80, 0x8000000
		s := u32("CreateWindowExW", 8|toolWindow|noActivate, uintptr(unsafe.Pointer(ptr(className))), 0, 0x80000000|0x10000000, uintptr(m.r.Left), uintptr(m.r.Top), uintptr(m.r.w()), uintptr(m.r.h()), 0, 0, call(kernel32.NewProc("GetModuleHandleW"), 0), 0)
		h.shades = append(h.shades, s)
	}
}

// hold keeps the page on top while the screen is covered.
func (h *helper) hold() {
	if h.held++; h.held%8 == 0 { // every few seconds
		hush(true, h.quiet)
	}
	for _, s := range h.shades {
		u32("SetWindowPos", s, topmost, 0, 0, 0, 0, swpNoMove|swpShow|0x10)
	}
	if uintptr(windows.GetForegroundWindow()) != h.window {
		h.front()
	} else {
		u32("SetWindowPos", h.window, topmost, 0, 0, 0, 0, swpNoMove|0x10)
	}
}

// front brings the window before all others. Windows only lets the program in front do that, so
// this joins its queue for a moment.
func (h *helper) front() {
	if u32("IsIconic", h.window) != 0 {
		u32("ShowWindow", h.window, windows.SW_RESTORE)
	}
	other := uintptr(windows.GetForegroundWindow())
	mine := call(kernel32.NewProc("GetCurrentThreadId"))
	theirs := u32("GetWindowThreadProcessId", other, 0)
	if h.isStill(other) {
		// Joining the queue of a suspended program would stop this one too. Windows also lets a
		// program come to the front after the Alt key.
		theirs = 0
		u32("keybd_event", 0x12, 0, 0, 0)
		u32("keybd_event", 0x12, 0, 2, 0)
	}
	if theirs != 0 && theirs != mine {
		u32("AttachThreadInput", mine, theirs, 1)
		defer u32("AttachThreadInput", mine, theirs, 0)
	}
	place := uintptr(0)
	if h.covered {
		place = topmost
	}
	u32("SetWindowPos", h.window, place, 0, 0, 0, 0, swpNoMove|swpShow)
	u32("BringWindowToTop", h.window)
	u32("SetForegroundWindow", h.window)
}

// isStill reports whether a window belongs to a suspended program.
func (h *helper) isStill(w uintptr) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.still) > 0 && (h.still[windowPID(w)] || h.still[appPID(w)])
}

func (h *helper) uncover() {
	if !h.covered {
		return
	}
	h.covered = false
	h.mu.Lock()
	h.cover = false
	h.mu.Unlock()
	if h.hook != 0 {
		u32("UnhookWindowsHookEx", h.hook)
		h.hook = 0
	}
	hush(false, h.quiet)
	for _, s := range h.shades {
		u32("DestroyWindow", s)
	}
	h.shades, h.text = nil, ""
	// Hidden before its style changes: that says "not visible", and then nothing would hide it.
	u32("ShowWindow", h.window, windows.SW_HIDE)
	u32("SetWindowLongPtrW", h.window, ^uintptr(15), styleWindow)
	flags := uintptr(swpFrame)
	if h.visible {
		flags |= swpShow
	}
	u32("SetWindowPos", h.window, noTopmost, scaled(80), scaled(60), scaled(1100), scaled(780), flags)
	if !h.visible {
		h.blank()
	}
}

// keyFilter swallows the keys that lead away from a covered screen. Ctrl+Alt+Del always works.
var keyFilter = windows.NewCallback(func(code int32, wp, lp uintptr) uintptr {
	if code == 0 {
		k := (*struct{ key, scan, flags, time uint32 })(unsafe.Pointer(lp)) //nolint:govet // Windows' own structure
		alt := k.flags&0x20 != 0
		ctrl := u32("GetAsyncKeyState", 0x11)&0x8000 != 0
		switch {
		case k.key == 0x5b || k.key == 0x5c || k.key == 0x5d, // the Windows and menu keys
			alt && (k.key == 0x09 || k.key == 0x1b || k.key == 0x73 || k.key == 0x20), // Alt with Tab, Esc, F4, space
			ctrl && k.key == 0x1b:
			return 1
		}
	}
	return u32("CallNextHookEx", 0, uintptr(code), wp, lp)
})

type monitor struct {
	r       rect
	primary bool
}

var (
	found   []monitor
	eachOne = windows.NewCallback(func(m, _, _, _ uintptr) uintptr {
		i := struct {
			size    uint32
			r, work rect
			flags   uint32
		}{size: 40}
		if u32("GetMonitorInfoW", m, uintptr(unsafe.Pointer(&i))) != 0 {
			found = append(found, monitor{i.r, i.flags&1 != 0})
		}
		return 1
	})
)

func monitors() []monitor {
	found = nil
	u32("EnumDisplayMonitors", 0, 0, eachOne, 0)
	return found
}

type trayIcon struct {
	size        uint32
	hwnd        uintptr
	id, flags   uint32
	message     uint32
	icon        uintptr
	tip         [128]uint16
	state, mask uint32
	info        [256]uint16
	version     uint32
	title       [64]uint16
	infoFlags   uint32
	item        windows.GUID
	balloonIcon uintptr
}

// tray adds (0), changes (1) or removes (2) the icon beside the clock; a change with a notice shows it.
func (h *helper) tray(what uintptr, n *notice) {
	t := trayIcon{hwnd: h.window, id: 1, flags: 7, message: wmTray, icon: u32("SendMessageW", h.window, 0x7f, 0, 0)}
	t.size = uint32(unsafe.Sizeof(t))
	if t.icon == 0 {
		t.icon = u32("GetClassLongPtrW", h.window, ^uintptr(13))
	}
	put := func(to []uint16, s string) {
		u, _ := windows.UTF16FromString(s)
		if len(u) > len(to) {
			u = append(u[:len(to)-1:len(to)-1], 0)
		}
		copy(to, u)
	}
	tip := Product
	if h.note != "" {
		tip += "\n" + h.note
	}
	put(t.tip[:], tip)
	if n != nil {
		t.flags, t.infoFlags = 0x10, 1
		title, body := n.Title, n.Body
		if body == "" { // Windows shows nothing without one
			title, body = Product, n.Title
		}
		put(t.title[:], title)
		put(t.info[:], body)
	}
	if call(shell32.NewProc("Shell_NotifyIconW"), what, uintptr(unsafe.Pointer(&t))) == 0 && what == 1 {
		h.tray(0, nil) // the desktop was started again since
		call(shell32.NewProc("Shell_NotifyIconW"), what, uintptr(unsafe.Pointer(&t)))
	}
}

// --- What is on the screen --------------------------------------------------------------------------------

var (
	listed   []uintptr
	listing  sync.Mutex
	eachTop  = windows.NewCallback(func(w, _ uintptr) uintptr { listed = append(listed, w); return 1 })
	eachPart = windows.NewCallback(func(w, _ uintptr) uintptr { listed = append(listed, w); return 1 })
)

func topWindows() []uintptr {
	listing.Lock()
	defer listing.Unlock()
	listed = nil
	u32("EnumWindows", eachTop, 0)
	return slices.Clone(listed)
}

func partsOf(w uintptr) []uintptr {
	listing.Lock()
	defer listing.Unlock()
	listed = nil
	u32("EnumChildWindows", w, eachPart, 0)
	return slices.Clone(listed)
}

func windowPID(w uintptr) uint32 {
	var pid uint32
	u32("GetWindowThreadProcessId", w, uintptr(unsafe.Pointer(&pid)))
	return pid
}

// appPID is the program a window shows: a Store app lives inside a frame of Windows'.
func appPID(w uintptr) uint32 {
	pid := windowPID(w)
	if windowClass(w) == "ApplicationFrameWindow" {
		for _, c := range partsOf(w) {
			if p := windowPID(c); p != pid && windowClass(c) == "Windows.UI.Core.CoreWindow" {
				return p
			}
		}
	}
	return pid
}

// shownPIDs are the programs with a window of the kind that stands in the taskbar.
func shownPIDs() []uint32 {
	const style, owner, toolWindow, appWindow, noActivate = ^uintptr(19), 4, 0x80, 0x40000, 0x8000000
	out := []uint32{}
	for _, w := range topWindows() {
		if u32("IsWindowVisible", w) == 0 {
			continue
		}
		ex := u32("GetWindowLongPtrW", w, style)
		if ex&appWindow == 0 && (ex&(toolWindow|noActivate) != 0 || u32("GetWindow", w, owner) != 0) {
			continue
		}
		if p := appPID(w); p != 0 && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

func windowClass(w uintptr) string {
	buf := make([]uint16, 128)
	u32("GetClassNameW", w, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf)
}

func idle() time.Duration {
	i := struct{ size, at uint32 }{size: 8}
	if u32("GetLastInputInfo", uintptr(unsafe.Pointer(&i))) == 0 {
		return 0
	}
	return time.Duration(uint32(call(kernel32.NewProc("GetTickCount")))-i.at) * time.Millisecond
}

// watch reports who is in front, once a second and when it changes.
func (h *helper) watch() {
	runtime.LockOSThread()
	const free = 0
	call(ole32.NewProc("CoInitializeEx"), 0, free)
	buf := make([]uint16, 85)
	lang := ""
	if call(kernel32.NewProc("GetUserDefaultLocaleName"), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))) > 0 {
		lang = windows.UTF16ToString(buf)
	}
	var bar addressBar
	var last report
	names, files := map[uint32]string{}, map[uint32]string{}
	var known games
	var pad pads
	at := time.Time{}
	for ; ; time.Sleep(250 * time.Millisecond) {
		w := uintptr(windows.GetForegroundWindow())
		r := report{Lang: lang, PID: appPID(w)}
		h.mu.Lock()
		r.Covered = h.cover
		h.mu.Unlock()
		r.Worn = h.volume.ears()
		if r.PID == uint32(os.Getpid()) {
			r.Own = true
		}
		if r.PID == last.PID && r.Covered == last.Covered && r.Worn == last.Worn && time.Since(at) < time.Second {
			continue
		}
		at = time.Now()
		if r.PID != 0 && !r.Own {
			name, ok := names[r.PID]
			if !ok {
				if len(names) > 500 {
					clear(names)
					clear(files)
				}
				if p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, r.PID); err == nil {
					file, _ := processPath(p)
					name, files[r.PID] = base(file), file
					_ = windows.CloseHandle(p)
				}
				names[r.PID] = name
			}
			if browsers[name] != "" && !h.isStill(w) {
				r.URL = bar.read(w, name)
			}
		}
		// A film keeps the screen on for somebody who only watches. A game does so by itself.
		// A browser never counts as a game: the list is the account's own, so a child could add one.
		if n := min(idle(), pad.idle()); !displayWanted() || browsers[names[r.PID]] == "" && known.has(files[r.PID]) {
			r.Idle = n.Milliseconds()
		}
		last = r
		if h.wire.tell("seen", r) != nil {
			return
		}
	}
}

var shownAt time.Time // when a parent in control last kept the display on

// stayOn counts as somebody using the computer, so that the display doesn't go off. Control
// calls it with every picture; without it Windows goes back to its own times.
func stayOn() {
	const system, display, move = 0x1, 0x2, 0x1
	call(kernel32.NewProc("SetThreadExecutionState"), system|display)
	if time.Since(shownAt) > 30*time.Second { // control only began: only the mouse turns on a display that is off
		u32("mouse_event", move, 1, 0, 0, 0)
		u32("mouse_event", move, ^uintptr(0), 0, 0, 0)
	}
	shownAt = time.Now()
}

// viewed is the last picture of a live view that this helper gave out.
var viewed tiles.Screen

// view is what changed on the monitors since the picture that p names, or all of them.
func view(p core.Picture) (any, error) {
	m, err := grab(p)
	if err != nil {
		return nil, err
	}
	return viewed.Next(m, p.Base, p.Parts, p.Quality)
}

// screenshot is a picture of all monitors as JPEG.
func screenshot(p core.Picture) ([]byte, error) {
	m, err := grab(p)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, &jpeg.Options{Quality: min(max(p.Quality, 1), 100)}); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// grab is a picture of all monitors.
func grab(p core.Picture) (*image.RGBA, error) {
	if p.Awake {
		stayOn()
	}
	metric := func(n uintptr) int { return int(int32(u32("GetSystemMetrics", n))) }
	x, y, w, t := metric(76), metric(77), metric(78), metric(79)
	if w <= 0 || t <= 0 {
		return nil, errors.New("there is no screen")
	}
	ow, oh := w, t
	if p.Width > 0 && w > p.Width {
		ow, oh = p.Width, t*p.Width/w
	}
	screen := u32("GetDC", 0)
	defer u32("ReleaseDC", 0, screen)
	dc := call(gdi32.NewProc("CreateCompatibleDC"), screen)
	defer call(gdi32.NewProc("DeleteDC"), dc)
	head := bitmapHead{size: 40, w: int32(ow), h: -int32(oh), planes: 1, bits: 32}
	var px unsafe.Pointer
	bmp := call(gdi32.NewProc("CreateDIBSection"), screen, uintptr(unsafe.Pointer(&head)), 0, uintptr(unsafe.Pointer(&px)), 0, 0)
	if bmp == 0 || px == nil {
		return nil, errors.New("no memory for a picture")
	}
	defer call(gdi32.NewProc("DeleteObject"), bmp)
	old := call(gdi32.NewProc("SelectObject"), dc, bmp)
	defer call(gdi32.NewProc("SelectObject"), dc, old)
	call(gdi32.NewProc("SetStretchBltMode"), dc, 4) // smooth
	how := uintptr(0x40CC0020)                      // with windows that are drawn in layers
	if p.Live {
		how = 0xCC0020 // the other way makes the mouse pointer flicker
	}
	if call(gdi32.NewProc("StretchBlt"), dc, 0, 0, uintptr(ow), uintptr(oh), screen, uintptr(x), uintptr(y), uintptr(w), uintptr(t), how) == 0 {
		return nil, errors.New("the screen can't be read now")
	}
	call(gdi32.NewProc("GdiFlush"))
	src := unsafe.Slice((*byte)(px), ow*oh*4)
	m := image.NewRGBA(image.Rect(0, 0, ow, oh))
	for i := 0; i < len(src); i += 4 {
		m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = src[i+2], src[i+1], src[i], 255
	}
	return m, nil
}

// input is one action of a parent on the live view. Places are fractions of all monitors.
type input struct {
	Kind       string
	X, Y       float64
	X2, Y2     float64
	DurationMs int
	Notches    int
	Text       string
	Key        string
	Mods       []string
}

func (i input) play() {
	const move, leftDown, leftUp, rightDown, rightUp, absolute = 0x1, 0x2, 0x4, 0x8, 0x10, 0x8000 | 0x4000
	at := func(x, y float64) {
		c := func(f float64) uintptr { return uintptr(min(max(f, 0), 1) * 65535) }
		u32("mouse_event", move|absolute, c(x), c(y), 0, 0)
	}
	press := func(keys ...uint16) {
		send := func(k uint16, flags uintptr) {
			code := uintptr(k &^ extended)
			if k&extended != 0 {
				flags |= 1
			}
			u32("keybd_event", code, u32("MapVirtualKeyW", code, 0), flags, 0)
		}
		for _, k := range keys {
			send(k, 0)
		}
		for _, k := range slices.Backward(keys) {
			send(k, 2)
		}
	}
	switch i.Kind {
	case "tap":
		at(i.X, i.Y)
		u32("mouse_event", leftDown, 0, 0, 0, 0)
		u32("mouse_event", leftUp, 0, 0, 0, 0)
	case "long_press":
		at(i.X, i.Y)
		u32("mouse_event", rightDown, 0, 0, 0, 0)
		u32("mouse_event", rightUp, 0, 0, 0, 0)
	case "swipe":
		at(i.X, i.Y)
		u32("mouse_event", leftDown, 0, 0, 0, 0)
		const steps = 20
		for n := 1; n <= steps; n++ {
			time.Sleep(time.Duration(min(max(i.DurationMs, 80), 3000)) * time.Millisecond / steps)
			f := float64(n) / steps
			at(i.X+(i.X2-i.X)*f, i.Y+(i.Y2-i.Y)*f)
		}
		u32("mouse_event", leftUp, 0, 0, 0, 0)
	case "scroll":
		at(i.X, i.Y)
		u32("mouse_event", 0x800, 0, 0, uintptr(-i.Notches*120), 0)
	case "back":
		press(chord("left", []string{"alt"})...)
	case "home":
		press(chord("d", []string{"win"})...)
	case "recents":
		press(chord("tab", []string{"win"})...)
	case "notifications":
		press(chord("n", []string{"win"})...)
	case "key":
		press(chord(i.Key, i.Mods)...)
	case "text":
		for _, r := range i.Text {
			switch r {
			case '\r':
			case '\n':
				press(keyCodes["enter"])
			case '\t':
				press(keyCodes["tab"])
			default:
				typeRune(r)
			}
		}
	}
}

// typeRune types a character whatever the keyboard's language is.
func typeRune(r rune) {
	type keyInput struct { // INPUT with a KEYBDINPUT, which is as long as the longest kind
		kind        uint32
		_           uint32
		code, scan  uint16
		flags, time uint32
		extra       uintptr
		_           [8]byte
	}
	const unicode, up = 0x4, 0x2
	for _, u := range utf16.AppendRune(nil, r) {
		in := [2]keyInput{{kind: 1, scan: u, flags: unicode}, {kind: 1, scan: u, flags: unicode | up}}
		u32("SendInput", 2, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in[0]))
	}
}

// box shows a message to whoever runs the installer.
func box(text string, flags uintptr) int {
	return int(u32("MessageBoxW", 0, uintptr(unsafe.Pointer(ptr(text))), uintptr(unsafe.Pointer(ptr(Product))), flags|0x10000))
}
