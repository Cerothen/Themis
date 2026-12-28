package win

import (
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/Cerothen/themis/agents/windows/core"
	"github.com/Cerothen/themis/agents/windows/rules"
)

// TestBusy is no test: the others start it as a program that never rests.
func TestBusy(t *testing.T) {
	name := os.Getenv("THEMIS_BUSY")
	if name == "" {
		t.Skip("only for the other tests")
	}
	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for began := time.Now(); time.Since(began) < time.Minute; time.Sleep(5 * time.Millisecond) {
		_, _ = f.WriteString(".")
	}
}

type busy struct {
	pid  uint32
	file string
}

func startBusy(t *testing.T) busy {
	t.Helper()
	name := filepath.Join(t.TempDir(), "busy")
	c := exec.Command(os.Args[0], "-test.run=^TestBusy$")
	c.Env = append(os.Environ(), "THEMIS_BUSY="+name)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Process.Kill(); _ = c.Wait() })
	b := busy{uint32(c.Process.Pid), name}
	for until := time.Now().Add(20 * time.Second); !b.runs(); {
		if time.Now().After(until) {
			t.Fatal("the program doesn't work at all")
		}
	}
	return b
}

// runs reports whether the program works.
func (b busy) runs() bool {
	size := func() int64 {
		if st, err := os.Stat(b.file); err == nil {
			return st.Size()
		}
		return 0
	}
	was := size()
	time.Sleep(400 * time.Millisecond)
	return size() > was
}

func plan(shut bool) *core.Plan {
	return &core.Plan{Seat: core.Seat{Account: "sam"}, Shut: func(rules.App) bool { return shut }}
}

func TestSuspendAndWake(t *testing.T) {
	s := newSuspender(t.TempDir(), slog.New(slog.DiscardHandler))
	b := startBusy(t)
	x := still{user: "sam", born: born(b.pid)}
	if err := s.suspend(b.pid, x); err != nil {
		t.Fatal(err)
	}
	t.Logf("by a state change: %v", s.held[b.pid].change != 0)
	seen := map[uint32]*running{b.pid: {}}
	s.check(seen)
	if b.runs() {
		t.Fatal("it runs although it is suspended")
	}
	s.check(seen)
	if len(s.refused) > 0 || len(s.held) != 1 {
		t.Errorf("standing still was taken for running: %+v", s.refused)
	}
	if s.allow(plan(true)); b.runs() {
		t.Error("it was woken too early")
	}
	other := plan(false)
	other.Seat.Account = "parent"
	if s.allow(other); b.runs() {
		t.Error("another account's rules woke it")
	}
	if s.allow(plan(false)); !b.runs() {
		t.Error("it wasn't woken")
	}
	if len(s.held) > 0 || exists(s.file) {
		t.Error("something is left")
	}
}

// A service that breaks leaves programs suspended on Windows 10; the next one wakes them.
func TestRecover(t *testing.T) {
	dir := t.TempDir()
	s := newSuspender(dir, slog.New(slog.DiscardHandler))
	b := startBusy(t)
	p, err := windows.OpenProcess(windows.PROCESS_SUSPEND_RESUME, false, b.pid)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(p)
	s.held[b.pid] = &still{born: born(b.pid), times: 2}
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := suspendProcess(p); err != nil {
			t.Fatal(err)
		}
	}
	if b.runs() {
		t.Fatal("it runs although it is suspended")
	}
	newSuspender(dir, slog.New(slog.DiscardHandler)).recover()
	if !b.runs() || exists(s.file) {
		t.Error("it wasn't woken")
	}
}
