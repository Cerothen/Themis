package live

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"testing"
	"time"
)

func encode(t *testing.T, m image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func plain(w, h int, c color.Color) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(m, m.Rect, image.NewUniform(c), image.Point{}, draw.Src)
	return m
}

// message is what a device sends when tiles of a picture have one colour each now.
func message(t *testing.T, base []byte, number uint32, w, h int, colours map[uint16]color.Color) []byte {
	le := binary.LittleEndian
	b := le.AppendUint32(le.AppendUint32([]byte(TileMark), newWhole(base, 0).crc), number)
	b = le.AppendUint16(le.AppendUint16(b, uint16(w)), uint16(h))
	if len(colours) == 0 {
		return b
	}
	var tiles []uint16
	for i := range uint16(across(w) * across(h)) {
		if colours[i] != nil {
			tiles = append(tiles, i)
		}
	}
	m := image.NewRGBA(image.Rect(0, 0, min(len(tiles), tileRow)*tileCell, (len(tiles)+tileRow-1)/tileRow*tileCell))
	for i, n := range tiles {
		draw.Draw(m, image.Rect(0, 0, tileCell, tileCell).Add(image.Pt(i%tileRow*tileCell, i/tileRow*tileCell)), image.NewUniform(colours[n]), image.Point{}, draw.Src)
	}
	return appendPart(b, tiles, encode(t, m))
}

func near(t *testing.T, b []byte, x, y int, want color.RGBA) {
	t.Helper()
	m, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	r, g, bl, _ := m.At(x, y).RGBA()
	for _, d := range []int{int(r>>8) - int(want.R), int(g>>8) - int(want.G), int(bl>>8) - int(want.B)} {
		if d < -12 || d > 12 {
			t.Errorf("at %d, %d: %d %d %d, want %v", x, y, r>>8, g>>8, bl>>8, want)
			return
		}
	}
}

func TestTiles(t *testing.T) {
	var l Frames
	now := time.Now()
	clock := func() time.Time { return now }
	const w, h = 1280, 790
	blue, red, green, white := color.RGBA{20, 40, 160, 255}, color.RGBA{200, 30, 30, 255}, color.RGBA{30, 160, 40, 255}, color.RGBA{250, 250, 250, 255}
	base := encode(t, plain(w, h, blue))
	put := func(b []byte, want bool) {
		t.Helper()
		if keep, whole := l.Put("a", b, now); !keep || whole != want {
			t.Errorf("keep %v, whole %v, want %v", keep, whole, want)
		}
	}
	get := func(seen int64) ([]byte, int64) { return l.NextTiles(t.Context(), "a", seen, clock) }

	put(message(t, base, 1, w, h, nil), true) // nothing that it builds on
	if b, _ := l.View("a", now); b != nil {
		t.Error("a picture out of nothing")
	}
	put(base, false)
	b, first := get(0)
	if !bytes.Equal(b, base) {
		t.Error("the first isn't the whole picture")
	}
	// 22 tiles in a row, 14 rows; the last ones are cut off.
	put(message(t, base, 1, w, h, map[uint16]color.Color{0: red, 21: red, 307: red}), false)
	one, second := get(first)
	if len(one) > 6000 || !IsTiles(one) {
		t.Errorf("%d bytes for three tiles", len(one))
	}
	joined, _ := l.View("a", now)
	for _, p := range [][2]int{{5, 5}, {40, 40}, {1270, 30}, {1278, 788}} {
		near(t, joined, p[0], p[1], red)
	}
	for _, p := range [][2]int{{66, 5}, {5, 66}, {1254, 30}, {1254, 788}, {1278, 774}} {
		near(t, joined, p[0], p[1], blue)
	}

	put(message(t, base, 2, w, h, map[uint16]color.Color{0: green, 40: white}), false)
	put(message(t, base, 2, w, h, map[uint16]color.Color{0: white}), false) // a second time
	put(message(t, base, 3, w, h, map[uint16]color.Color{40: green}), false)
	near(t, first2(l.View("a", now)), 30, 30, green)
	near(t, first2(l.View("a", now)), 40%22*60+30, 90, green)
	// Whoever skipped pictures gets all that changed meanwhile; whoever comes now all since the whole one.
	late, last := get(second)
	if m, ok := readTiles(late); !ok || len(m.parts) != 2 {
		t.Errorf("after a gap: %v, %v", m.parts, ok)
	}
	late, _ = get(0)
	if !bytes.Contains(late, base) || !bytes.Contains(late, one[len(one)-500:]) {
		t.Error("a new viewer lacks something")
	}
	// Nothing changed.
	put(message(t, base, 4, w, h, nil), false)
	if b, last = get(last); len(b) != tileHead {
		t.Errorf("%d bytes for nothing", len(b))
	}
	// Red is gone from the first tile, but not from the others, so only a full replacement drops it.
	put(message(t, base, 5, w, h, map[uint16]color.Color{0: blue, 21: blue, 40: blue, 307: blue}), false)
	if n := len(l.frames["a"].parts); n != 1 {
		t.Errorf("%d parts are kept, want 1", n)
	}
	// One is missing in between: the device has to start again, and viewers keep what they have.
	put(message(t, base, 7, w, h, map[uint16]color.Color{0: red}), true)
	near(t, first2(l.View("a", now)), 30, 30, blue)
	// Other tiles than the same picture has.
	other := encode(t, plain(w, h, white))
	put(message(t, other, 6, w, h, nil), true)
	put(message(t, base, 6, w-60, h, nil), true)
	put(other, false)
	if b, _ := get(last); !bytes.Equal(b, other) {
		t.Error("a new whole picture doesn't replace the old one")
	}
}

func first2(b []byte, _ int64) []byte { return b }

func TestTilesHeavy(t *testing.T) {
	var l Frames
	now := time.Now()
	base := encode(t, plain(1280, 800, color.White))
	l.Put("a", base, now)
	m := message(t, base, 1, 1280, 800, map[uint16]color.Color{3: color.Black})
	f := l.frames["a"]
	f.stored = 4 << 20
	if _, whole := l.Put("a", m, now); !whole {
		t.Error("goes on with more changes than a new viewer should have to load")
	}
}

func TestBadTiles(t *testing.T) {
	base := encode(t, plain(640, 400, color.White))
	good := message(t, base, 1, 640, 400, map[uint16]color.Color{1: color.Black, 5: color.Black})
	if _, ok := readTiles(good); !ok {
		t.Fatal("a good one is refused")
	}
	change := func(at int, v ...byte) []byte { b := bytes.Clone(good); copy(b[at:], v); return b }
	for name, b := range map[string][]byte{
		"mark only": []byte(TileMark), "cut off": good[:len(good)-1], "half a part": good[:tileHead+1], "too much": append(bytes.Clone(good), 1),
		"tiny": change(12, 10, 0), "huge": change(12, 0xff, 0xff), "no tiles": change(tileHead, 0, 0), "many tiles": change(tileHead, 0xff, 0xff),
		"no such tile": change(tileHead+4, 0xff, 0xff), "twice": change(tileHead+4, 1, 0), "long": change(tileHead+6, 0xff, 0xff, 0xff, 0xff), "no picture": change(tileHead+10, 0, 0),
	} {
		if _, ok := readTiles(b); ok {
			t.Errorf("%s: taken", name)
		}
	}
	for i := range good { // nothing that is cut off may crash it
		readTiles(good[:i])
	}
}
