//go:build !wine

package win

import (
	"errors"
	"net"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

func listenPipe(name, access string) (net.Listener, error) {
	return winio.ListenPipe(name, &winio.PipeConfig{SecurityDescriptor: access, InputBufferSize: 64 << 10, OutputBufferSize: 64 << 10})
}

func dialPipe(name string, limit time.Duration) (net.Conn, error) {
	return winio.DialPipe(name, &limit)
}

// callerOf is the process at the other end.
func callerOf(c net.Conn, _ uint32) (pid uint32, err error) {
	f, ok := c.(interface{ Fd() uintptr })
	if !ok {
		return 0, errors.New("not a pipe")
	}
	return pid, windows.GetNamedPipeClientProcessId(windows.Handle(f.Fd()), &pid)
}

func startHelper(h *host, session uint32, sid, args string) (windows.Handle, uint32, error) {
	return h.startIn(session, sid, args)
}
