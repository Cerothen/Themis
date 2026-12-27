package rules

import "testing"

func TestRadios(t *testing.T) {
	set := func(settings map[string]any) Radios { return child(settings, Segment{}).Children[0].Radios() }
	if r := set(map[string]any{"hardware.bluetooth_power": "free", "wifi.keep_on": false}); r != set(nil) || r != (Radios{}) {
		t.Errorf("nothing is wanted: %+v", r)
	}
	if r := set(map[string]any{"hardware.bluetooth_power": "off", "wifi.keep_on": true}); r != (Radios{true, "off"}) {
		t.Errorf("Wi-Fi on and Bluetooth off: %+v", r)
	}
}
