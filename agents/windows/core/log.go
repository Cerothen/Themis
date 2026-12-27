package core

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
)

// LogBuffer is the agent's log: written to a file or the console, with its end kept in memory for
// the Logs tab of the web app. PINs, passwords and tokens never go into it.
type LogBuffer struct {
	slog.Handler
	mu    sync.Mutex
	out   io.Writer
	lines []string
	first int // number of lines[0] since the start
}

const keepLines = 5000

func NewLog(out io.Writer) *LogBuffer {
	l := &LogBuffer{out: out}
	l.Handler = slog.NewTextHandler(l, &slog.HandlerOptions{Level: slog.LevelDebug})
	return l
}

// OpenLog is a log in a file, together with what the file held from earlier runs. At most bytes the
// file starts again; the full one stays beside it as ".1". Where it can't be written the log is only
// in memory and the file is nil.
func OpenLog(name string, most int64) (*LogBuffer, *os.File) {
	f, err := os.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return NewLog(io.Discard), nil
	}
	out := &logFile{File: f, name: name, most: most}
	l := NewLog(out)
	for _, n := range []string{name + ".1", name} {
		b, err := os.ReadFile(n)
		if err != nil {
			continue
		}
		l.keep(b)
		out.size = int64(len(b))
	}
	return l, f
}

type logFile struct {
	*os.File
	name       string
	size, most int64
}

func (f *logFile) Write(b []byte) (int, error) {
	if f.size+int64(len(b)) > f.most {
		// Emptied instead of renamed: Windows renames no open file, and crashes are written to it too.
		if old, err := os.ReadFile(f.name); err == nil {
			_ = os.WriteFile(f.name+".1", old, 0o600)
		}
		if os.Truncate(f.name, 0) == nil {
			f.size = 0
		}
	}
	n, err := f.File.Write(b)
	f.size += int64(n)
	return n, err
}

func (l *LogBuffer) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.keep(b)
	return l.out.Write(b)
}

// Close lets go of the file; later lines are only in memory.
func (l *LogBuffer) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if c, ok := l.out.(io.Closer); ok {
		_ = c.Close()
	}
	l.out = io.Discard
}

func (l *LogBuffer) keep(b []byte) {
	if b = bytes.TrimRight(b, "\n"); len(b) == 0 {
		return
	}
	l.lines = append(l.lines, strings.Split(string(b), "\n")...)
	if n := len(l.lines) - keepLines; n > 0 {
		l.lines, l.first = append([]string{}, l.lines[n:]...), l.first+n
	}
}

// from returns the lines since number n, and the number of the next one.
func (l *LogBuffer) from(n int) ([]string, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	n = max(n, l.first)
	return append([]string{}, l.lines[n-l.first:]...), l.first + len(l.lines)
}

func (l *LogBuffer) Enabled(ctx context.Context, at slog.Level) bool {
	return l.Handler.Enabled(ctx, at)
}
