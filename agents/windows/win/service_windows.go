package win

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"

	"golang.org/x/sys/windows/svc"

	"github.com/Cerothen/themis/agents/windows/core"
)

// The door is where the Start menu entry asks the service to show the pages.
const door = `\\.\pipe\` + serviceName + `-open`

// StateDir is where the service keeps everything it knows.
func StateDir() string { return filepath.Join(os.Getenv("ProgramData"), Product) }

// Service runs until Windows stops it. An error code makes Windows start it again.
func Service() error { return svc.Run(serviceName, service{}) }

type service struct{}

func (service) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	dir := StateDir()
	log := core.NewLog(logFile(dir))
	self, err := os.Executable()
	if err != nil {
		return true, 2
	}
	l := newLogger(log)
	h := newHost(dir, self, l)
	code := make(chan uint32, 1)
	h.exit = func(n int) {
		select {
		case code <- uint32(n):
		default:
		}
	}
	if h.settleUpdate() {
		return true, 1
	}
	ctx, cancel := context.WithCancel(context.Background())
	a := core.New(dir, h, log)
	h.url, h.blocked, h.filterErr = a.URL, a.Blocked, a.FilterError
	if err := a.Pages(ctx); err != nil {
		l.Error("could not serve the pages", "err", err)
		cancel()
		return true, 3
	}
	setup := filepath.Join(dir, setupFile)
	if b, err := os.ReadFile(setup); err == nil {
		if a.Enrolled() {
			l.Info("connected already; the installer's settings aren't needed") // its code may be used up
		} else if s, err := core.ParseSettings(b); err != nil {
			l.Error("the settings of the installer are no good", "err", err)
		} else if err := a.Use(*s); err != nil {
			l.Error("could not use the settings of the installer", "err", err)
		}
		_ = os.Remove(setup)
	}
	var all sync.WaitGroup
	for _, f := range []func(){
		func() { a.Run(ctx) },
		func() { h.watch(ctx.Done()) },
		func() { h.keepRadios(ctx.Done()) },
		func() { time.Sleep(time.Second); h.web.run(ctx.Done(), a.FilterError) }, // the filter needs a moment
		func() { h.answerDoor(ctx) },
	} {
		all.Add(1)
		go func() { defer all.Done(); f() }()
	}
	const accepts = svc.AcceptStop | svc.AcceptShutdown | svc.AcceptSessionChange
	status <- svc.Status{State: svc.Running, Accepts: accepts}
	result, off := uint32(0), false
loop:
	for {
		select {
		case result = <-code:
			break loop
		case r := <-requests:
			switch r.Cmd {
			case svc.Interrogate:
				status <- r.CurrentStatus
			case svc.Stop:
				break loop
			case svc.Shutdown: // there is little time, and the service is there again at the next start
				off = true
				break loop
			case svc.SessionChange:
				h.web.hurry()
			}
		}
	}
	status <- svc.Status{State: svc.StopPending, WaitHint: 30000}
	cancel()
	finished := make(chan struct{})
	go func() { all.Wait(); close(finished) }()
	select {
	case <-finished:
	case <-time.After(15 * time.Second):
	}
	if result == 0 && !off { // after an error it is back in a second
		h.web.release()
	}
	h.detach()
	if result != 0 {
		os.Exit(int(result)) // Windows restarts a service that ends without a word in any case
	}
	return false, 0
}

func logFile(dir string) io.Writer {
	name := filepath.Join(dir, "agent.log")
	if st, err := os.Stat(name); err == nil && st.Size() > 5<<20 {
		_ = os.Remove(name + ".1")
		_ = os.Rename(name, name+".1")
	}
	f, err := os.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return io.Discard
	}
	_ = debug.SetCrashOutput(f, debug.CrashOptions{}) // nobody sees what a service prints when it breaks
	return f
}

func (h *host) answerDoor(ctx context.Context) {
	l, err := listenPipe(door, "D:P(A;;GA;;;SY)(A;;GRGW;;;AU)")
	if err != nil {
		h.log.Warn("the Start menu entry won't work", "err", err)
		return
	}
	stop := context.AfterFunc(ctx, func() { _ = l.Close() })
	defer stop()
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		answer := "shown"
		if err := h.Open(h.Seat(), "home"); err != nil {
			h.log.Info("could not show the pages", "err", err)
			answer = err.Error()
		}
		go func() {
			_ = c.SetDeadline(time.Now().Add(5 * time.Second))
			_, _ = c.Write([]byte(answer))
			_ = c.Close()
		}()
	}
}

// Knock asks the service to show the pages, and waits for a service that is just starting.
func Knock(wait time.Duration) error {
	until := time.Now().Add(wait)
	for {
		c, err := dialPipe(door, 2*time.Second)
		if err == nil {
			_ = c.SetDeadline(time.Now().Add(20 * time.Second))
			var b []byte
			b, err = io.ReadAll(c)
			_ = c.Close()
			if string(b) == "shown" {
				return nil
			}
			if len(b) > 0 {
				err = errors.New(string(b))
			} else if err == nil {
				err = io.ErrUnexpectedEOF
			}
		}
		if time.Now().After(until) {
			return err
		}
		time.Sleep(300 * time.Millisecond)
	}
}
