package win

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/Cerothen/themis/agents/windows/rules"
)

// limiter turns the computer down as soon as it is louder than the rules allow. Windows has no
// upper limit a program could set.
type limiter struct {
	mu    sync.Mutex
	most  *rules.Volume
	alarm bool // the computer rings, so that somebody finds it
	worn  bool // what plays are headphones; known while there is a limit
}

func (l *limiter) limit(v *rules.Volume) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.most = v
}

func (l *limiter) loud(on bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.alarm = on
}

func (l *limiter) ears() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.worn
}

// set makes it this loud once, in percent, within the limit.
func (l *limiter) set(percent int) (string, error) {
	l.mu.Lock()
	most := l.most
	l.mu.Unlock()
	said := ""
	output(func(device, volume uintptr) {
		worn, name := isWorn(device), "speakers"
		if worn {
			name = "headphones"
		}
		want := float32(percent) / 100
		if most != nil {
			want = min(want, most.Highest(worn))
		}
		setLoudness(volume, want)
		if want > 0 {
			com(volume, 14, 0, 0) // SetMute
		}
		said = fmt.Sprintf("Volume at %.0f %% on %s", loudness(volume)*100, name)
	})
	if said == "" {
		return "", errors.New("this computer has nothing to play sound on")
	}
	return said, nil
}

func isWorn(device uintptr) bool {
	return headphones(property(device, formFactor).n, property(device, enumerator).s)
}

// run looks a few times a second, which also notices another output.
func (l *limiter) run() {
	runtime.LockOSThread()
	call(ole32.NewProc("CoInitializeEx"), 0, 0)
	before := float32(-1) // how loud it was when it began to ring
	for ; ; time.Sleep(200 * time.Millisecond) {
		l.mu.Lock()
		most, alarm := l.most, l.alarm
		l.mu.Unlock()
		if most == nil && !alarm && before < 0 {
			continue
		}
		output(func(device, volume uintptr) {
			worn := isWorn(device)
			l.mu.Lock()
			l.worn = worn
			l.mu.Unlock()
			now := loudness(volume)
			switch {
			case alarm && !worn: // never into somebody's ears
				if before < 0 {
					before = now
				}
				if now < 1 {
					setLoudness(volume, 1)
				}
				return
			case !alarm && before >= 0:
				if !worn {
					setLoudness(volume, before)
					now = before
				}
				before = -1
			}
			if most != nil && now > most.Highest(worn)+0.004 { // less than half of the steps Windows shows
				setLoudness(volume, most.Highest(worn))
			}
		})
	}
}

// output runs f with the output that programs play to and its IAudioEndpointVolume.
func output(f func(device, volume uintptr)) {
	devices := create("{BCDE0395-E52F-467C-8E3D-C4579291692E}", "{A95664D2-9614-4F35-A746-DE8DB63617E6}")
	if devices == 0 {
		return
	}
	defer release(devices)
	var device, volume uintptr
	if com(devices, 4, 0, 1, uintptr(unsafe.Pointer(&device))) != 0 || device == 0 { // GetDefaultAudioEndpoint
		return
	}
	defer release(device)
	if com(device, 3, uintptr(unsafe.Pointer(guid("{5CDF2C82-841E-4546-9722-0CF74078229A}"))), 23, 0, uintptr(unsafe.Pointer(&volume))) != 0 || volume == 0 { // Activate
		return
	}
	defer release(volume)
	f(device, volume)
}

func loudness(volume uintptr) float32 {
	var v float32
	com(volume, 9, uintptr(unsafe.Pointer(&v))) // GetMasterVolumeLevelScalar
	return v
}

func setLoudness(volume uintptr, v float32) {
	com(volume, 7, uintptr(math.Float32bits(v)), 0) // SetMasterVolumeLevelScalar
}

type propertyKey struct {
	set windows.GUID
	id  uint32
}

var (
	formFactor = &propertyKey{*guid("{1DA5D803-D492-4EDD-8C23-E0C0FFEE7F0E}"), 0}
	enumerator = &propertyKey{*guid("{A45C254E-DF1C-4EFD-8020-67D146A850E0}"), 24} // the bus, such as USB
)

// value is a copy of what a PROPVARIANT held.
type value struct {
	n uint32
	s string
}

// property reads what Windows knows about an output.
func property(device uintptr, key *propertyKey) (out value) {
	var store uintptr
	if com(device, 4, 0, uintptr(unsafe.Pointer(&store))) != 0 || store == 0 { // OpenPropertyStore
		return out
	}
	defer release(store)
	var v struct {
		kind uint16
		_    [6]byte
		data uintptr
		_    uintptr
	}
	if com(store, 5, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&v))) != 0 { // GetValue
		return out
	}
	defer call(ole32.NewProc("PropVariantClear"), uintptr(unsafe.Pointer(&v)))
	const number, text = 19, 31 // VT_UI4, VT_LPWSTR
	switch v.kind {
	case number:
		out.n = uint32(v.data)
	case text:
		if v.data != 0 {
			out.s = windows.UTF16PtrToString((*uint16)(unsafe.Pointer(v.data))) //nolint:govet // a string Windows gave us
		}
	}
	return out
}
