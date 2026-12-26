// Package terminal connects a parent's terminal in the web app with a shell on a device. Both
// sides call the server, which holds what was typed and shown in memory only.
package terminal

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Cerothen/themis/server/internal/ids"
)

const (
	// Idle ends a session that nobody looks at any more.
	Idle = time.Minute
	// StartWithin is how long a device may take to open the shell.
	StartWithin = 2 * time.Minute
	// Wait is how long a call waits for something new.
	Wait = 20 * time.Second
	// keep is how much of what was shown is held for a page that is loaded again.
	keep = 1 << 20
	// maxTyped bounds what waits for a device that doesn't read.
	maxTyped = 1 << 20
)

// ErrGone means there is no such session, or it is over.
var ErrGone = errors.New("the terminal is closed")

type session struct {
	device, user   string
	started        bool
	line           bool // the shell has no terminal of its own: no echo, whole lines
	ended          bool
	why            string
	rights         string // what an Android shell may do: app, adb or root
	out, in        []byte
	outFrom        int64 // position of out[0]
	inFrom         int64
	cols, rows     int
	opened, viewed time.Time
	heard          time.Time
	change         chan struct{} // closed and replaced at every change
}

func (s *session) tell() {
	close(s.change)
	s.change = make(chan struct{})
}

// Sessions is safe for concurrent use; the zero value is ready.
type Sessions struct {
	mu  sync.Mutex
	all map[string]*session
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

func (t *Sessions) now() time.Time {
	if t.Now != nil {
		return t.Now()
	}
	return time.Now()
}

// Open makes a session for a parent; the device joins it with Read or Show.
func (t *Sessions) Open(device, user string, cols, rows int) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.all == nil {
		t.all = map[string]*session{}
	}
	now := t.now()
	for id, s := range t.all { // the ones everybody left
		if now.Sub(s.viewed) > 10*time.Minute {
			delete(t.all, id)
		}
	}
	id := ids.New()
	t.all[id] = &session{device: device, user: user, cols: cols, rows: rows, opened: now, viewed: now, heard: now, change: make(chan struct{})}
	return id
}

// Device is the device a user's session is on.
func (t *Sessions) Device(id, user string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	s, err := t.find(id, "", user)
	if err != nil {
		return "", err
	}
	return s.device, nil
}

// Output is what the shell showed since a position.
type Output struct {
	Data    []byte `json:"data" doc:"Base64 of the bytes, for a terminal emulator"`
	Next    int64  `json:"next" doc:"Pass as after to get what follows"`
	Started bool   `json:"started" doc:"The device has opened the shell"`
	Line    bool   `json:"line" doc:"The shell takes whole lines and doesn't echo them; the terminal has to"`
	Rights  string `json:"rights,omitempty" doc:"Android: what the shell may do: app, adb or root"`
	Ended   bool   `json:"ended"`
	Why     string `json:"why,omitempty" doc:"Why it ended"`
}

func (t *Sessions) find(id, device, user string) (*session, error) {
	s := t.all[id]
	if s == nil || device != "" && s.device != device || user != "" && s.user != user {
		return nil, ErrGone
	}
	return s, nil
}

// wait runs ready under the lock until it reports true, the time is over or the caller leaves.
func (t *Sessions) wait(ctx context.Context, id, device, user string, ready func(*session) bool) error {
	limit := time.NewTimer(Wait)
	defer limit.Stop()
	for {
		t.mu.Lock()
		s, err := t.find(id, device, user)
		if err != nil {
			t.mu.Unlock()
			return err
		}
		done, change := ready(s), s.change
		t.mu.Unlock()
		if done {
			return nil
		}
		select {
		case <-change:
		case <-limit.C:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// View waits for output after a position. It keeps the session open.
func (t *Sessions) View(ctx context.Context, id, user string, after int64) (o Output, err error) {
	err = t.wait(ctx, id, "", user, func(s *session) bool {
		now := t.now()
		s.viewed = now
		if !s.started && now.Sub(s.opened) > StartWithin && !s.ended {
			s.ended, s.why = true, "no_answer"
		}
		if s.started && now.Sub(s.heard) > 3*Wait && !s.ended {
			s.ended, s.why = true, "lost"
		}
		at := min(max(after-s.outFrom, 0), int64(len(s.out)))
		o = Output{Data: append([]byte{}, s.out[at:]...), Next: s.outFrom + int64(len(s.out)), Started: s.started, Line: s.line, Rights: s.rights, Ended: s.ended, Why: s.why}
		return len(o.Data) > 0 || s.ended || s.started && after < 0
	})
	return o, err
}

// Type sends what a parent typed, and the size of the window when it changed.
func (t *Sessions) Type(id, user string, data []byte, cols, rows int) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	s, err := t.find(id, "", user)
	if err != nil || s.ended {
		return ErrGone
	}
	if len(s.in)+len(data) > maxTyped {
		return errors.New("the device doesn't keep up")
	}
	s.viewed = t.now()
	s.in = append(s.in, data...)
	if cols > 0 && rows > 0 {
		s.cols, s.rows = cols, rows
	}
	s.tell()
	return nil
}

// Input is what the device's shell gets.
type Input struct {
	Data  []byte `json:"data" doc:"Base64"`
	Next  int64  `json:"next"`
	Cols  int    `json:"cols"`
	Rows  int    `json:"rows"`
	Ended bool   `json:"ended" doc:"The parent left: end the shell"`
}

// Read waits for input after a position, which also says that everything before it arrived.
func (t *Sessions) Read(ctx context.Context, id, device string, after int64, cols, rows int) (in Input, err error) {
	err = t.wait(ctx, id, device, "", func(s *session) bool {
		s.heard = t.now()
		if d := min(max(after-s.inFrom, 0), int64(len(s.in))); d > 0 {
			s.in, s.inFrom = append([]byte{}, s.in[d:]...), s.inFrom+d
		}
		if s.heard.Sub(s.viewed) > Idle && !s.ended {
			s.ended, s.why = true, "left"
		}
		in = Input{Data: append([]byte{}, s.in...), Next: s.inFrom + int64(len(s.in)), Cols: s.cols, Rows: s.rows, Ended: s.ended}
		return len(in.Data) > 0 || s.ended || s.cols != cols || s.rows != rows
	})
	return in, err
}

// Show adds what the shell printed; end closes the session, with a reason when it wasn't the shell's own end.
func (t *Sessions) Show(id, device string, data []byte, line, end bool, why, rights string) (keepOn bool, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	s, err := t.find(id, device, "")
	if err != nil {
		return false, err
	}
	s.heard = t.now()
	s.started, s.line = true, line
	if rights != "" {
		s.rights = rights
	}
	s.out = append(s.out, data...)
	if d := len(s.out) - keep; d > 0 {
		s.out, s.outFrom = append([]byte{}, s.out[d:]...), s.outFrom+int64(d)
	}
	if end && !s.ended {
		s.ended, s.why = true, why
	}
	s.tell()
	return !s.ended, nil
}

// Close ends a session from the parent's side and returns the device.
func (t *Sessions) Close(id, user string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	s, err := t.find(id, "", user)
	if err != nil {
		return "", err
	}
	if !s.ended {
		s.ended, s.why = true, "closed"
		s.tell()
	}
	return s.device, nil
}
