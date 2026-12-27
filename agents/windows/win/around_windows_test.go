package win

import (
	"log/slog"
	"testing"
	"unsafe"

	"github.com/Cerothen/themis/agents/windows/rules"
)

// Asking Windows must do no harm on a computer without a radio, however often.
func TestAround(t *testing.T) {
	h := &host{log: slog.Default()}
	for range 20 {
		if s := h.Around(rules.Kinds); s.Wifi != nil && s.Wifi.Name == "" {
			t.Errorf("a Wi-Fi without a name: %+v", s.Wifi)
		}
	}
	t.Logf("%+v", h.Around(rules.Kinds))
	for _, n := range h.Networks() {
		if _, ok := parseMAC(n.Address); !ok || n.Name == "" {
			t.Errorf("a network without a name or address: %+v", n)
		}
	}
	if size := unsafe.Sizeof(bss{}); size != 360 {
		t.Errorf("WLAN_BSS_ENTRY has 360 bytes, not %d", size)
	}
	if said, err := wifiOn(); err != nil {
		t.Errorf("Wi-Fi: %q, %v", said, err)
	}
	if hasBluetooth() {
		return
	}
	if got := h.Search([]rules.Trigger{{Kind: rules.BluetoothSeen, Address: "00:11:22:33:44:55"}}); got != nil {
		t.Errorf("found %+v without Bluetooth", got)
	}
	if _, err := h.Everything(); err == nil {
		t.Error("searched without Bluetooth")
	}
	if answers(0x001122334455) {
		t.Error("nobody can have answered")
	}
	for range 5 {
		if said, err := bluetoothTo(true); said != "" {
			t.Errorf("turned on without Bluetooth: %q, %v", said, err)
		}
	}
	stop := h.advertised(func(rules.Nearby) {})
	stop()
}
