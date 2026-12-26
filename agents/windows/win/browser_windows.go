package win

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Browsers whose address bar can be read, and how people call them.
var browsers = map[string]string{"chrome.exe": "Chrome", "msedge.exe": "Edge", "firefox.exe": "Firefox", "brave.exe": "Brave", "opera.exe": "Opera", "vivaldi.exe": "Vivaldi", "chromium.exe": "Chromium"}

// addressBar reads the address in the browser window in front, through UI Automation, the way a
// screen reader does. All calls come from one thread.
type addressBar struct {
	auto    uintptr // IUIAutomation
	window  uintptr
	element uintptr
	missed  int
}

const (
	propControlType = 30003
	propFocus       = 30008
	propAutomation  = 30011
	propClass       = 30012
	propValue       = 30045
	descendants     = 4
)

type variant struct {
	kind uint16
	_    [3]uint16
	val  uintptr
	_    uintptr
}

func bstr(s string) uintptr {
	return call(oleaut32.NewProc("SysAllocString"), uintptr(unsafe.Pointer(ptr(s))))
}

func (a *addressBar) forget() {
	release(a.element)
	a.element, a.window, a.missed = 0, 0, 0
}

// read is the address, or "" while there is none or somebody is typing one.
func (a *addressBar) read(window uintptr, program string) string {
	if a.auto == 0 {
		if a.auto = create("{FF48DBA4-60EF-4201-AA87-54103EEF594E}", "{30CBE57D-D9D0-452A-AB13-7AC5AC4825EE}"); a.auto == 0 {
			return ""
		}
	}
	if window != a.window {
		a.forget()
		a.window = window
	}
	if a.element == 0 {
		// A window without an address bar, such as a web app, isn't searched every second.
		if a.missed++; a.missed > 3 && a.missed%15 != 0 {
			return ""
		}
		a.find(program)
		if a.element == 0 {
			return ""
		}
	}
	focus, ok := a.get(propFocus)
	if !ok {
		a.forget()
		return ""
	}
	if focus.val&0xffff != 0 {
		return ""
	}
	v, ok := a.get(propValue)
	if !ok || v.kind != 8 || v.val == 0 {
		return ""
	}
	defer call(oleaut32.NewProc("SysFreeString"), v.val)
	return strings.TrimSpace(windows.UTF16PtrToString((*uint16)(unsafe.Pointer(v.val)))) //nolint:govet // a string Windows gave us
}

func (a *addressBar) get(prop uintptr) (v variant, ok bool) {
	r := com(a.element, 10, prop, uintptr(unsafe.Pointer(&v))) // GetCurrentPropertyValue
	return v, r == 0
}

func (a *addressBar) find(program string) {
	var root uintptr
	if com(a.auto, 6, a.window, uintptr(unsafe.Pointer(&root))) != 0 || root == 0 { // ElementFromHandle
		return
	}
	defer release(root)
	var want variant
	prop := uintptr(propClass)
	switch program {
	case "firefox.exe":
		prop, want = propAutomation, variant{kind: 8, val: bstr("urlbar-input")}
	case "vivaldi.exe", "opera.exe": // their own kind of page: the first text field
		prop, want = propControlType, variant{kind: 3, val: 50004}
	default:
		want = variant{kind: 8, val: bstr("OmniboxViewViews")}
	}
	if want.kind == 8 {
		defer call(oleaut32.NewProc("SysFreeString"), want.val)
	}
	var cond uintptr
	if com(a.auto, 23, prop, uintptr(unsafe.Pointer(&want)), uintptr(unsafe.Pointer(&cond))) != 0 || cond == 0 { // CreatePropertyCondition
		return
	}
	defer release(cond)
	com(root, 5, descendants, cond, uintptr(unsafe.Pointer(&a.element))) // FindFirst
}
