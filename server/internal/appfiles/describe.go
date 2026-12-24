package appfiles

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"io"
	"strings"
	"unicode/utf16"
)

// maxResources bounds how much of a program is read to find its version.
const maxResources = 64 << 20

// describe reads the product name and version a Windows program states in its version resource;
// what it doesn't state is empty.
func describe(file string) (product, version string) {
	f, err := pe.Open(file)
	if err != nil {
		return "", ""
	}
	defer f.Close()
	s := f.Section(".rsrc")
	if s == nil {
		return "", ""
	}
	b, _ := io.ReadAll(io.LimitReader(s.Open(), maxResources))
	// Look only behind the resource's own name: the words also occur in other texts.
	at := bytes.Index(b, wide("VS_VERSION_INFO\x00"))
	if at < 0 {
		return "", ""
	}
	b = b[at:]
	if version = value(b, "ProductVersion"); version == "" {
		version = value(b, "FileVersion")
	}
	return value(b, "ProductName"), version
}

func wide(s string) []byte {
	var out []byte
	for _, c := range utf16.Encode([]rune(s)) {
		out = binary.LittleEndian.AppendUint16(out, c)
	}
	return out
}

// value is the text after a key of the version resource. The two are apart by up to one empty character.
func value(b []byte, key string) string {
	k := wide(key + "\x00")
	at := bytes.Index(b, k)
	// The length of the text stands two numbers before the key.
	if at < 4 || binary.LittleEndian.Uint16(b[at-4:]) == 0 {
		return ""
	}
	b = b[at+len(k):]
	if len(b) >= 2 && b[0] == 0 && b[1] == 0 {
		b = b[2:]
	}
	var text []uint16
	for len(b) >= 2 && len(text) < 200 {
		c := binary.LittleEndian.Uint16(b)
		if c == 0 {
			break
		}
		text, b = append(text, c), b[2:]
	}
	return strings.TrimSpace(string(utf16.Decode(text)))
}
