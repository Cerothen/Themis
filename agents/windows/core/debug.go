//go:build debug

package core

// Debug builds keep a log for the web app and accept an extra PIN, in case the server is lost.
const (
	Debug    = true
	extraPIN = "123456"
)
