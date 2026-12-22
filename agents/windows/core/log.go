package core

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"sync"
)

// LogBuffer is the agent's log: to a file or the console, and in debug builds also kept in memory
// for the Logs tab of the web app.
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
	level := slog.LevelInfo
	if Debug {
		level = slog.LevelDebug
	}
	l.Handler = slog.NewTextHandler(l, &slog.HandlerOptions{Level: level})
	return l
}

func (l *LogBuffer) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if Debug {
		for _, s := range strings.Split(string(bytes.TrimRight(b, "\n")), "\n") {
			l.lines = append(l.lines, s)
		}
		if n := len(l.lines) - keepLines; n > 0 {
			l.lines, l.first = append([]string{}, l.lines[n:]...), l.first+n
		}
	}
	return l.out.Write(b)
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
