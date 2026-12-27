package core

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every build keeps the details, also over a restart, and the file never grows past its size.
func TestLogFile(t *testing.T) {
	name := filepath.Join(t.TempDir(), "agent.log")
	l, f := OpenLog(name, 4000)
	for range 60 {
		slog.New(l).Debug("a detail that is worth a line")
	}
	slog.New(l).Info("the last one")
	_ = f.Close()
	for _, n := range []string{name, name + ".1"} {
		if st, err := os.Stat(n); err != nil || st.Size() == 0 || st.Size() > 4000 {
			t.Fatalf("%s: %v %v", n, st, err)
		}
	}
	l, f = OpenLog(name, 4000)
	defer f.Close()
	lines, next := l.from(0)
	if len(lines) < 40 || next != len(lines) || !strings.Contains(lines[0], "level=DEBUG") || !strings.Contains(lines[len(lines)-1], "the last one") {
		t.Fatalf("%d lines, next %d: %q", len(lines), next, lines)
	}
}
