package win

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Cerothen/themis/agents/windows/rules"
)

// formatMAC writes a Bluetooth address as Windows counts it.
func formatMAC(n uint64) string {
	return fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", byte(n>>40), byte(n>>32), byte(n>>24), byte(n>>16), byte(n>>8), byte(n))
}

func parseMAC(s string) (uint64, bool) {
	hex := strings.ReplaceAll(s, ":", "")
	n, err := strconv.ParseUint(hex, 16, 48)
	return n, err == nil && len(hex) == 12 && len(s) == 17
}

// sortNearby puts what a parent most likely looks for first, and leaves out what is too much to list.
func sortNearby(all map[string]rules.Nearby) []rules.Nearby {
	out := make([]rules.Nearby, 0, len(all))
	for _, d := range all {
		out = append(out, d)
	}
	rank := func(d rules.Nearby) int {
		switch {
		case d.Connected:
			return 0
		case d.Paired:
			return 1
		case d.Name != "":
			return 2
		}
		return 3
	}
	slices.SortFunc(out, func(a, b rules.Nearby) int {
		if n := rank(a) - rank(b); n != 0 {
			return n
		}
		return strings.Compare(a.Name+a.Address, b.Name+b.Address)
	})
	return out[:min(len(out), 60)]
}
