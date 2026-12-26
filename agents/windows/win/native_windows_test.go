package win

import (
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// deeper uses up some of a goroutine's stack, so that it has to grow, which moves it, at another place.
//
//go:noinline
func deeper(n int, f func() bool) bool {
	var pad [64]byte
	if n == 0 {
		return f()
	}
	ok := deeper(n-1, f)
	runtime.KeepAlive(&pad)
	return ok
}

// What Windows writes has to arrive also when the stack moves during the call.
func TestCallOnMovingStack(t *testing.T) {
	session := uint32(0)
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session); err != nil {
		t.Fatal(err)
	}
	for name, f := range map[string]func() bool{
		"who is signed in": func() bool { return len(sessionInfo(session, 5)) > 2 },
		"idle":             func() bool { return sinceInput() != 0 },
		"class name":       func() bool { return windowClass(uintptr(windows.GetDesktopWindow())) != "" },
	} {
		lost := 0
		const tries = 400
		for i := range tries {
			got := make(chan bool)
			go func() { got <- deeper(i%200, f) }()
			if !<-got {
				lost++
			}
		}
		t.Logf("%s: lost %d of %d", name, lost, tries)
		if lost > 0 {
			t.Errorf("%s: %d of %d answers were lost", name, lost, tries)
		}
	}
}

func sinceInput() uint32 {
	i := struct{ size, at uint32 }{size: 8}
	if u32("GetLastInputInfo", uintptr(unsafe.Pointer(&i))) == 0 {
		return 0
	}
	return i.at
}
