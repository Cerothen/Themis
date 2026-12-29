package live

import (
	"image/color"
	"testing"
	"time"
)

// A device that was tampered with never sends a whole picture again, however often it is asked,
// and hides much more in its messages than their parts need.
func TestTilesStayBounded(t *testing.T) {
	var l Frames
	now := time.Now()
	const w, h = 4096, 4096
	base := encode(t, plain(w, h, color.Black))
	l.Put("a", base, now)
	refused := false
	for i := range uint16(150) {
		m := message(t, base, uint32(i)+1, w, h, map[uint16]color.Color{i: color.White})
		// 256 KB behind the picture, which decoders don't look at.
		pad := make([]byte, 256<<10)
		m = appendPart(m[:tileHead], []uint16{i}, append(m[tileHead+8:], pad...))
		if _, whole := l.Put("a", m, now); whole && l.frames["a"].number <= uint32(i) {
			refused = true
			break
		}
	}
	held := 0
	for _, p := range l.frames["a"].parts {
		held += cap(p.jpeg)
	}
	if !refused || held > 16<<20 {
		t.Errorf("refused %v, %d MB held", refused, held>>20)
	}

	// What a part doesn't need isn't kept with it.
	l = Frames{}
	l.Put("a", base, now)
	m := message(t, base, 1, w, h, map[uint16]color.Color{1: color.White})
	l.Put("a", append(make([]byte, 0, 8<<20), m...), now)
	if n := cap(l.frames["a"].parts[0].jpeg); n > 64<<10 {
		t.Errorf("a small part holds %d bytes", n)
	}

	// Parts that cover each other almost wholly are small, but each has to be unpacked for a picture.
	l = Frames{}
	const small = 960
	base = encode(t, plain(small, small, color.Black))
	l.Put("a", base, now)
	for i := range uint16(40) {
		most := map[uint16]color.Color{}
		for n := i; n < 256; n++ {
			most[n] = color.White
		}
		l.Put("a", message(t, base, uint32(i)+1, small, small, most), now)
	}
	unpack := 0
	for _, p := range l.frames["a"].parts {
		unpack += len(p.tiles)
	}
	if unpack > 9*256 {
		t.Errorf("%d tiles to unpack for 256", unpack)
	}
}
