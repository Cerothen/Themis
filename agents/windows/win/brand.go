// Package win is the Windows side of the agent: a service that enforces the rules, a helper in each
// signed-in account that shows the pages, and the installer. See docs/spec/platforms.md.
package win

// The names people see. A build for another product changes them here.
const (
	Product     = "Themis"
	serviceName = "ThemisAgent"
	exeName     = "themis-agent.exe"
)
