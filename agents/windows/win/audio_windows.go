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

// com calls a method of a COM object by its place in the table. See call for the pragma.
//
//go:uintptrescapes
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

// speakers runs f with one of the interfaces of the default speakers.
func speakers(iface string, f func(uintptr)) {
	devices := create("{BCDE0395-E52F-467C-8E3D-C4579291692E}", "{A95664D2-9614-4F35-A746-DE8DB63617E6}")
	if devices == 0 {
		return
	}
	defer release(devices)
	var device, out uintptr
	if com(devices, 4, 0, 1, uintptr(unsafe.Pointer(&device))) != 0 || device == 0 { // GetDefaultAudioEndpoint
		return
	}
	defer release(device)
	if com(device, 3, uintptr(unsafe.Pointer(guid(iface))), 23, 0, uintptr(unsafe.Pointer(&out))) != 0 || out == 0 { // Activate
		return
	}
	defer release(out)
	f(out)
}

// unmute turns the sound of the computer on.
func unmute() {
	speakers("{5CDF2C82-841E-4546-9722-0CF74078229A}", func(v uintptr) { com(v, 14, 0, 0) }) // IAudioEndpointVolume.SetMute
}

// hush silences every program but our own pages, or gives them their sound back. It remembers
// whom it silenced, and can be called again for programs that started since.
func hush(on bool, silenced map[uint32]bool) {
	as := func(obj uintptr, iface string) (out uintptr) {
		com(obj, 0, uintptr(unsafe.Pointer(guid(iface))), uintptr(unsafe.Pointer(&out))) // QueryInterface
		return out
	}
	speakers("{77AA99A0-1BD6-484F-8BC7-2C654C9A9B6F}", func(manager uintptr) { // IAudioSessionManager2
		var list uintptr
		if com(manager, 5, uintptr(unsafe.Pointer(&list))) != 0 || list == 0 { // GetSessionEnumerator
			return
		}
		defer release(list)
		var n int32
		com(list, 3, uintptr(unsafe.Pointer(&n))) // GetCount
		for i := range uintptr(max(n, 0)) {
			var session uintptr
			if com(list, 4, i, uintptr(unsafe.Pointer(&session))) != 0 || session == 0 { // GetSession
				continue
			}
			who, volume := as(session, "{BFB7FF88-7239-4FC9-8FA2-07C950BE9C6D}"), as(session, "{87CE5498-68D6-44E5-9215-6DA47EF883D8}") // IAudioSessionControl2, ISimpleAudioVolume
			if who != 0 && volume != 0 {
				var pid uint32
				com(who, 14, uintptr(unsafe.Pointer(&pid))) // GetProcessId
				var off int32
				com(volume, 6, uintptr(unsafe.Pointer(&off))) // GetMute
				switch {
				case on && off == 0 && !ours(pid):
					com(volume, 5, 1, 0) // SetMute
					silenced[pid] = true
				case !on && silenced[pid]:
					com(volume, 5, 0, 0)
				}
			}
			release(who)
			release(volume)
			release(session)
		}
	})
	if !on {
		clear(silenced)
	}
}

// ours reports whether a process is this program or the web view it started.
func ours(pid uint32) bool {
	if pid == windows.GetCurrentProcessId() {
		return true
	}
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(p)
	file, err := processPath(p)
	return err == nil && base(file) == "msedgewebview2.exe"
}

// ring plays a loud chime over and over, or stops it. A muted computer rings too.
func ring(on bool) {
	play := winmm.NewProc("PlaySoundW")
	if !on {
		call(play, 0, 0, 0)
		return
	}
	unmute()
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
