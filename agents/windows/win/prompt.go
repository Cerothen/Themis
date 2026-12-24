package win

import (
	"regexp"
	"strings"
)

var promptName = regexp.MustCompile(`^[\p{L}\p{N}._-]+@[\p{L}\p{N}._-]+$`)

// promptScript gives PowerShell a prompt that starts with a symbol for its kind and an arrow:
// ⊞ ❯ themis@Study-PC:C:\ #. The name goes into the script, so anything but plain words is left out.
func promptScript(name string) string {
	if !promptName.MatchString(name) {
		name = "admin@device"
	}
	return strings.ReplaceAll(`function global:prompt {
  Write-Host "$([char]0x229E) " -NoNewline -ForegroundColor Cyan
  Write-Host "$([char]0x276F) NAME" -NoNewline -ForegroundColor Green
  ":$($executionContext.SessionState.Path.CurrentLocation) # "
}`, "NAME", name)
}
