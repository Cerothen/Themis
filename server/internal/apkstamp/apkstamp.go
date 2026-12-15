// Package apkstamp writes a small configuration blob into an APK's signing
// block without re-signing it.
//
// The APK Signing Block sits between the last ZIP entry and the central
// directory. APK Signature Scheme v2/v3 signatures cover the entries, the
// central directory and the end-of-central-directory record, but not the
// other ID-value pairs inside the signing block, so a pair can be added
// there after signing (the technique used by Walle and VasDolly for channel
// IDs). Moving the central directory means its offset in the
// end-of-central-directory record must be updated too; Android's verifier
// accounts for that change when checking the signature.
//
// Layout of the signing block:
//
//	uint64 size (bytes after this field)
//	repeated { uint64 len; uint32 id; [len-4]byte value }
//	uint64 size (same value)
//	[16]byte "APK Sig Block 42"
package apkstamp

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
)

// ConfigID is the pair ID used for the stamped configuration.
const ConfigID uint32 = 0x6b74636f

// MaxConfigSize bounds the stamped blob.
const MaxConfigSize = 64 << 10

const (
	paddingID   uint32 = 0x42726577 // verity padding pair; keeps the block 4096-aligned
	v2ID        uint32 = 0x7109871a
	v3ID        uint32 = 0xf05368c0
	magic              = "APK Sig Block 42"
	eocdSig            = 0x06054b50
	eocdMinSize        = 22
)

// Errors.
var (
	ErrNoEOCD         = errors.New("not a ZIP file: end of central directory not found")
	ErrNoSigningBlock = errors.New("APK has no v2/v3 signing block (sign it with apksigner first)")
)

type pair struct {
	id    uint32
	value []byte
}

type layout struct {
	data       []byte
	blockStart int64 // offset of the signing block's first size field
	cdOffset   int64
	eocdOffset int64
	pairs      []pair
}

func parse(data []byte) (*layout, error) {
	eocd := findEOCD(data)
	if eocd < 0 {
		return nil, ErrNoEOCD
	}
	cd := int64(binary.LittleEndian.Uint32(data[eocd+16:]))
	if cd < 32 || cd > eocd {
		return nil, ErrNoSigningBlock
	}
	if string(data[cd-16:cd]) != magic {
		return nil, ErrNoSigningBlock
	}
	size := int64(binary.LittleEndian.Uint64(data[cd-24:]))
	start := cd - size - 8
	if start < 0 || int64(binary.LittleEndian.Uint64(data[start:])) != size {
		return nil, fmt.Errorf("corrupt signing block sizes")
	}
	l := &layout{data: data, blockStart: start, cdOffset: cd, eocdOffset: eocd}
	p := start + 8
	end := cd - 24
	for p < end {
		if end-p < 12 {
			return nil, fmt.Errorf("corrupt signing block pair at %d", p)
		}
		n := int64(binary.LittleEndian.Uint64(data[p:]))
		if n < 4 || p+8+n > end {
			return nil, fmt.Errorf("corrupt signing block pair length at %d", p)
		}
		id := binary.LittleEndian.Uint32(data[p+8:])
		l.pairs = append(l.pairs, pair{id: id, value: data[p+12 : p+8+n]})
		p += 8 + n
	}
	hasSig := false
	for _, pr := range l.pairs {
		if pr.id == v2ID || pr.id == v3ID {
			hasSig = true
		}
	}
	if !hasSig {
		return nil, ErrNoSigningBlock
	}
	return l, nil
}

func findEOCD(data []byte) int64 {
	if len(data) < eocdMinSize {
		return -1
	}
	maxBack := min(len(data)-eocdMinSize, 0xffff)
	for back := 0; back <= maxBack; back++ {
		i := len(data) - eocdMinSize - back
		if binary.LittleEndian.Uint32(data[i:]) == eocdSig &&
			int(binary.LittleEndian.Uint16(data[i+20:])) == back {
			return int64(i)
		}
	}
	return -1
}

// Read returns the stamped configuration, or nil if there is none.
func Read(data []byte) ([]byte, error) {
	l, err := parse(data)
	if err != nil {
		return nil, err
	}
	for _, p := range l.pairs {
		if p.id == ConfigID {
			return append([]byte(nil), p.value...), nil
		}
	}
	return nil, nil
}

// Stamp returns a copy of apk with config stored in the signing block,
// replacing any earlier stamp.
func Stamp(apk, config []byte) ([]byte, error) {
	if len(config) > MaxConfigSize {
		return nil, fmt.Errorf("config is %d bytes; the limit is %d", len(config), MaxConfigSize)
	}
	l, err := parse(apk)
	if err != nil {
		return nil, err
	}
	hadPadding := false
	var kept []pair
	for _, p := range l.pairs {
		switch p.id {
		case ConfigID:
		case paddingID:
			hadPadding = true
		default:
			kept = append(kept, p)
		}
	}
	kept = append(kept, pair{id: ConfigID, value: config})

	var body bytes.Buffer
	writePair := func(p pair) {
		_ = binary.Write(&body, binary.LittleEndian, uint64(len(p.value)+4))
		_ = binary.Write(&body, binary.LittleEndian, p.id)
		body.Write(p.value)
	}
	for _, p := range kept {
		writePair(p)
	}
	if hadPadding {
		// Total block = 8 (size) + pairs + 8 (size) + 16 (magic); pad to 4096.
		total := int64(8 + body.Len() + 24)
		if rem := total % 4096; rem != 0 {
			pad := 4096 - rem
			if pad < 12 {
				pad += 4096
			}
			writePair(pair{id: paddingID, value: make([]byte, pad-12)})
		}
	}
	size := uint64(body.Len() + 24)

	var out bytes.Buffer
	out.Grow(len(apk) + len(config) + 4096)
	out.Write(apk[:l.blockStart])
	_ = binary.Write(&out, binary.LittleEndian, size)
	out.Write(body.Bytes())
	_ = binary.Write(&out, binary.LittleEndian, size)
	out.WriteString(magic)
	newCD := int64(out.Len())
	out.Write(apk[l.cdOffset:])
	res := out.Bytes()
	newEOCD := newCD + (l.eocdOffset - l.cdOffset)
	if newCD > 0xffffffff {
		return nil, errors.New("APK too large for ZIP32")
	}
	binary.LittleEndian.PutUint32(res[newEOCD+16:], uint32(newCD))
	return res, nil
}

// StampFile reads src, stamps it and writes dst.
func StampFile(src, dst string, config []byte) error {
	in, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	out, err := Stamp(in, config)
	if err != nil {
		return err
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

