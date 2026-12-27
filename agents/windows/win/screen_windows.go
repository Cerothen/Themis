package win

import (
	"errors"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// The power plan's "turn off the display after", in seconds; 0 is never.
var (
	videoGroup = windows.GUID{Data1: 0x7516b95f, Data2: 0xf776, Data3: 0x4464, Data4: [8]byte{0x8c, 0x53, 0x06, 0x16, 0x7f, 0x40, 0xcc, 0x99}}
	videoIdle  = windows.GUID{Data1: 0x3c0bc021, Data2: 0xc8a8, Data3: 0x4e07, Data4: [8]byte{0xa9, 0x73, 0x6b, 0x14, 0xcb, 0xcb, 0x2b, 0x7e}}
)

// screenTimes are the seconds on mains and on battery.
type screenTimes struct{ AC, DC uint32 }

func powerPlan() (windows.GUID, error) {
	var at *windows.GUID
	if n, _, _ := powrprof.NewProc("PowerGetActiveScheme").Call(0, uintptr(unsafe.Pointer(&at))); n != 0 || at == nil {
		return windows.GUID{}, errors.New("the power plan isn't known")
	}
	defer func() { _, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(at))) }()
	return *at, nil
}

func readScreenTimes(plan windows.GUID) (t screenTimes, err error) {
	for name, v := range map[string]*uint32{"PowerReadACValueIndex": &t.AC, "PowerReadDCValueIndex": &t.DC} {
		if n, _, _ := powrprof.NewProc(name).Call(0, uintptr(unsafe.Pointer(&plan)), uintptr(unsafe.Pointer(&videoGroup)), uintptr(unsafe.Pointer(&videoIdle)), uintptr(unsafe.Pointer(v))); n != 0 {
			return t, windows.Errno(n)
		}
	}
	return t, nil
}

func writeScreenTimes(plan windows.GUID, t screenTimes) error {
	for name, v := range map[string]uint32{"PowerWriteACValueIndex": t.AC, "PowerWriteDCValueIndex": t.DC} {
		if n, _, _ := powrprof.NewProc(name).Call(0, uintptr(unsafe.Pointer(&plan)), uintptr(unsafe.Pointer(&videoGroup)), uintptr(unsafe.Pointer(&videoIdle)), uintptr(v)); n != 0 {
			return windows.Errno(n)
		}
	}
	// A changed plan takes effect when it is chosen again.
	if now, err := powerPlan(); err != nil || now != plan {
		return err
	}
	if n, _, _ := powrprof.NewProc("PowerSetActiveScheme").Call(0, uintptr(unsafe.Pointer(&plan))); n != 0 {
		return windows.Errno(n)
	}
	return nil
}

// screenTimeout is after how long the display goes off now; 0 is never, or unknown.
func screenTimeout() time.Duration {
	plan, err := powerPlan()
	if err != nil {
		return 0
	}
	t, err := readScreenTimes(plan)
	if err != nil {
		return 0
	}
	s := struct {
		mains, battery, percent, saver byte
		left, full                     uint32
	}{}
	if call(kernel32.NewProc("GetSystemPowerStatus"), uintptr(unsafe.Pointer(&s))) != 0 && s.mains == 0 {
		return time.Duration(t.DC) * time.Second
	}
	return time.Duration(t.AC) * time.Second
}

// screen keeps the display's time at seconds, in whatever power plan is chosen, and for 0 gives every
// changed plan back what it had.
func (w *web) screen(seconds uint32) error {
	if seconds == 0 {
		var errs []error
		for id, was := range w.s.Screen {
			plan, err := windows.GUIDFromString(id)
			if err == nil {
				err = writeScreenTimes(plan, was)
			}
			errs = append(errs, err)
			delete(w.s.Screen, id)
		}
		if len(errs) > 0 {
			errs = append(errs, w.save())
		}
		return errors.Join(errs...)
	}
	plan, err := powerPlan()
	if err != nil {
		return err
	}
	is, err := readScreenTimes(plan)
	want := screenTimes{seconds, seconds}
	if err != nil || is == want {
		return err
	}
	if _, ok := w.s.Screen[plan.String()]; !ok {
		if w.s.Screen == nil {
			w.s.Screen = map[string]screenTimes{}
		}
		w.s.Screen[plan.String()] = is
		if err := w.save(); err != nil {
			return err
		}
	}
	return writeScreenTimes(plan, want)
}

// darken turns the displays off until somebody uses the computer again.
func darken() {
	const everyone, sysCommand, monitorPower, off = 0xffff, 0x112, 0xf170, 2
	u32("PostMessageW", everyone, sysCommand, monitorPower, off)
}

// games are the programs that Windows' Game Bar knows as games, by their paths. Only the account's
// own helper can read them.
type games struct {
	at   time.Time
	list map[string]bool
}

func (g *games) has(file string) bool {
	if time.Since(g.at) > time.Minute {
		g.at, g.list = time.Now(), map[string]bool{}
		const store = `System\GameConfigStore\Children`
		if k, err := registry.OpenKey(registry.CURRENT_USER, store, registry.ENUMERATE_SUB_KEYS); err == nil {
			ids, _ := k.ReadSubKeyNames(-1)
			_ = k.Close()
			for _, id := range ids {
				if k, err := registry.OpenKey(registry.CURRENT_USER, store+`\`+id, registry.QUERY_VALUE); err == nil {
					if s, _, err := k.GetStringValue("MatchedExeFullPath"); err == nil {
						g.list[strings.ToLower(filepath.Clean(s))] = true
					}
					_ = k.Close()
				}
			}
		}
	}
	return file != "" && g.list[strings.ToLower(filepath.Clean(file))]
}

// pads notices game controllers, whose use Windows doesn't count as input.
type pads struct {
	looked time.Time
	there  []uintptr
	last   map[uintptr]joystick
	moved  time.Time
}

type joystick struct {
	size, flags          uint32
	x, y, z, r, u, v     uint32
	buttons, button, hat uint32
	reserved1, reserved2 uint32
}

// idle is the time since one was used.
func (p *pads) idle() time.Duration {
	read := func(id uintptr) (joystick, bool) {
		const all = 0xff
		j := joystick{flags: all}
		j.size = uint32(unsafe.Sizeof(j))
		return j, winmm.NewProc("joyGetPosEx").Find() == nil && call(winmm.NewProc("joyGetPosEx"), id, uintptr(unsafe.Pointer(&j))) == 0
	}
	if time.Since(p.looked) > 10*time.Second { // asking for one that isn't there is slow
		p.looked, p.there = time.Now(), nil
		for id := uintptr(0); id < 16; id++ {
			if _, ok := read(id); ok {
				p.there = append(p.there, id)
			}
		}
	}
	if p.last == nil {
		p.last, p.moved = map[uintptr]joystick{}, time.Now()
	}
	for _, id := range p.there {
		if j, ok := read(id); ok {
			if was, seen := p.last[id]; !seen || moved(was, j) {
				p.last[id], p.moved = j, time.Now()
			}
		}
	}
	return time.Since(p.moved)
}

// moved leaves out the trembling of a stick that nobody holds.
func moved(a, b joystick) bool {
	const tremble = 4000 // of 65535
	for _, x := range [][2]uint32{{a.x, b.x}, {a.y, b.y}, {a.z, b.z}, {a.r, b.r}, {a.u, b.u}, {a.v, b.v}} {
		if max(x[0], x[1])-min(x[0], x[1]) > tremble {
			return true
		}
	}
	return a.buttons != b.buttons || a.hat != b.hat
}
