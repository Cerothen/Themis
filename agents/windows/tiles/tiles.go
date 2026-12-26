// Package tiles finds the parts of the screen that changed since the last picture of a live view, so
// that only those are sent. The format is described in docs/spec/api.md, "Pictures in parts".
package tiles

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/draw"
	"image/jpeg"
	"math/rand/v2"
	"sync"
	"time"
)

const (
	mark = "TIL1"
	// step is the side of a tile. In the JPEG each has cell, with a little of what is around it, so that
	// the colours of tiles that aren't neighbours on the screen don't run into each other.
	step = 60
	cell = 64
	edge = (cell - step) / 2
	// row is how many tiles stand in a row of the JPEG at most.
	row = 16
	// keep is how long the last picture stays in memory once nobody asks for the next.
	keep = 30 * time.Second
)

// Shot is a picture, or what changed in it. When both are missing nothing changed.
type Shot struct {
	ID    uint64 // what the next one is asked to build on
	W, H  int
	Whole []byte // JPEG
	Part  []byte // as it stands in a message
}

// Screen remembers the last picture that it gave out. The zero value is ready.
type Screen struct {
	mu     sync.Mutex
	last   *image.RGBA
	id     uint64
	forget *time.Timer
}

// Next takes a new picture, which it keeps, and gives what changed since the one with number base. It
// gives all of it when it no longer has that one, when much changed or when parts is false.
func (s *Screen) Next(m *image.RGBA, base uint64, parts bool, quality int) (Shot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.forget == nil {
		s.forget = time.AfterFunc(keep, func() {
			s.mu.Lock()
			s.last = nil
			s.mu.Unlock()
		})
	} else {
		s.forget.Reset(keep)
	}
	old := s.last
	shot := Shot{ID: base, W: m.Rect.Dx(), H: m.Rect.Dy()}
	var some []uint16
	known := base != 0 && base == s.id && old != nil && old.Rect == m.Rect
	if known {
		if some = changed(old, m); len(some) == 0 {
			return shot, nil
		}
	}
	// By chance, because the one on the protected desktop must not take the other's number for its own.
	s.last, s.id = m, rand.Uint64()|1
	shot.ID = s.id
	var err error
	if known && parts && shot.W >= cell && shot.H >= cell && 2*len(some) <= across(shot.W)*across(shot.H) {
		shot.Part, err = part(m, some, quality)
	} else {
		shot.Whole, err = encode(m, quality)
	}
	if err != nil {
		s.id = 0
	}
	return shot, err
}

func across(side int) int { return (side + step - 1) / step }

func changed(a, b *image.RGBA) (some []uint16) {
	w, h := b.Rect.Dx(), b.Rect.Dy()
	hit := make([]bool, across(w))
	for top := 0; top < h; top += step {
		clear(hit)
		for y := top; y < min(top+step, h); y++ {
			ra, rb := a.Pix[y*a.Stride:][:4*w], b.Pix[y*b.Stride:][:4*w]
			if bytes.Equal(ra, rb) {
				continue
			}
			for i := range hit {
				from, to := 4*i*step, 4*min((i+1)*step, w)
				hit[i] = hit[i] || !bytes.Equal(ra[from:to], rb[from:to])
			}
		}
		for i, yes := range hit {
			if yes {
				some = append(some, uint16(top/step*len(hit)+i))
			}
		}
	}
	return some
}

func part(m *image.RGBA, some []uint16, quality int) ([]byte, error) {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	at := func(p, side int) int { return min(max(p*step-edge, 0), side-cell) }
	sheet := image.NewRGBA(image.Rect(0, 0, min(len(some), row)*cell, (len(some)+row-1)/row*cell))
	for i, t := range some {
		place := image.Pt(i%row*cell, i/row*cell)
		draw.Draw(sheet, image.Rect(0, 0, cell, cell).Add(place), m, image.Pt(at(int(t)%across(w), w), at(int(t)/across(w), h)), draw.Src)
	}
	j, err := encode(sheet, quality)
	if err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	b := le.AppendUint16(nil, uint16(len(some)))
	for _, t := range some {
		b = le.AppendUint16(b, t)
	}
	return append(le.AppendUint32(b, uint32(len(j))), j...), nil
}

func encode(m image.Image, quality int) ([]byte, error) {
	var b bytes.Buffer
	err := jpeg.Encode(&b, m, &jpeg.Options{Quality: min(max(quality, 1), 100)})
	return b.Bytes(), err
}

// Sum names a whole picture in the messages that build on it.
func Sum(whole []byte) uint32 { return crc32.ChecksumIEEE(whole) }

// Message is what the server gets after a whole picture: the number'th message since the one with this
// sum. A shot without a change makes one that only says so.
func Message(sum, number uint32, s Shot) []byte {
	le := binary.LittleEndian
	b := le.AppendUint32(le.AppendUint32([]byte(mark), sum), number)
	b = le.AppendUint16(le.AppendUint16(b, uint16(s.W)), uint16(s.H))
	return append(b, s.Part...)
}
