package win

import (
	"slices"
	"strings"
)

// servers splits a list of DNS servers from the registry, without our own.
func servers(list string) (out []string) {
	for _, s := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ' ' || r == 0 }) {
		if s != "127.0.0.1" && s != "::1" && !strings.HasPrefix(strings.ToLower(s), "fec0:") && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// pointed reports whether an adapter's own setting is our filter and nothing else.
func pointed(list, to string) bool { return strings.TrimSpace(list) == to }
