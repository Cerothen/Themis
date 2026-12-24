package terminal

import "testing"

func TestPrompt(t *testing.T) {
	for _, c := range [][3]string{
		{"Themis", "Kitchen tablet", "themis@Kitchen-tablet"},
		{"Our Family", "Zoë's Tab (old)", "our-family@Zoë-s-Tab-old"},
		{"", "$(reboot)`'\"!\n\x1b[2J", "admin@reboot-2J"},
		{"Themis", " 🙂 ", "themis@device"},
		{"T", "a234567890123456789012345678 bcdef", "t@a234567890123456789012345678-b"},
	} {
		if got := Prompt(c[0], c[1]); got != c[2] {
			t.Errorf("%q %q: %q, want %q", c[0], c[1], got, c[2])
		}
	}
}
