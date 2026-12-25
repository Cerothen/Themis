// Package live holds the newest live-share frame of each device and the last
// seconds of its sound, in memory only: neither is written to disk or kept
// across restarts.
package live

import (
	"bytes"
	"context"
	"sync"
	"time"
)

// Idle is how long a device keeps sharing after a parent last fetched a frame.
const Idle = 30 * time.Second

// fresh is how old the last frame may be for the device to count as sharing.
const fresh = 15 * time.Second

// SoundMark begins a message that carries sound instead of a picture. Behind it come the samples per
// second (4 bytes, lowest first) and the samples: one channel, 16 bits, lowest byte first. A message
// without samples says that sound is on, but nothing plays.
const SoundMark = "SND1"

const (
	soundHead = len(SoundMark) + 4
	// MaxSound is more than a second of sound.
	MaxSound = 128 << 10
	// soundKept is how many messages a slow viewer can be behind. A device sends about ten a second.
	soundKept = 20
)

// IsSound tells the two kinds of messages apart.
func IsSound(b []byte) bool { return bytes.HasPrefix(b, []byte(SoundMark)) }

type sound struct {
	seq int64
	b   []byte
}

type frame struct {
	img            []byte
	seq            int64
	at, lastViewed time.Time
	next           chan struct{} // closed when a newer picture comes, or sharing stops
	sounds         []sound       // the last ones, oldest first
	heard          chan struct{} // like next, for sound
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
		f = &frame{next: make(chan struct{}), heard: make(chan struct{})}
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
		close(f.heard)
		delete(l.frames, id)
	}
	return keep
}

// PutSound passes on sound that belongs to a live view somebody watches; any other is dropped.
func (l *Frames) PutSound(id string, b []byte, now time.Time) {
	if len(b) < soundHead || len(b) > MaxSound {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	f := l.frames[id]
	if f == nil || f.img == nil || now.Sub(f.lastViewed) >= Idle {
		return
	}
	seq := now.UnixMilli()
	if n := len(f.sounds); n > 0 {
		seq = max(f.sounds[n-1].seq+1, seq)
	}
	if len(f.sounds) == soundKept {
		f.sounds = append(f.sounds[:0], f.sounds[1:]...)
	}
	f.sounds = append(f.sounds, sound{seq, b})
	close(f.heard)
	f.heard = make(chan struct{})
}

// NextSound waits for the sound after number seen, or the first new one when that is 0. It returns
// nil when none came before ctx ended. Unlike Next it doesn't keep the share going.
func (l *Frames) NextSound(ctx context.Context, id string, seen int64) ([]byte, int64) {
	for {
		l.mu.Lock()
		f := l.get(id)
		if seen == 0 {
			seen = 1
			if n := len(f.sounds); n > 0 {
				seen = f.sounds[n-1].seq
			}
		}
		for _, s := range f.sounds {
			if s.seq > seen {
				l.mu.Unlock()
				return s.b, s.seq
			}
		}
		heard := f.heard
		l.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, seen
		case <-heard:
		}
	}
}

// Stop forgets a device's frame.
func (l *Frames) Stop(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if f := l.frames[id]; f != nil {
		close(f.next)
		close(f.heard)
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
