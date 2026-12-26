package rules

import "testing"

func TestVolume(t *testing.T) {
	set := func(settings map[string]any) *Volume { return child(settings, Segment{}).Children[0].Volume() }
	if set(nil) != nil || set(map[string]any{"device.volume_speaker_max": 100.0, "device.volume_headphones_max": 100.0}) != nil {
		t.Error("a limit that no policy wants")
	}
	v := set(map[string]any{"device.volume_headphones_max": 40.0})
	if v == nil || v.Highest(true) != 0.4 || v.Highest(false) != 1 {
		t.Errorf("40 %% on headphones: %+v", v)
	}
}
