// Package devlog holds the log lines devices on a debug build send while a
// parent has the Logs tab open. Memory only: nothing is written to disk, and
// a device's lines are dropped a day after the last one.
package devlog

import (
	"sync"
	"time"
)

const (
	// Idle is how long a device keeps sending after somebody last looked.
	Idle = 30 * time.Second
	// maxBytes is how much of one device's log is kept, newest first.
	maxBytes = 4 << 20
	keep     = 24 * time.Hour
)

type entry struct {
	lines      []string
	first      int64 // number of lines[0]
	size       int
	epoch      int64
	at, viewed time.Time
}

// Logs is safe for concurrent use; the zero value is ready.
type Logs struct {
	mu    sync.Mutex
	logs  map[string]*entry
	epoch int64
}

// Page is a part of a device's log.
type Page struct {
	Epoch     int64      `json:"epoch" doc:"Changes when the device sends its log from the start again; drop the lines you hold then"`
	Next      int64      `json:"next" doc:"Pass as after to get only newer lines"`
	Lines     []string   `json:"lines"`
	Receiving bool       `json:"receiving" doc:"The device is sending right now"`
	At        *time.Time `json:"at,omitempty" doc:"When the last lines arrived"`
}

func (l *Logs) get(id string) *entry {
	e := l.logs[id]
	if e == nil {
		if l.logs == nil {
			l.logs = map[string]*entry{}
		}
		l.epoch++
		e = &entry{epoch: l.epoch}
		l.logs[id] = e
	}
	return e
}

// View returns the lines numbered after and later of the given epoch, or all
// of them when the epoch is over, and keeps the device sending.
func (l *Logs) View(id string, epoch, after int64, now time.Time) Page {
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, e := range l.logs {
		if now.Sub(e.at) > keep && now.Sub(e.viewed) > keep {
			delete(l.logs, k)
		}
	}
	e := l.get(id)
	e.viewed = now
	from := 0
	if epoch == e.epoch {
		from = min(max(int(after-e.first), 0), len(e.lines))
	}
	p := Page{Epoch: e.epoch, Next: e.first + int64(len(e.lines)), Lines: append([]string{}, e.lines[from:]...),
		Receiving: !e.at.IsZero() && now.Sub(e.at) < Idle/2}
	if !e.at.IsZero() {
		at := e.at
		p.At = &at
	}
	return p
}

// Put adds lines and reports whether anyone is still looking. restart drops
// what was held: the device is sending its log from the start.
func (l *Logs) Put(id string, lines []string, restart bool, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.get(id)
	if restart {
		l.epoch++
		e.lines, e.first, e.size, e.epoch = nil, 0, 0, l.epoch
	}
	for _, s := range lines {
		e.size += len(s) + 1
	}
	e.lines = append(e.lines, lines...)
	drop := 0
	for ; e.size > maxBytes && drop < len(e.lines)-1; drop++ {
		e.size -= len(e.lines[drop]) + 1
	}
	if drop > 0 {
		e.lines = append([]string(nil), e.lines[drop:]...)
		e.first += int64(drop)
	}
	e.at = now
	return now.Sub(e.viewed) < Idle
}

// Forget drops a device's log.
func (l *Logs) Forget(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.logs, id)
}
