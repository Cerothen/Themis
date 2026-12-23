package win

import "slices"

// extended is set for keys that a keyboard has beside the letters, unlike the ones on the number block.
const extended = 0x100

var keyCodes = map[string]uint16{
	"enter": 0x0d, "tab": 0x09, "escape": 0x1b, "backspace": 0x08, "space": 0x20, "win": 0x5b | extended,
	"delete": 0x2e | extended, "insert": 0x2d | extended, "home": 0x24 | extended, "end": 0x23 | extended,
	"page_up": 0x21 | extended, "page_down": 0x22 | extended,
	"left": 0x25 | extended, "up": 0x26 | extended, "right": 0x27 | extended, "down": 0x28 | extended,
	"f1": 0x70, "f2": 0x71, "f3": 0x72, "f4": 0x73, "f5": 0x74, "f6": 0x75, "f7": 0x76, "f8": 0x77, "f9": 0x78, "f10": 0x79, "f11": 0x7a, "f12": 0x7b,
}

var modCodes = map[string]uint16{"ctrl": 0x11, "alt": 0x12, "shift": 0x10, "win": 0x5b | extended}

// chord is the keys to press in this order and to let go in reverse; nil when a name isn't known.
func chord(key string, mods []string) []uint16 {
	var out []uint16
	for _, m := range []string{"ctrl", "alt", "shift", "win"} {
		if slices.Contains(mods, m) {
			out = append(out, modCodes[m])
		}
	}
	code, ok := keyCodes[key]
	if !ok && len(key) == 1 {
		switch c := key[0]; {
		case c >= 'a' && c <= 'z':
			code, ok = uint16(c-'a'+'A'), true
		case c >= '0' && c <= '9':
			code, ok = uint16(c), true
		}
	}
	if !ok {
		return nil
	}
	return append(out, code)
}

// attention is Control, Alt and Delete, which Windows takes from no program but a service.
func attention(key string, mods []string) bool {
	return key == "delete" && slices.Contains(mods, "ctrl") && slices.Contains(mods, "alt")
}
