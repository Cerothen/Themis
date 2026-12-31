// Package policyspec loads the shared registries: policy settings, hardware
// features, permissions, notification services and built-in games.
//
// The YAML files in data/ are copies of the files under shared/, refreshed by
// `go generate`; a test fails if a copy is stale.
package policyspec

//go:generate cp ../../../shared/policy/settings.yaml data/settings.yaml
//go:generate cp ../../../shared/policy/examples.yaml data/examples.yaml
//go:generate cp ../../../shared/hardware/features.yaml data/hardware.yaml
//go:generate cp ../../../shared/permissions.yaml data/permissions.yaml
//go:generate cp ../../../shared/notify/services.yaml data/notify.yaml
//go:generate cp ../../../shared/notify/texts.yaml data/notify-texts.yaml
//go:generate cp ../../../shared/games/registry.yaml data/games.yaml
//go:generate sh -c "rm -rf data/templates && cp -r ../../../shared/policy/templates data/templates"
