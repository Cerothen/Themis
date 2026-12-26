package live

import (
	"context"
	"testing"
	"time"
)

func TestSound(t *testing.T) {
	var l Frames
	now := time.Now()
	snd := func(n byte) []byte { return append([]byte(SoundMark), 0xc0, 0x5d, 0, 0, n, 0) }
	short, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	l.PutSound("a", snd(1), now) // no live view that it could belong to
	if len(l.frames) != 0 {
		t.Error("sound alone began a live view")
	}
	l.View("a", now)
	l.Put("a", []byte{0xff, 0xd8}, now)
	l.PutSound("a", snd(1), now)
	l.PutSound("a", []byte(SoundMark), now)        // cut off
	l.PutSound("a", make([]byte, MaxSound+1), now) // too much
	b, seen := l.NextSound(short, "a", 0)
	if b != nil {
		t.Errorf("got %v from before it was asked for", b)
	}
	// Every one arrives, in order; whoever is far behind loses the oldest.
	for n := byte(2); n < 5; n++ {
		l.PutSound("a", snd(n), now)
	}
	for n := byte(2); n < 5; n++ {
		if b, seen = l.NextSound(t.Context(), "a", seen); b[8] != n {
			t.Errorf("got %d, want %d", b[8], n)
		}
	}
	for n := range byte(soundKept + 5) {
		l.PutSound("a", snd(100+n), now)
	}
	if b, seen = l.NextSound(t.Context(), "a", seen); b[8] != 105 {
		t.Errorf("got %d, want 105", b[8])
	}
	// Sound doesn't keep a live view going that nobody looks at.
	l.PutSound("a", snd(9), now.Add(Idle))
	if s := l.frames["a"].sounds; s[len(s)-1].b[8] == 9 {
		t.Error("took sound that nobody can hear")
	}
	if keep, _ := l.Put("a", []byte{0xff, 0xd8}, now.Add(Idle)); keep {
		t.Error("goes on without a viewer")
	}
	if IsSound([]byte{0xff, 0xd8, 0xff}) {
		t.Error("a picture is no sound")
	}
}
