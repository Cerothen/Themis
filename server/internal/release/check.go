package release

import (
	"archive/zip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// An app can come from a device that somebody tampered with. The library that reads its manifest
// and resource table believes every number in them: a few bytes can have it reserve gigabytes or
// never end. So check goes through both in the same way first, counting instead of building.

const (
	// maxPart bounds the unpacked manifest and resource table. Those of the largest apps have some 30 MB.
	maxPart = 64 << 20
	// maxBuilt bounds what the library makes of each of them in memory.
	maxBuilt = 256 << 20
	// maxText bounds the manifest as text.
	maxText = 32 << 20

	poolChunk    = 0x0001
	spaceChunk   = 0x0100
	startChunk   = 0x0102
	packageChunk = 0x0200
	typeChunk    = 0x0201
	specChunk    = 0x0202

	utf8Pool = 1 << 8
)

var (
	errDamaged = errors.New("it is damaged")
	errLarge   = errors.New("its description is too large")
)

func check(r io.ReaderAt, size int64) error {
	z, err := zip.NewReader(r, size)
	if err != nil {
		return err
	}
	for name, walk := range map[string]func([]byte) error{"AndroidManifest.xml": checkManifest, "resources.arsc": checkTable} {
		b, err := entry(z, name)
		if err != nil {
			return err
		}
		if err := walk(b); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

func entry(z *zip.Reader, name string) ([]byte, error) {
	for _, f := range z.File {
		if f.Name != name { // the first counts, as in the library
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer r.Close()
		b, err := io.ReadAll(io.LimitReader(r, maxPart+1))
		if len(b) > maxPart {
			return nil, errLarge
		}
		return b, err
	}
	return nil, errors.New("there is no " + name)
}

// walker counts what the library would build. Reading outside the file gives 0 and sets bad.
type walker struct {
	b    []byte
	left int64
	bad  bool
}

func (w *walker) bytes(at, n int64) []byte {
	if at < 0 || n < 0 || at > int64(len(w.b)) || n > int64(len(w.b))-at {
		w.bad = true
		return make([]byte, 8)
	}
	return w.b[at : at+n]
}

func (w *walker) u8(at int64) int64  { return int64(w.bytes(at, 1)[0]) }
func (w *walker) u16(at int64) int64 { return int64(binary.LittleEndian.Uint16(w.bytes(at, 2))) }
func (w *walker) u32(at int64) int64 { return int64(binary.LittleEndian.Uint32(w.bytes(at, 4))) }

func (w *walker) take(n int64) error {
	if w.bad {
		return errDamaged
	}
	if w.left -= n; w.left < 0 {
		return errLarge
	}
	return nil
}

// chunks calls do for each chunk between two places.
func (w *walker) chunks(at, end int64, do func(kind, at, size int64) error) error {
	for at < end {
		kind, size := w.u16(at), w.u32(at+4)
		if w.bad || size < 8 || w.u16(at+2) < 8 {
			return errDamaged
		}
		if err := w.take(16); err != nil {
			return err
		}
		if err := do(kind, at, size); err != nil {
			return err
		}
		at += size
	}
	return nil
}

// pool goes through a string pool and returns how long each string is.
func (w *walker) pool(at int64) ([]int64, error) {
	texts, styles, flags, start := w.u32(at+8), w.u32(at+12), w.u32(at+16), w.u32(at+20)
	w.bytes(at+28, 4*(texts+styles))
	if err := w.take(24*texts + 16*styles); err != nil {
		return nil, err
	}
	out := make([]int64, texts)
	for i := range out {
		s := at + int64(uint32(start+w.u32(at+28+4*int64(i))))
		var n int64
		if flags&utf8Pool != 0 {
			length := func() int64 {
				n := w.u8(s)
				s++
				if n&0x80 != 0 {
					n = n&0x7f<<8 | w.u8(s)
					s++
				}
				return n
			}
			length() // in UTF-16
			n = length()
			w.bytes(s, n)
		} else {
			n = w.u16(s)
			s += 2
			if n&0x8000 != 0 {
				n = n&0x7fff<<16 | w.u16(s)
				s += 2
			}
			w.bytes(s, 2*n)
			n *= 3 // as UTF-8 at most
		}
		if err := w.take(n); err != nil {
			return nil, err
		}
		out[i] = n
	}
	return out, w.take(0)
}

func checkTable(b []byte) error {
	w := &walker{b: b, left: maxBuilt}
	return w.chunks(w.u16(2), w.u32(4), func(kind, at, size int64) error {
		switch kind {
		case poolChunk:
			_, err := w.pool(at)
			return err
		case packageChunk:
			for _, names := range []int64{w.u32(at + 268), w.u32(at + 276)} {
				if _, err := w.pool(at + names); err != nil {
					return err
				}
			}
			return w.chunks(at+w.u16(at+2), at+size, func(kind, at, size int64) error {
				if kind != typeChunk && kind != specChunk {
					return nil
				}
				// Android's ids have 16 bits for the number of an entry.
				n := w.u32(at + 12)
				if n > 1<<16 {
					return errDamaged
				}
				return w.take(40 * n)
			})
		}
		return nil
	})
}

// checkManifest also counts the text that comes out, as every attribute can repeat a long string.
func checkManifest(b []byte) error {
	w := &walker{b: b, left: maxBuilt}
	text := int64(maxText)
	var strings []int64
	prefix := int64(0) // the longest one of a namespace
	add := func(ref int64) error {
		n := int64(16)
		if ref < int64(len(strings)) {
			n += 6*strings[ref] + prefix // written as &#34; and the like
		}
		if text -= n; text < 0 {
			return errLarge
		}
		return nil
	}
	return w.chunks(w.u16(2), w.u32(4), func(kind, at, _ int64) (err error) {
		if kind == poolChunk {
			strings, err = w.pool(at)
			return err
		}
		if kind < 0x0100 || kind > 0x017f || kind == 0x0104 {
			return nil
		}
		// Namespaces and tags: two references. A start tag has attributes of 20 bytes behind them.
		head := at + w.u16(at+2)
		for _, ref := range []int64{w.u32(head), w.u32(head + 4)} {
			if err := add(ref); err != nil {
				return err
			}
		}
		if n := w.u32(head); kind == spaceChunk && n < int64(len(strings)) {
			prefix = max(prefix, strings[n])
		}
		if kind != startChunk {
			return w.take(0)
		}
		attr := at + int64(uint16(w.u16(head+8)+w.u16(at+2)))
		for range w.u16(head + 12) {
			for _, ref := range []int64{w.u32(attr), w.u32(attr + 4), w.u32(attr + 8)} {
				if err := add(ref); err != nil {
					return err
				}
			}
			if w.bad {
				return errDamaged
			}
			attr += 20
		}
		return w.take(0)
	})
}
