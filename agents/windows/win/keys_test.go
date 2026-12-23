package win

import (
	"slices"
	"testing"
)

func TestChord(t *testing.T) {
	for _, c := range []struct {
		key  string
		mods []string
		want []uint16
	}{
		{"enter", nil, []uint16{0x0d}},
		{"escape", []string{"shift", "ctrl"}, []uint16{0x11, 0x10, 0x1b}},
		{"c", []string{"ctrl"}, []uint16{0x11, 'C'}},
		{"7", nil, []uint16{'7'}},
		{"left", []string{"alt"}, []uint16{0x12, 0x25 | extended}},
		{"nonsense", []string{"ctrl"}, nil},
		{"", nil, nil},
	} {
		if got := chord(c.key, c.mods); !slices.Equal(got, c.want) {
			t.Errorf("%v+%s: %v, want %v", c.mods, c.key, got, c.want)
		}
	}
	if !attention("delete", []string{"alt", "ctrl"}) || attention("delete", []string{"ctrl"}) || attention("end", []string{"alt", "ctrl"}) {
		t.Error("Control, Alt and Delete is not told apart")
	}
}
