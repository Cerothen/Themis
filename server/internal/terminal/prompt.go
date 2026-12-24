package terminal

import (
	"strings"
	"unicode"
)

// Prompt is what stands before the folder in the shell's prompt, such as themis@Kitchen-tablet. Shells
// give some characters a meaning there, so only letters, digits and . _ - are left of the names.
func Prompt(product, device string) string {
	return strings.ToLower(word(product, "admin")) + "@" + word(device, "device")
}

func word(s, empty string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("._-", r)
	})
	r := []rune(strings.Join(parts, "-"))
	if len(r) > 30 {
		r = r[:30]
	}
	if s = strings.Trim(string(r), "-"); s == "" {
		return empty
	}
	return s
}
