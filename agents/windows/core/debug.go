//go:build debug

package core

// Debug builds accept an extra PIN, in case the server is lost.
const (
	Debug    = true
	extraPIN = "123456"
)
