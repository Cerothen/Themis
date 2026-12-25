package win

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/Cerothen/themis/agents/windows/core"
)

// ears hold what the computer's speakers got, for a live view. Windows calls this loopback: it
// records what is played, and no microphone. A speaker without sound to play gives nothing.
type ears struct {
	mu    sync.Mutex
	open  bool
	heard []byte
	err   error
	asked time.Time
}

const (
	earsIdle = 3 * time.Second    // without a question for so long, listening ends
	earsKeep = 2 * core.SoundRate // bytes: the last second
)

// take returns what was played since it was last asked, and starts listening when need be.
func (e *ears) take() ([]byte, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.asked = time.Now()
	if !e.open {
		e.open, e.heard, e.err = true, nil, nil
		go e.listen()
	}
	b, err := e.heard, e.err
	e.heard = nil
	return b, err
}

func (e *ears) put(b []byte) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.heard, e.err = append(e.heard, b...), nil
	if over := len(e.heard) - earsKeep; over > 0 {
		e.heard = e.heard[over:]
	}
}

// wanted also ends listening, so that the next question can't fall in between.
func (e *ears) wanted() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.open = time.Since(e.asked) < earsIdle
	return e.open
}

func (e *ears) listen() {
	runtime.LockOSThread() // never unlocked: the thread ends with its COM apartment
	call(ole32.NewProc("CoInitializeEx"), 0, 0)
	defer call(ole32.NewProc("CoUninitialize"))
	for e.wanted() {
		err := errors.New("no speakers")
		speakers("{1CB9AD4C-DBFA-4C32-B178-C2F568A703B2}", func(client uintptr) { err = e.record(client) }) // IAudioClient
		if err != nil {
			e.mu.Lock()
			e.err = err
			e.mu.Unlock()
			time.Sleep(time.Second)
		}
	}
}

// waveFormat is WAVEFORMATEX.
type waveFormat struct {
	tag, channels      uint16
	rate, bytes        uint32
	block, bits, extra uint16
}

// record listens until nobody asks any more, or other speakers became the default.
func (e *ears) record(client uintptr) error {
	const (
		loopback, convert, quality = 0x20000, 0x80000000, 0x8000000
		room                       = 10_000_000 // a second, in 100 ns
		silent                     = 2
	)
	f := waveFormat{tag: 1, channels: 1, rate: core.SoundRate, bytes: 2 * core.SoundRate, block: 2, bits: 16}
	if r := com(client, 3, 0, loopback|convert|quality, room, 0, uintptr(unsafe.Pointer(&f)), 0); r != 0 { // Initialize
		return fmt.Errorf("the speakers can't be listened to (%#x)", uint32(r))
	}
	var capture uintptr
	if r := com(client, 14, uintptr(unsafe.Pointer(guid("{C8ADBD64-E71E-48A0-A4DE-185C395CD317}"))), uintptr(unsafe.Pointer(&capture))); r != 0 || capture == 0 { // GetService: IAudioCaptureClient
		return fmt.Errorf("the speakers' sound can't be read (%#x)", uint32(r))
	}
	defer release(capture)
	if r := com(client, 10); r != 0 { // Start
		return fmt.Errorf("listening didn't start (%#x)", uint32(r))
	}
	defer com(client, 11) // Stop
	mine, looked := defaultSpeakers(), time.Now()
	for e.wanted() {
		for {
			var data *byte
			var frames, flags uint32
			r := uint32(com(capture, 3, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&frames)), uintptr(unsafe.Pointer(&flags)), 0, 0)) // GetBuffer
			if int32(r) < 0 {
				return fmt.Errorf("listening ended (%#x)", r) // such as headphones that were unplugged
			}
			if r != 0 || frames == 0 {
				break
			}
			if flags&silent != 0 || data == nil {
				e.put(make([]byte, 2*frames))
			} else {
				e.put(unsafe.Slice(data, 2*frames))
			}
			com(capture, 4, uintptr(frames)) // ReleaseBuffer
		}
		time.Sleep(20 * time.Millisecond)
		if time.Since(looked) > 2*time.Second {
			if looked = time.Now(); defaultSpeakers() != mine {
				return nil
			}
		}
	}
	return nil
}

// defaultSpeakers is the id of the speakers that programs play to.
func defaultSpeakers() string {
	devices := create("{BCDE0395-E52F-467C-8E3D-C4579291692E}", "{A95664D2-9614-4F35-A746-DE8DB63617E6}")
	if devices == 0 {
		return ""
	}
	defer release(devices)
	var device uintptr
	if com(devices, 4, 0, 1, uintptr(unsafe.Pointer(&device))) != 0 || device == 0 { // GetDefaultAudioEndpoint
		return ""
	}
	defer release(device)
	var id *uint16
	if com(device, 5, uintptr(unsafe.Pointer(&id))) != 0 || id == nil { // GetId
		return ""
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(id))
	return windows.UTF16PtrToString(id)
}
