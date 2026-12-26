package win

import "testing"

func TestHeadphones(t *testing.T) {
	for _, c := range []struct {
		shape uint32
		bus   string
		want  bool
	}{{1, "HDAUDIO", false}, {3, "HDAUDIO", true}, {5, "USB", true}, {1, "USB", false}, {1, "BTHENUM", true}, {1, "BthHFEnum", true}, {9, "HDAUDIO", false}, {10, "", false}} {
		if got := headphones(c.shape, c.bus); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}
