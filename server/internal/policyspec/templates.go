package policyspec

import (
	"io/fs"
	"path"
	"sort"
)

// TemplateWindow is a schedule window in a template; earning names an Earning in the template.
type TemplateWindow struct {
	Days           int    `yaml:"days" json:"days"`
	Start          string `yaml:"start" json:"start"`
	End            string `yaml:"end" json:"end"`
	Mode           string `yaml:"mode" json:"mode"`
	LimitMinutes   int    `yaml:"limitMinutes,omitempty" json:"limitMinutes,omitempty"`
	EarningAllowed bool   `yaml:"earningAllowed,omitempty" json:"earningAllowed,omitempty"`
	Earning        string `yaml:"earning,omitempty" json:"earning,omitempty"`
	AllowBank      bool   `yaml:"allowBank,omitempty" json:"allowBank,omitempty"`
}

// TemplateSchedule is a schedule in a template.
type TemplateSchedule struct {
	Name    string           `yaml:"name" json:"name"`
	Windows []TemplateWindow `yaml:"windows" json:"windows"`
}

// TemplateEarning is an Earning in a template.
type TemplateEarning struct {
	Name                string `yaml:"name" json:"name"`
	SecondsPerCorrect   int    `yaml:"secondsPerCorrect" json:"secondsPerCorrect"`
	MaxMinutesPerWindow int    `yaml:"maxMinutesPerWindow" json:"maxMinutesPerWindow"`
}

// Template is a starter policy (shared/policy/templates) and the shape of a
// policy export: linked primitives are named, and import creates the missing ones.
type Template struct {
	ID        string             `yaml:"-" json:"id"`
	Name      string             `yaml:"name" json:"name"`
	Kind      string             `yaml:"kind" json:"kind"`
	OS        string             `yaml:"os,omitempty" json:"os,omitempty"`
	Note      string             `yaml:"note,omitempty" json:"note,omitempty"`
	Settings  map[string]any     `yaml:"settings" json:"settings"`
	Schedules []TemplateSchedule `yaml:"schedules,omitempty" json:"schedules,omitempty"`
	Earnings  []TemplateEarning  `yaml:"earnings,omitempty" json:"earnings,omitempty"`
}

// Templates returns the starter templates sorted by id.
func Templates() ([]Template, error) {
	names, err := fs.Glob(files, "data/templates/*.yaml")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	var out []Template
	for _, n := range names {
		var t Template
		if err := decode("templates/"+path.Base(n), &t); err != nil {
			return nil, err
		}
		t.ID = path.Base(n)[:len(path.Base(n))-len(".yaml")]
		out = append(out, t)
	}
	return out, nil
}
