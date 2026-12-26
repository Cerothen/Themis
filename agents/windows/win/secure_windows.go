package win

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"github.com/google/uuid"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/Cerothen/themis/agents/windows/core"
)

// Windows shows some things on a desktop of its own that no program of an account can see or type
// into: what Control, Alt and Delete opens, and the question before a program gets more rights.
// While a parent looks at such a screen, a second helper stands on that desktop. It runs as the
// system, knows nothing but pictures and input, and ends when it wasn't needed for a while.

// errSecure is what the helper of an account answers while such a screen is shown.
var errSecure = errors.New("a protected screen of Windows is shown")

const secureIdle = time.Minute

type secured struct {
	process windows.Handle
	wire    *wire
	idle    *time.Timer
}

// onSecure reports whether this program is kept away from the desktop that is shown.
func onSecure() bool {
	d := u32("OpenInputDesktop", 0, 0, 0x1) // to read objects
	if d == 0 {
		return true
	}
	defer u32("CloseDesktop", d)
	var name [64]uint16
	u32("GetUserObjectInformationW", d, 2, uintptr(unsafe.Pointer(&name)), unsafe.Sizeof(name), 0)
	return strings.EqualFold(windows.UTF16ToString(name[:]), "Winlogon")
}

// Secure is the helper on the protected desktop.
func Secure(pipe string) error {
	conn, err := dialPipe(pipe, 10*time.Second)
	if err != nil {
		return err
	}
	newWire(conn, func(kind string, data json.RawMessage) (any, error) {
		switch kind {
		case "shot":
			var p core.Picture
			if err := json.Unmarshal(data, &p); err != nil {
				return nil, err
			}
			return screenshot(p)
		case "view":
			var p core.Picture
			if err := json.Unmarshal(data, &p); err != nil {
				return nil, err
			}
			return view(p)
		case "input":
			var i input
			if err := json.Unmarshal(data, &i); err != nil {
				return nil, err
			}
			i.play()
		}
		return nil, nil
	}).listen()
	return nil
}

// see asks the helper of a seat, and the one on the protected desktop when that is what is shown.
func (h *host) see(s core.Seat, kind string, data, out any) error {
	err := h.ask(s, kind, data, out)
	if err == nil || err.Error() != errSecure.Error() {
		return err
	}
	w, err := h.secureWire(s.Session)
	if err != nil {
		return err
	}
	return w.ask(kind, data, out, 10*time.Second)
}

func (h *host) secureWire(session uint32) (*wire, error) {
	h.secureMu.Lock()
	defer h.secureMu.Unlock()
	if x := h.secured[session]; x != nil {
		select {
		case <-x.wire.gone:
			h.endSecure(session)
		default:
			x.idle.Reset(secureIdle)
			return x.wire, nil
		}
	}
	var id [16]byte = uuid.New()
	pipe := fmt.Sprintf(`\\.\pipe\themis-%x`, id)
	l, err := listenPipe(pipe, "D:P(A;;GA;;;SY)")
	if err != nil {
		return nil, err
	}
	defer l.Close()
	process, pid, err := h.startSecure(session, "secure "+pipe)
	if err != nil {
		return nil, fmt.Errorf("the protected screen: %w", err)
	}
	t := time.AfterFunc(10*time.Second, func() { _ = l.Close() })
	defer t.Stop()
	c, err := l.Accept()
	if err == nil {
		var caller uint32
		if caller, err = callerOf(c, pid); err == nil && caller != pid {
			err = errors.New("another program called")
		}
		if err != nil {
			_ = c.Close()
		}
	}
	if err != nil {
		_ = windows.TerminateProcess(process, 0)
		_ = windows.CloseHandle(process)
		return nil, fmt.Errorf("the protected screen: %w", err)
	}
	x := &secured{process: process, wire: newWire(c, func(string, json.RawMessage) (any, error) { return nil, nil })}
	go x.wire.listen()
	x.idle = time.AfterFunc(secureIdle, func() {
		h.secureMu.Lock()
		defer h.secureMu.Unlock()
		if h.secured[session] == x {
			h.endSecure(session)
		}
	})
	if h.secured == nil {
		h.secured = map[uint32]*secured{}
	}
	h.secured[session] = x
	return x.wire, nil
}

func (h *host) endSecure(session uint32) {
	x := h.secured[session]
	delete(h.secured, session)
	x.idle.Stop()
	x.wire.close()
	_ = windows.TerminateProcess(x.process, 0)
	_ = windows.CloseHandle(x.process)
}

// startSecure runs this program as the system itself on the protected desktop of a session.
func (h *host) startSecure(session uint32, args string) (windows.Handle, uint32, error) {
	var own, t windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ALL_ACCESS, &own); err != nil {
		return 0, 0, err
	}
	defer own.Close()
	if err := windows.DuplicateTokenEx(own, windows.TOKEN_ALL_ACCESS, nil, windows.SecurityIdentification, windows.TokenPrimary, &t); err != nil {
		return 0, 0, err
	}
	defer t.Close()
	if err := windows.SetTokenInformation(t, windows.TokenSessionId, (*byte)(unsafe.Pointer(&session)), uint32(unsafe.Sizeof(session))); err != nil {
		return 0, 0, err
	}
	si := &windows.StartupInfo{Desktop: ptr(`winsta0\winlogon`)}
	si.Cb = uint32(unsafe.Sizeof(*si))
	var pi windows.ProcessInformation
	if err := windows.CreateProcessAsUser(t, ptr(h.self), ptr(`"`+h.self+`" `+args), nil, nil, false, windows.CREATE_NEW_PROCESS_GROUP|windows.CREATE_NO_WINDOW, nil, ptr(filepath.Dir(h.self)), si, &pi); err != nil {
		return 0, 0, err
	}
	_ = windows.CloseHandle(pi.Thread)
	return pi.Process, pi.ProcessId, nil
}

// sendAttention is Control, Alt and Delete. Windows accepts it from a service only while a setting
// allows that, so it is allowed for this moment and then as it was before.
func sendAttention() error {
	sas := windows.NewLazySystemDLL("sas.dll").NewProc("SendSAS")
	if err := sas.Find(); err != nil {
		return err
	}
	const name = "SoftwareSASGeneration"
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	was, _, missing := k.GetIntegerValue(name)
	if missing != nil || was&1 == 0 {
		if err := k.SetDWordValue(name, uint32(was)|1); err != nil {
			return err
		}
		defer func() {
			time.Sleep(500 * time.Millisecond)
			if missing != nil {
				_ = k.DeleteValue(name)
			} else {
				_ = k.SetDWordValue(name, uint32(was))
			}
		}()
	}
	_, _, _ = sas.Call(0) // not as a user: this is a service
	return nil
}
