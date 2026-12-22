package win

import (
	"bytes"
	"encoding/binary"
	"math"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// com calls a method of a COM object by its place in the table.
func com(obj uintptr, method int, args ...uintptr) uintptr {
	table := *(*uintptr)(unsafe.Pointer(obj)) //nolint:govet // a pointer Windows gave us
	f := *(*uintptr)(unsafe.Pointer(table + uintptr(method)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(f, append([]uintptr{obj}, args...)...)
	return r
}

func release(obj uintptr) {
	if obj != 0 {
		com(obj, 2)
	}
}

func guid(s string) *windows.GUID {
	g, _ := windows.GUIDFromString(s)
	return &g
}

func create(class, iface string) uintptr {
	var out uintptr
	const inprocServer = 1
	if r := call(ole32.NewProc("CoCreateInstance"), uintptr(unsafe.Pointer(guid(class))), 0, inprocServer, uintptr(unsafe.Pointer(guid(iface))), uintptr(unsafe.Pointer(&out))); int32(r) < 0 {
		return 0
	}
	return out
}

// speakers runs f with the volume control (IAudioEndpointVolume) of the default speakers.
func speakers(f func(volume uintptr)) {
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
	f(volume)
}

// mute turns the sound off or on, and tells whether it was off.
func mute(on bool) (was bool) {
	speakers(func(v uintptr) {
		var m int32
		com(v, 15, uintptr(unsafe.Pointer(&m))) // GetMute
		was = m != 0
		if was != on {
			com(v, 14, boolArg(on), 0) // SetMute
		}
	})
	return was
}

// ring plays a loud chime over and over, or stops it. A muted computer rings too.
func ring(on bool) {
	play := winmm.NewProc("PlaySoundW")
	if !on {
		call(play, 0, 0, 0)
		return
	}
	mute(false)
	const async, memory, loop = 1, 4, 8
	call(play, uintptr(unsafe.Pointer(&chime()[0])), 0, async|memory|loop)
}

// chime is a sound file: two notes and a pause. Windows reads it while it plays, so it stays.
var chime = sync.OnceValue(func() []byte {
	const rate = 22050
	var pcm bytes.Buffer
	for i := range rate * 3 / 2 {
		t := float64(i) / rate
		v := 0.0
		for n, freq := range []float64{880, 1318.5} {
			if at := t - float64(n)*0.25; at >= 0 && at < 0.8 {
				v += math.Sin(2*math.Pi*freq*at) * math.Exp(-4*at) * 0.45
			}
		}
		_ = binary.Write(&pcm, binary.LittleEndian, int16(v*32767))
	}
	var b bytes.Buffer
	put := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	put(uint32(36 + pcm.Len()))
	b.WriteString("WAVEfmt ")
	put([]uint32{16, 1<<16 | 1, rate, rate * 2, 16<<16 | 2})
	b.WriteString("data")
	put(uint32(pcm.Len()))
	b.Write(pcm.Bytes())
	return b.Bytes()
})
