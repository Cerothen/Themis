package live

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/draw"
	"image/jpeg"
	"slices"
)

// TileMark begins a message with the parts of a picture that changed, instead of a whole one. Behind it come
// (numbers lowest byte first) the CRC-32 of the whole picture that it builds on (4 bytes), how many
// such messages there were since that one, itself included (4), the width and height of the whole
// picture (2 each), and any number of parts. A part is how many tiles it has (2), the number of each
// (2), the length of its JPEG (4) and that JPEG, in which the tiles stand in rows. A part of no tiles
// is a whole picture; only the server sends those, and its first two numbers are 0. A message without
// parts says that nothing changed.
const TileMark = "TIL1"

const (
	tileHead = len(TileMark) + 12
	// tileStep is the side of a tile. In the JPEG each has tileCell, with a little of what is around
	// it, so that the colours of tiles that aren't neighbours on the screen don't run into each other.
	tileStep = 60
	tileCell = 64
	tileEdge = (tileCell - tileStep) / 2
	// tileRow is how many tiles stand in a row of a JPEG at most.
	tileRow = 16
	// maxSide keeps a device from having the server unpack something huge.
	maxSide = 4096
)

// IsTiles tells changed parts from a whole picture.
func IsTiles(b []byte) bool { return bytes.HasPrefix(b, []byte(TileMark)) }

// part is some tiles of a picture. Nothing in it changes once it is stored, except left.
type part struct {
	seq   int64
	tiles []uint16
	jpeg  []byte
	left  int // tiles that no later part replaced
}

// whole is a picture that parts build on.
type whole struct {
	jpeg []byte
	crc  uint32
	w, h int // 0 for one that can't be read
	seq  int64
}

func newWhole(b []byte, seq int64) whole {
	p := whole{jpeg: b, crc: crc32.ChecksumIEEE(b), seq: seq}
	if c, err := jpeg.DecodeConfig(bytes.NewReader(b)); err == nil && c.Width <= maxSide && c.Height <= maxSide {
		p.w, p.h = c.Width, c.Height
	}
	return p
}

func across(side int) int { return (side + tileStep - 1) / tileStep }

type tiles struct {
	crc, number uint32
	w, h        int
	parts       []*part
}

// readTiles takes a message apart; false for one that isn't right.
func readTiles(b []byte) (t tiles, ok bool) {
	if len(b) < tileHead || !IsTiles(b) {
		return t, false
	}
	le := binary.LittleEndian
	t = tiles{le.Uint32(b[4:]), le.Uint32(b[8:]), int(le.Uint16(b[12:])), int(le.Uint16(b[14:])), nil}
	if t.w < tileCell || t.h < tileCell || t.w > maxSide || t.h > maxSide {
		return t, false
	}
	all := across(t.w) * across(t.h)
	for b = b[tileHead:]; len(b) > 0; {
		if len(b) < 2 {
			return t, false
		}
		n := int(le.Uint16(b))
		b = b[2:]
		if n == 0 || n > all || len(b) < 2*n+4 {
			return t, false
		}
		p := &part{tiles: make([]uint16, n), left: n}
		for i := range p.tiles {
			p.tiles[i] = le.Uint16(b[2*i:])
			// In order, so that none is there twice.
			if int(p.tiles[i]) >= all || i > 0 && p.tiles[i] <= p.tiles[i-1] {
				return t, false
			}
		}
		size := int64(le.Uint32(b[2*n:]))
		b = b[2*n+4:]
		if size > int64(len(b)) {
			return t, false
		}
		// A copy, as the rest of the message isn't kept with it.
		p.jpeg, b = bytes.Clone(b[:size]), b[size:]
		c, err := jpeg.DecodeConfig(bytes.NewReader(p.jpeg))
		if err != nil || c.Width != min(n, tileRow)*tileCell || c.Height != (n+tileRow-1)/tileRow*tileCell {
			return t, false
		}
		t.parts = append(t.parts, p)
	}
	return t, true
}

func appendPart(b []byte, tiles []uint16, jpeg []byte) []byte {
	le := binary.LittleEndian
	b = le.AppendUint16(b, uint16(len(tiles)))
	for _, t := range tiles {
		b = le.AppendUint16(b, t)
	}
	return append(le.AppendUint32(b, uint32(len(jpeg))), jpeg...)
}

// view is what a frame holds at one moment.
type view struct {
	whole whole
	parts []*part
	seq   int64
}

// since is the message for a viewer that has picture number seen, which may be 0 or one of another
// screen. A whole picture that nothing was added to goes as it is.
func (v view) since(seen int64) []byte {
	fresh := seen < v.whole.seq || seen > v.seq
	if fresh && len(v.parts) == 0 {
		return v.whole.jpeg
	}
	le := binary.LittleEndian
	b := append([]byte(TileMark), 0, 0, 0, 0, 0, 0, 0, 0)
	b = le.AppendUint16(le.AppendUint16(b, uint16(v.whole.w)), uint16(v.whole.h))
	if fresh {
		b = appendPart(b, nil, v.whole.jpeg)
	}
	for _, p := range v.parts {
		if fresh || p.seq > seen {
			b = appendPart(b, p.tiles, p.jpeg)
		}
	}
	return b
}

// jpeg is the picture as one, for whoever can't put it together.
func (v view) jpeg() []byte {
	if len(v.parts) == 0 {
		return v.whole.jpeg
	}
	base, err := jpeg.Decode(bytes.NewReader(v.whole.jpeg))
	if err != nil {
		return v.whole.jpeg
	}
	m := image.NewRGBA(image.Rect(0, 0, v.whole.w, v.whole.h))
	draw.Draw(m, m.Rect, base, base.Bounds().Min, draw.Src)
	for _, p := range v.parts {
		some, err := jpeg.Decode(bytes.NewReader(p.jpeg))
		if err != nil {
			continue
		}
		for i, t := range p.tiles {
			x, y := int(t)%across(v.whole.w)*tileStep, int(t)/across(v.whole.w)*tileStep
			from := image.Pt(i%tileRow*tileCell+x-cellAt(x, v.whole.w), i/tileRow*tileCell+y-cellAt(y, v.whole.h))
			draw.Draw(m, image.Rect(x, y, x+tileStep, y+tileStep), some, from, draw.Src)
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, &jpeg.Options{Quality: 75}); err != nil {
		return v.whole.jpeg
	}
	return b.Bytes()
}

// cellAt is where on the screen the cell of the tile at x begins.
func cellAt(x, side int) int { return min(max(x-tileEdge, 0), side-tileCell) }

// add stores the parts of a message; false when the device has to send a whole picture first.
func (f *frame) add(t tiles, seq int64) bool {
	if t.crc != f.whole.crc || t.w != f.whole.w || t.h != f.whole.h {
		return false
	}
	if t.number != f.number+1 {
		return t.number <= f.number // one that came a second time
	}
	n := 0
	for _, p := range t.parts {
		n += len(p.tiles)
	}
	if n > across(t.w)*across(t.h) || f.full() {
		return false
	}
	f.number = t.number
	if f.owner == nil {
		f.owner = make([]*part, across(t.w)*across(t.h))
	}
	for _, p := range t.parts {
		p.seq = seq
		f.stored += len(p.jpeg)
		f.tiles += len(p.tiles)
		for _, i := range p.tiles {
			if o := f.owner[i]; o != nil {
				if o.left--; o.left == 0 {
					f.stored -= len(o.jpeg)
					f.tiles -= len(o.tiles)
				}
			}
			f.owner[i] = p
		}
	}
	// A new list, because a viewer may still read the old one.
	kept := make([]*part, 0, len(f.parts)+len(t.parts))
	for _, p := range slices.Concat(f.parts, t.parts) {
		if p.left > 0 {
			kept = append(kept, p)
		}
	}
	f.parts = kept
	return true
}

// heavy says that a new viewer would need much more than a whole picture.
func (f *frame) heavy() bool {
	return f.stored > 2*len(f.whole.jpeg)+128<<10 || f.tiles > 4*len(f.owner)
}

// full says that the device didn't send a whole picture although it was asked to for a while. Each
// part costs memory, and has to be unpacked for whoever wants the picture as one.
func (f *frame) full() bool {
	return f.stored > 4*len(f.whole.jpeg)+2<<20 || f.tiles > 8*len(f.owner)
}
