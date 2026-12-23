// Package live holds the newest live-share frame of each device, in memory
// only: frames are never written to disk or kept across restarts.
package live

import (
	"context"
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
	next           chan struct{} // closed when a newer picture comes, or sharing stops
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
		f = &frame{next: make(chan struct{})}
		l.frames[id] = f
	}
	return f
}

// View returns the newest frame with its number and keeps the share going; nil before the first one.
func (l *Frames) View(id string, now time.Time) ([]byte, int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f := l.get(id)
	f.lastViewed = now
	return f.img, f.seq
}

// Next is View, but waits until there is another frame than number seen, or until ctx ends.
// It returns nil when none came.
func (l *Frames) Next(ctx context.Context, id string, seen int64, now func() time.Time) ([]byte, int64) {
	for {
		l.mu.Lock()
		f := l.get(id)
		f.lastViewed = now()
		img, seq, next := f.img, f.seq, f.next
		l.mu.Unlock()
		if img != nil && seq != seen {
			return img, seq
		}
		select {
		case <-ctx.Done():
			return nil, 0
		case <-next:
		}
	}
}

// Put stores a frame and reports whether anyone is still watching.
func (l *Frames) Put(id string, img []byte, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	f := l.get(id)
	if f.lastViewed.IsZero() {
		f.lastViewed = now // time for the viewer to open
	}
	f.img, f.at = img, now
	// Numbers go on from the time, so that a share that starts anew never repeats one.
	f.seq = max(f.seq+1, now.UnixMilli())
	close(f.next)
	f.next = make(chan struct{})
	keep := now.Sub(f.lastViewed) < Idle
	if !keep {
		delete(l.frames, id)
	}
	return keep
}

// Stop forgets a device's frame.
func (l *Frames) Stop(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if f := l.frames[id]; f != nil {
		close(f.next)
		delete(l.frames, id)
	}
}

// Sharing reports whether the device sent a frame in the last seconds.
func (l *Frames) Sharing(id string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	f := l.frames[id]
	return f != nil && f.img != nil && now.Sub(f.at) < fresh
}
