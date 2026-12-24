package appfiles

import (
	"encoding/binary"
	"testing"
)

// block is one text of a version resource: its length, the length of the value, the type, the key and the value.
func block(key, text string) []byte {
	var b []byte
	n := 0
	if text != "" {
		n = len([]rune(text)) + 1
	}
	for _, v := range []int{0, n, 1} {
		b = binary.LittleEndian.AppendUint16(b, uint16(v))
	}
	b = append(b, wide(key+"\x00")...)
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	if text != "" {
		b = append(b, wide(text+"\x00")...)
	}
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

func TestValue(t *testing.T) {
	b := append(block("ProductName", "Käse Paint"), block("FileVersion", "")...)
	b = append(b, block("ProductVersion", "3.0.21")...)
	for k, want := range map[string]string{"ProductName": "Käse Paint", "ProductVersion": "3.0.21", "FileVersion": "", "Comments": ""} {
		if got := value(b, k); got != want {
			t.Errorf("%s: %q", k, got)
		}
	}
}
