package devlog

import (
	"strings"
	"testing"
	"time"
)

func TestLogs(t *testing.T) {
	var l Logs
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if l.Put("a", []string{"early"}, true, now) {
		t.Fatal("nobody is looking, the device must stop")
	}
	p := l.View("a", 0, 0, now)
	if len(p.Lines) != 1 || p.Next != 1 || !p.Receiving {
		t.Fatalf("first page: %+v", p)
	}
	if !l.Put("a", []string{"two", "three"}, false, now) {
		t.Fatal("someone is looking")
	}
	q := l.View("a", p.Epoch, p.Next, now)
	if strings.Join(q.Lines, ",") != "two,three" {
		t.Fatalf("only newer lines: %+v", q)
	}
	// The device starts over: the old position no longer counts.
	l.Put("a", []string{"again"}, true, now)
	if r := l.View("a", q.Epoch, q.Next, now); r.Epoch == q.Epoch || len(r.Lines) != 1 {
		t.Fatalf("after a restart: %+v", r)
	}
	if l.Put("a", nil, false, now.Add(Idle+time.Second)) {
		t.Fatal("the viewer left")
	}
}

func TestLogsAreCapped(t *testing.T) {
	var l Logs
	now := time.Now()
	line := strings.Repeat("x", 1<<20)
	for range 6 {
		l.Put("a", []string{line}, false, now)
	}
	p := l.View("a", 0, 0, now)
	if len(p.Lines) != 3 || p.Next != 6 {
		t.Fatalf("kept %d lines, next %d", len(p.Lines), p.Next)
	}
	l.Forget("a")
	if p := l.View("a", 0, 0, now); len(p.Lines) != 0 || p.At != nil || p.Receiving {
		t.Fatalf("forgotten: %+v", p)
	}
	l.View("b", 0, 0, now.Add(2*keep))
	if len(l.logs) != 1 {
		t.Fatal("old logs are kept")
	}
}
