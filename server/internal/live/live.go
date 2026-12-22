// Package live holds the newest live-share frame of each device, in memory
// only: frames are never written to disk or kept across restarts.
package live

import (
	"sync"
	"time"
)

// Idle is how long a device keeps sharing after a parent last fetched a frame.
const Idle = 30 * time.Second

// fresh is how old the last frame may be for the device to count as sharing.
const fresh = 15 * time.Second

type frame struct {
	img            []byte
	seq            int64
	at, lastViewed time.Time
}

// Frames is safe for concurrent use; the zero value is ready.
type Frames struct {
	mu     sync.Mutex
	frames map[string]*frame
}

func (l *Frames) get(id string) *frame {
	if l.frames == nil {
		l.frames = map[string]*frame{}
	}
	f := l.frames[id]
	if f == nil {
		f = &frame{}
		l.frames[id] = f
	}
	return f
}

// View returns the newest frame and keeps the share going; nil before the first one.
func (l *Frames) View(id string, now time.Time) []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	f := l.get(id)
	f.lastViewed = now
	return f.img
}

// Put stores a frame and reports its number and whether anyone is still watching.
func (l *Frames) Put(id string, img []byte, now time.Time) (int64, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f := l.get(id)
	if f.lastViewed.IsZero() {
		f.lastViewed = now // time for the viewer to open
	}
	f.img, f.at = img, now
	f.seq++
	seq, keep := f.seq, now.Sub(f.lastViewed) < Idle
	if !keep {
		delete(l.frames, id)
	}
	return seq, keep
}

// Stop forgets a device's frame.
func (l *Frames) Stop(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.frames, id)
}

// Sharing reports whether the device sent a frame in the last seconds.
func (l *Frames) Sharing(id string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	f := l.frames[id]
	return f != nil && f.img != nil && now.Sub(f.at) < fresh
}
