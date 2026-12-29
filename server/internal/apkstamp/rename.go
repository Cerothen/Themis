package apkstamp

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strings"
	"unicode/utf16"
)

// ErrNotAgent means the APK is an app, but not one that can manage a device.
var ErrNotAgent = errors.New("this is not the device app: it can't be made a device administrator")

var packageName = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)

// ValidPackage reports whether name can be an Android app's id, in lower case.
func ValidPackage(name string) bool { return len(name) <= 100 && packageName.MatchString(name) }

// Chunk types of Android's binary XML and resource table (ResourceTypes.h).
const (
	chunkStrings      = 0x0001
	chunkTable        = 0x0002
	chunkXML          = 0x0003
	chunkElementStart = 0x0102
	chunkTablePackage = 0x0200

	stringsUTF8 = 1 << 8
	typeString  = 0x03
	noString    = 0xffffffff
)

const deviceAdmin = "android.permission.BIND_DEVICE_ADMIN"

// maxEntry bounds what is unpacked into memory: a few kilobytes can become gigabytes.
const maxEntry = 64 << 20

var errManifest = errors.New("the app's manifest can't be read")

// Rename returns a copy of the device app under another app id, without a signature: Sign it
// afterwards. Only the names Android derives from the id change (the app's own permissions and
// its providers); class names stay, so its components keep their names.
func Rename(apk []byte, to string) ([]byte, error) {
	if !ValidPackage(to) {
		return nil, fmt.Errorf("%q can't be the id of an app", to)
	}
	zr, err := zip.NewReader(bytes.NewReader(apk), int64(len(apk)))
	if err != nil {
		return nil, err
	}
	manifest, err := zr.Open("AndroidManifest.xml")
	if err != nil {
		return nil, errManifest
	}
	raw, err := io.ReadAll(io.LimitReader(manifest, maxEntry))
	_ = manifest.Close()
	if err != nil {
		return nil, err
	}
	raw, from, err := renameManifest(raw, to)
	if err != nil {
		return nil, err
	}

	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		switch {
		case f.Name == "AndroidManifest.xml":
			err = writeEntry(zw, &out, f, raw)
		case f.Name == "resources.arsc":
			var table []byte
			if table, err = readEntry(f); err == nil {
				renameTable(table, from, to)
				err = writeEntry(zw, &out, f, table)
			}
		case jarSignature(f.Name):
		default:
			err = copyEntry(zw, &out, f)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// jarSignature reports whether an entry belongs to the old signature scheme, which a changed
// manifest breaks.
func jarSignature(name string) bool {
	if path.Dir(name) != "META-INF" {
		return false
	}
	switch path.Ext(name) {
	case ".SF", ".RSA", ".DSA", ".EC":
		return true
	}
	return name == "META-INF/MANIFEST.MF"
}

func readEntry(f *zip.File) ([]byte, error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, maxEntry+1))
	if len(b) > maxEntry {
		return nil, errors.New("too large")
	}
	return b, err
}

// align pads an entry that is stored as it is, so that Android can map it from the file.
func align(zw *zip.Writer, out *bytes.Buffer, h *zip.FileHeader) error {
	h.Extra = nil
	if h.Method != zip.Store || strings.HasSuffix(h.Name, "/") {
		return nil
	}
	if err := zw.Flush(); err != nil {
		return err
	}
	to := 4
	if strings.HasSuffix(h.Name, ".so") {
		to = 16384
	}
	const fixed = 6 // id, size and the alignment itself
	at := out.Len() + 30 + len(h.Name) + fixed
	pad := (to - at%to) % to
	h.Extra = binary.LittleEndian.AppendUint16(nil, 0xd935)
	h.Extra = binary.LittleEndian.AppendUint16(h.Extra, uint16(2+pad))
	h.Extra = binary.LittleEndian.AppendUint16(h.Extra, uint16(to))
	h.Extra = append(h.Extra, make([]byte, pad)...)
	return nil
}

func copyEntry(zw *zip.Writer, out *bytes.Buffer, f *zip.File) error {
	h := f.FileHeader
	h.Flags &^= 0x8 // sizes go in front of the data
	if err := align(zw, out, &h); err != nil {
		return err
	}
	w, err := zw.CreateRaw(&h)
	if err != nil {
		return err
	}
	r, err := f.OpenRaw()
	if err != nil {
		return err
	}
	_, err = io.Copy(w, r)
	return err
}

func writeEntry(zw *zip.Writer, out *bytes.Buffer, f *zip.File, data []byte) error {
	// Packed apart, because a raw entry takes its sizes and checksum in front.
	var packed bytes.Buffer
	one := zip.NewWriter(&packed)
	w, err := one.CreateHeader(&zip.FileHeader{Name: f.Name, Method: f.Method})
	if err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		return err
	}
	if err := one.Close(); err != nil {
		return err
	}
	r, err := zip.NewReader(bytes.NewReader(packed.Bytes()), int64(packed.Len()))
	if err != nil {
		return err
	}
	e := r.File[0]
	e.Modified, e.ModifiedDate, e.ModifiedTime, e.ExternalAttrs, e.CreatorVersion = f.Modified, f.ModifiedDate, f.ModifiedTime, f.ExternalAttrs, f.CreatorVersion //nolint:staticcheck // the raw fields are what is written
	return copyEntry(zw, out, e)
}

// chunk is the header of a piece of a binary resource file.
type chunk struct {
	kind, header uint16
	size         uint32
}

func chunkAt(b []byte, at int) (chunk, bool) {
	if at < 0 || at+8 > len(b) {
		return chunk{}, false
	}
	c := chunk{binary.LittleEndian.Uint16(b[at:]), binary.LittleEndian.Uint16(b[at+2:]), binary.LittleEndian.Uint32(b[at+4:])}
	return c, c.header >= 8 && uint64(c.size) >= uint64(c.header) && uint64(at)+uint64(c.size) <= uint64(len(b))
}

// attribute is one attribute of an element: where it is, and its text.
type attribute struct {
	at    int
	name  string
	value string
}

// renameManifest gives a compiled manifest another package name and returns the old one too.
func renameManifest(b []byte, to string) (out []byte, from string, err error) {
	root, ok := chunkAt(b, 0)
	if !ok || root.kind != chunkXML || int(root.size) != len(b) {
		return nil, "", errManifest
	}
	poolAt := int(root.header)
	pool, ok := chunkAt(b, poolAt)
	if !ok || pool.kind != chunkStrings {
		return nil, "", errManifest
	}
	texts, err := readStrings(b[poolAt : poolAt+int(pool.size)])
	if err != nil {
		return nil, "", err
	}
	text := func(i uint32) string {
		if int64(i) < int64(len(texts)) {
			return texts[i]
		}
		return ""
	}
	type element struct {
		name  string
		attrs []attribute
	}
	var elements []element
	admin := false
	for at := poolAt + int(pool.size); at < len(b); {
		c, ok := chunkAt(b, at)
		if !ok {
			return nil, "", errManifest
		}
		if c.kind == chunkElementStart {
			if int(c.size) < int(c.header)+20 {
				return nil, "", errManifest
			}
			ext := at + int(c.header)
			e := element{name: text(binary.LittleEndian.Uint32(b[ext+4:]))}
			start, size, n := int(binary.LittleEndian.Uint16(b[ext+8:])), int(binary.LittleEndian.Uint16(b[ext+10:])), int(binary.LittleEndian.Uint16(b[ext+12:]))
			if n > 0 && (size < 20 || ext+start+n*size > at+int(c.size)) {
				return nil, "", errManifest
			}
			for i := range n {
				a := ext + start + i*size
				if b[a+15] != typeString {
					continue
				}
				e.attrs = append(e.attrs, attribute{at: a, name: text(binary.LittleEndian.Uint32(b[a+4:])), value: text(binary.LittleEndian.Uint32(b[a+16:]))})
			}
			elements = append(elements, e)
		}
		at += int(c.size)
	}
	own := map[string]bool{}
	for _, e := range elements {
		for _, a := range e.attrs {
			switch {
			case e.name == "manifest" && a.name == "package":
				from = a.value
			case e.name == "permission" && a.name == "name":
				own[a.value] = true
			case e.name == "receiver" && a.name == "permission" && a.value == deviceAdmin:
				admin = true
			}
		}
	}
	if from == "" {
		return nil, "", errManifest
	}
	if !admin {
		return nil, "", ErrNotAgent
	}

	added := map[string]uint32{}
	var more []string
	out = bytes.Clone(b)
	set := func(a attribute, v string) {
		if v == a.value {
			return
		}
		i, ok := added[v]
		if !ok {
			i = uint32(len(texts) + len(more))
			added[v] = i
			more = append(more, v)
		}
		if binary.LittleEndian.Uint32(out[a.at+8:]) != noString {
			binary.LittleEndian.PutUint32(out[a.at+8:], i)
		}
		binary.LittleEndian.PutUint32(out[a.at+16:], i)
	}
	moved := func(v string) string {
		if rest, ok := strings.CutPrefix(v, from+"."); ok {
			return to + "." + rest
		}
		return v
	}
	for _, e := range elements {
		for _, a := range e.attrs {
			switch {
			case e.name == "manifest" && a.name == "package":
				set(a, to)
			case own[a.value] && (a.name == "name" || strings.HasSuffix(strings.ToLower(a.name), "permission")):
				set(a, moved(a.value))
			case a.name == "authorities":
				names := strings.Split(a.value, ";")
				for i := range names {
					names[i] = moved(names[i])
				}
				set(a, strings.Join(names, ";"))
			case classAttribute(e.name, a.name) && strings.HasPrefix(a.value, "."):
				// A short class name counts from the app id, which no longer is the classes' package.
				set(a, from+a.value)
			}
		}
	}
	if len(more) == 0 {
		return out, from, nil
	}
	grown, err := addStrings(b[poolAt:poolAt+int(pool.size)], more)
	if err != nil {
		return nil, "", err
	}
	out = concat(out[:poolAt], grown, out[poolAt+int(pool.size):])
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)))
	return out, from, nil
}

func classAttribute(element, attr string) bool {
	switch element {
	case "application", "activity", "service", "receiver", "provider":
		return attr == "name" || attr == "backupAgent" || attr == "appComponentFactory"
	case "activity-alias":
		return attr == "name" || attr == "targetActivity"
	}
	return false
}

// readStrings reads a string pool.
func readStrings(b []byte) ([]string, error) {
	if len(b) < 28 {
		return nil, errManifest
	}
	n, flags, start := int(binary.LittleEndian.Uint32(b[8:])), binary.LittleEndian.Uint32(b[16:]), int(binary.LittleEndian.Uint32(b[20:]))
	head := int(binary.LittleEndian.Uint16(b[2:]))
	if n < 0 || head+4*n > len(b) || start > len(b) {
		return nil, errManifest
	}
	out := make([]string, n)
	for i := range n {
		at := start + int(binary.LittleEndian.Uint32(b[head+4*i:]))
		if at < 0 || at+4 > len(b) {
			return nil, errManifest
		}
		var ok bool
		if flags&stringsUTF8 != 0 {
			out[i], ok = utf8At(b[at:])
		} else {
			out[i], ok = utf16At(b[at:])
		}
		if !ok {
			return nil, errManifest
		}
	}
	return out, nil
}

func utf8At(b []byte) (string, bool) {
	size := func() (int, bool) {
		if len(b) < 2 {
			return 0, false
		}
		n := int(b[0])
		if n&0x80 == 0 {
			b = b[1:]
			return n, true
		}
		n = n&0x7f<<8 | int(b[1])
		b = b[2:]
		return n, true
	}
	if _, ok := size(); !ok {
		return "", false
	}
	n, ok := size()
	if !ok || n > len(b) {
		return "", false
	}
	return string(b[:n]), true
}

func utf16At(b []byte) (string, bool) {
	n := int(binary.LittleEndian.Uint16(b))
	b = b[2:]
	if n&0x8000 != 0 {
		n = n&0x7fff<<16 | int(binary.LittleEndian.Uint16(b))
		b = b[2:]
	}
	if 2*n > len(b) {
		return "", false
	}
	u := make([]uint16, n)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return string(utf16.Decode(u)), true
}

// addStrings puts more plain strings at the end of a pool, which leaves every number in use valid.
func addStrings(b []byte, more []string) ([]byte, error) {
	head := int(binary.LittleEndian.Uint16(b[2:]))
	n, styles, flags := int(binary.LittleEndian.Uint32(b[8:])), int(binary.LittleEndian.Uint32(b[12:])), binary.LittleEndian.Uint32(b[16:])
	start := int(binary.LittleEndian.Uint32(b[20:]))
	if styles != 0 {
		// Styled text is numbered from the front of the pool; manifests have none.
		return nil, errManifest
	}
	data := bytes.Clone(b[start:])
	offsets := bytes.Clone(b[head : head+4*n])
	for _, s := range more {
		offsets = append(offsets, u32(uint32(len(data)))...)
		if flags&stringsUTF8 != 0 {
			if len(s) > 0x7f {
				return nil, errManifest
			}
			data = append(data, byte(len(s)), byte(len(s)))
			data = append(append(data, s...), 0)
		} else {
			u := utf16.Encode([]rune(s))
			data = binary.LittleEndian.AppendUint16(data, uint16(len(u)))
			for _, c := range append(u, 0) {
				data = binary.LittleEndian.AppendUint16(data, c)
			}
		}
	}
	for len(data)%4 != 0 {
		data = append(data, 0)
	}
	out := concat(b[:head], offsets, data)
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)))
	binary.LittleEndian.PutUint32(out[8:], uint32(n+len(more)))
	binary.LittleEndian.PutUint32(out[16:], flags&^1) // no longer sorted
	binary.LittleEndian.PutUint32(out[20:], uint32(head+len(offsets)))
	return out, nil
}

// renameTable changes the package name in the resource table, in place, so that looking up a
// resource by the app's name goes on working.
func renameTable(b []byte, from, to string) {
	root, ok := chunkAt(b, 0)
	if !ok || root.kind != chunkTable {
		return
	}
	for at := int(root.header); at < len(b); {
		c, ok := chunkAt(b, at)
		if !ok {
			return
		}
		const field = 256 // 128 UTF-16 characters
		if c.kind == chunkTablePackage && int(c.header) >= 12+field {
			name := b[at+12 : at+12+field]
			u := make([]uint16, 0, field/2)
			for i := 0; i < field; i += 2 {
				v := binary.LittleEndian.Uint16(name[i:])
				if v == 0 {
					break
				}
				u = append(u, v)
			}
			if string(utf16.Decode(u)) == from {
				clear(name)
				for i, v := range utf16.Encode([]rune(to)) {
					binary.LittleEndian.PutUint16(name[2*i:], v)
				}
			}
		}
		at += int(c.size)
	}
}
