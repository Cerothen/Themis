package rules

// Radios says whether Wi-Fi has to stay on, and Bluetooth "on", "off" or, when empty, as people like
// it. Android has the same in Radios.kt.
type Radios struct {
	WifiOn    bool
	Bluetooth string
}

// Radios is what the policies want.
func (c *Child) Radios() Radios {
	r := Radios{WifiOn: c.Flag("wifi.keep_on", false)}
	if b := c.Text("hardware.bluetooth_power", ""); b == "on" || b == "off" {
		r.Bluetooth = b
	}
	return r
}
