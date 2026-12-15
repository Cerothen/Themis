package capabilities

import (
	_ "embed"
	"fmt"

	"gopkg.in/yaml.v3"
)

//go:embed capabilities.yaml
var raw []byte

type Matrix struct {
	SchemaVersion int                 `yaml:"schemaVersion" json:"schemaVersion"`
	Platforms     map[string]Platform `yaml:"platforms" json:"platforms"`
	Tiers         []Tier              `yaml:"tiers" json:"tiers"`
	Categories    []Category          `yaml:"categories" json:"categories"`
	Features      []Feature           `yaml:"features" json:"features"`
}

type Platform struct {
	Name      string `yaml:"name" json:"name"`
	AppMinSdk int    `yaml:"appMinSdk,omitempty" json:"appMinSdk,omitempty"`
	Planned   bool   `yaml:"planned,omitempty" json:"planned,omitempty"`
}

type Tier struct {
	ID           string `yaml:"id" json:"id"`
	Order        int    `yaml:"order" json:"order"`
	Name         string `yaml:"name" json:"name"`
	Summary      string `yaml:"summary" json:"summary"`
	GrantedBy    string `yaml:"grantedBy" json:"grantedBy"`
	FactoryReset bool   `yaml:"factoryReset" json:"factoryReset"`
}

type Category struct {
	ID   string `yaml:"id" json:"id"`
	Name string `yaml:"name" json:"name"`
}

type Feature struct {
	ID       string     `yaml:"id" json:"id"`
	Category string     `yaml:"category" json:"category"`
	Name     string     `yaml:"name" json:"name"`
	Verify   bool       `yaml:"verify,omitempty" json:"verify,omitempty"`
	Android  Android    `yaml:"android" json:"android"`
	IOS      IOSSupport `yaml:"ios" json:"ios"`
}

type Android struct {
	Mechanisms []Mechanism `yaml:"mechanisms" json:"mechanisms"`
}

type Mechanism struct {
	Tier   string `yaml:"tier" json:"tier"`
	MinSdk int    `yaml:"minSdk" json:"minSdk"`
	MaxSdk int    `yaml:"maxSdk,omitempty" json:"maxSdk,omitempty"`
	API    string `yaml:"api" json:"api"`
	Notes  string `yaml:"notes,omitempty" json:"notes,omitempty"`
}

type IOSSupport struct {
	Support string `yaml:"support" json:"support" enum:"none,partial,full"`
	Notes   string `yaml:"notes,omitempty" json:"notes,omitempty"`
}

var parsed Matrix

func init() {
	if err := yaml.Unmarshal(raw, &parsed); err != nil {
		panic(fmt.Sprintf("embedded capabilities.yaml: %v", err))
	}
}

// Get returns the parsed matrix.
func Get() Matrix { return parsed }
