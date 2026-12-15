// Package capabilities serves the shared capability matrix.
//
// capabilities.yaml here is a copy of shared/capabilities/capabilities.yaml,
// refreshed by `go generate`; a test fails if the copy is stale.
package capabilities

//go:generate cp ../../../shared/capabilities/capabilities.yaml capabilities.yaml
