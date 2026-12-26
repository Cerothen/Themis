package win

import (
	"testing"

	"github.com/Cerothen/themis/agents/windows/rules"
)

func TestBluetoothAddresses(t *testing.T) {
	n, ok := parseMAC("00:1a:7D:DA:71:13")
	if !ok || n != 0x001A7DDA7113 || formatMAC(n) != "00:1A:7D:DA:71:13" {
		t.Errorf("%x %v %s", n, ok, formatMAC(n))
	}
	for _, s := range []string{"", "Car", "00:1a:7D:DA:71", "00:1a:7D:DA:71:1g", "001A7DDA7113"} {
		if _, ok := parseMAC(s); ok {
			t.Errorf("%q isn't an address", s)
		}
	}
}

func TestNearbyOrder(t *testing.T) {
	got := sortNearby(map[string]rules.Nearby{"1": {Address: "1"}, "2": {Address: "2", Name: "Lamp"}, "3": {Address: "3", Name: "Headset", Paired: true}, "4": {Address: "4", Name: "Car", Paired: true, Connected: true}})
	for i, want := range []string{"4", "3", "2", "1"} {
		if got[i].Address != want {
			t.Errorf("%d: %+v", i, got[i])
		}
	}
}
