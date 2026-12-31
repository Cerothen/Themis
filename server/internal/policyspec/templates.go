package policyspec

import (
	"io/fs"
	"path"
	"sort"
)

// Item is a building block or a link in a Document, with the field names of
// the API. Links name what they point to instead of giving its id.
type Item = map[string]any

// Document is a policy as a file: a starter template (shared/policy/templates)
// or an export. Import creates the building blocks that do not exist yet.
type Document struct {
	ID       string         `yaml:"-"`
	Name     string         `yaml:"name"`
	Kind     string         `yaml:"kind"`
	OS       string         `yaml:"os,omitempty"`
	Note     string         `yaml:"note,omitempty"`
	Color    string         `yaml:"color,omitempty"`
	Settings map[string]any `yaml:"settings"`
	// Triggers say when the policy applies, as in the API; left out: always.
	Triggers Item `yaml:"triggers,omitempty"`
	// Items are the policy's links in order: kind, name, action, limitMinutes.
	// When left out, every schedule in the document is linked.
	Items []Item `yaml:"items,omitempty"`

	SoftwareGroups []Item `yaml:"softwareGroups,omitempty"`
	HardwareGroups []Item `yaml:"hardwareGroups,omitempty"`
	WifiGroups     []Item `yaml:"wifiGroups,omitempty"`
	DomainGroups   []Item `yaml:"domainGroups,omitempty"`
	PhoneGroups    []Item `yaml:"phoneGroups,omitempty"`
	Places         []Item `yaml:"places,omitempty"`
	Schedules      []Item `yaml:"schedules,omitempty"`
	Holidays       []Item `yaml:"holidays,omitempty"`
	Earnings       []Item `yaml:"earnings,omitempty"`
	GameGroups     []Item `yaml:"gameGroups,omitempty"`
}

// Templates returns the starter templates sorted by id, those that always apply first.
func Templates() ([]Document, error) {
	names, err := fs.Glob(files, "data/templates/*.yaml")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	var out []Document
	for _, n := range names {
		var t Document
		if err := decode("templates/"+path.Base(n), &t); err != nil {
			return nil, err
		}
		t.ID = path.Base(n)[:len(path.Base(n))-len(".yaml")]
		out = append(out, t)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Triggers == nil && out[j].Triggers != nil })
	return out, nil
}
