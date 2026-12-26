package tiles

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"slices"
	"testing"
)

func picture(w, h int) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			m.SetRGBA(x, y, color.RGBA{uint8(x / 8), uint8(y / 4), 90, 255})
		}
	}
	return m
}

func with(m *image.RGBA, r image.Rectangle) *image.RGBA {
	n := image.NewRGBA(m.Rect)
	copy(n.Pix, m.Pix)
	draw.Draw(n, r, image.White, image.Point{}, draw.Src)
	return n
}

func TestScreen(t *testing.T) {
	var s Screen
	next := func(m *image.RGBA, base uint64, parts bool) Shot {
		t.Helper()
		shot, err := s.Next(m, base, parts, 80)
		if err != nil {
			t.Fatal(err)
		}
		return shot
	}
	a := picture(1280, 790)
	first := next(a, 0, true)
	if first.Whole == nil || first.Part != nil {
		t.Fatal("begins without a whole picture")
	}
	if same := next(picture(1280, 790), first.ID, true); same.Whole != nil || same.Part != nil || same.ID != first.ID {
		t.Error("nothing changed, but something came")
	}
	// Across the edge of two tiles, and the last one, which is cut off.
	b := with(with(a, image.Rect(118, 70, 122, 72)), image.Rect(1279, 789, 1280, 790))
	some := next(b, first.ID, true)
	le := binary.LittleEndian
	if some.Whole != nil || le.Uint16(some.Part) != 3 || !slices.Equal([]uint16{le.Uint16(some.Part[2:]), le.Uint16(some.Part[4:]), le.Uint16(some.Part[6:])}, []uint16{23, 24, 307}) {
		t.Fatalf("other tiles: %v", some.Part[:8])
	}
	j := some.Part[12:]
	if int(le.Uint32(some.Part[8:])) != len(j) || len(j) > len(first.Whole)/4 {
		t.Errorf("%d bytes instead of %d", len(j), len(first.Whole))
	}
	m, err := jpeg.Decode(bytes.NewReader(j))
	if err != nil || m.Bounds() != image.Rect(0, 0, 192, 64) {
		t.Fatalf("%v, %v", m, err)
	}
	// Tile 24 begins at 120, 60; its place in the JPEG shows 118, 58 and what follows.
	if r, _, _, _ := m.At(64+2, 13).RGBA(); r>>8 < 180 {
		t.Errorf("not white where it should be: %d", r>>8)
	}
	if b := Message(7, 3, some); len(b) != 16+len(some.Part) || string(b[:4]) != "TIL1" || b[4] != 7 || b[8] != 3 || le.Uint16(b[14:]) != 790 {
		t.Errorf("message: %v", b[:16])
	}

	if other := next(b, first.ID, true); other.Whole == nil {
		t.Error("builds on a picture that it doesn't have")
	}
	if !bytes.Equal(next(a, 0, true).Whole, first.Whole) {
		t.Error("another whole picture of the same")
	}
	if plain := next(b, s.id, false); plain.Whole == nil {
		t.Error("parts for a server that doesn't know them")
	}
	if much := next(with(b, b.Rect), s.id, true); much.Whole == nil {
		t.Error("parts though everything changed")
	}
	if turned := next(picture(790, 1280), s.id, true); turned.Whole == nil {
		t.Error("parts for a screen that was turned")
	}
}

func BenchmarkNext(b *testing.B) {
	var s Screen
	a := picture(1600, 900)
	c := with(a, image.Rect(300, 300, 340, 320))
	last, _ := s.Next(a, 0, true, 70)
	for i := range b.N {
		last, _ = s.Next([]*image.RGBA{c, a}[i%2], last.ID, true, 70)
	}
}
