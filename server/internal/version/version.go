// Package version holds build information set with -ldflags at release time.
package version

// Set with: -ldflags "-X github.com/Cerothen/themis/server/internal/version.Version=s26.12.142002"
var (
	Version = "s0.0.0-dev"
	Commit  = "unknown"
	BuiltAt = "unknown"
)
