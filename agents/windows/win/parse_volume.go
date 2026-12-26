package win

import "strings"

// headphones reports whether an output is worn on the ears: by the shape Windows gives it, or by
// its connection, as everything on Bluetooth counts as headphones.
func headphones(shape uint32, bus string) bool {
	const phones, headset, handset = 3, 5, 6 // EndpointFormFactor
	return shape == phones || shape == headset || shape == handset || strings.HasPrefix(strings.ToUpper(bus), "BTH")
}
