package policyspec

import (
	"bytes"
	"embed"
	"fmt"
	"slices"

	"gopkg.in/yaml.v3"
)

//go:embed data/*.yaml data/templates/*.yaml
var files embed.FS

// Tab is an editor tab that groups settings.
type Tab struct {
	ID    string `yaml:"id" json:"id"`
	Name  string `yaml:"name" json:"name"`
	Group string `yaml:"group,omitempty" json:"group,omitempty" doc:"Tabs with the same group share one main tab of the editor"`
	Short string `yaml:"short,omitempty" json:"short,omitempty" doc:"The tab's name inside its group, where it differs"`
}

// Option is one value of an enum setting.
type Option struct {
	Value string `yaml:"value" json:"value"`
	Name  string `yaml:"name" json:"name"`
}

// Setting is one scalar policy option. A key missing from a non-default policy
// means unset.
type Setting struct {
	Key     string   `yaml:"key" json:"key"`
	Tab     string   `yaml:"tab" json:"tab"`
	Section string   `yaml:"section" json:"section"`
	Name    string   `yaml:"name" json:"name"`
	Help    string   `yaml:"help,omitempty" json:"help,omitempty"`
	Type    string   `yaml:"type" json:"type"` // bool, int, enum, app or apps
	Options []Option `yaml:"options,omitempty" json:"options,omitempty"`
	Role    string   `yaml:"role,omitempty" json:"role,omitempty" doc:"Type app: which apps to offer; home are those that can be the home screen"`
	None    string   `yaml:"none,omitempty" json:"none,omitempty" doc:"Types app and apps: what an empty value means"`
	Min     *int     `yaml:"min,omitempty" json:"min,omitempty"`
	Max     *int     `yaml:"max,omitempty" json:"max,omitempty"`
	Unit    string   `yaml:"unit,omitempty" json:"unit,omitempty"`
	OS      []string `yaml:"os" json:"os"`
	Kinds   []string `yaml:"kinds,omitempty" json:"kinds,omitempty" doc:"The only kinds of policy that offer it: child or device; both when left out"`
	Default any      `yaml:"default" json:"default"` // one value, or a map per OS
	Feature string   `yaml:"feature,omitempty" json:"feature,omitempty"`
	Planned bool     `yaml:"planned,omitempty" json:"planned,omitempty"`
}

// In reports whether a kind of policy (child or device) offers the setting.
func (s Setting) In(kind string) bool { return len(s.Kinds) == 0 || slices.Contains(s.Kinds, kind) }

// DefaultFor is the value in the Default Device Policy of os.
func (s Setting) DefaultFor(os string) (any, bool) {
	if m, ok := s.Default.(map[string]any); ok {
		v, ok := m[os]
		return v, ok
	}
	for _, o := range s.OS {
		if o == os {
			return s.Default, true
		}
	}
	return nil, false
}

// HardwareFeature is one feature a hardware group can allow or block.
type HardwareFeature struct {
	ID      string `yaml:"id" json:"id"`
	OS      string `yaml:"os" json:"os"`
	Name    string `yaml:"name" json:"name"`
	Feature string `yaml:"feature" json:"feature"`
}

// Permission is one id in the permission catalogue.
type Permission struct {
	ID      string `yaml:"id" json:"id"`
	Group   string `yaml:"group" json:"group"`
	Applies string `yaml:"applies" json:"applies" enum:"child,device,server" doc:"What a group's allow or deny is about: only the children or devices linked to that group, or the whole server"`
	Name    string `yaml:"name" json:"name"`
}

// ServiceField is one input of a notification service form.
type ServiceField struct {
	ID       string `yaml:"id" json:"id"`
	Name     string `yaml:"name" json:"name"`
	Secret   bool   `yaml:"secret,omitempty" json:"secret,omitempty"`
	Optional bool   `yaml:"optional,omitempty" json:"optional,omitempty"`
	Kind     string `yaml:"kind,omitempty" json:"kind,omitempty"` // text (default), int or list
}

// Service is a notification service a target can use.
type Service struct {
	ID      string         `yaml:"id" json:"id"`
	Name    string         `yaml:"name" json:"name"`
	Library string         `yaml:"library" json:"library"`
	Fields  []ServiceField `yaml:"fields" json:"fields"`
}

// Event is something a notification target can subscribe to. Always events
// ignore quiet hours and minimum urgency.
type Event struct {
	ID     string `yaml:"id" json:"id"`
	Name   string `yaml:"name" json:"name"`
	Always bool   `yaml:"always,omitempty" json:"always,omitempty"`
}

// Text is one notification in one language; {name} marks a value.
type Text struct {
	Title string `yaml:"title"`
	Body  string `yaml:"body"`
}

// Plural is a count in one language; {n} is the number.
type Plural struct {
	One   string `yaml:"one"`
	Other string `yaml:"other"`
}

// NotifyTexts is what the server's notifications say, id to language to text.
type NotifyTexts struct {
	Version   int                          `yaml:"schemaVersion"`
	Languages []string                     `yaml:"languages"`
	Texts     map[string]map[string]Text   `yaml:"texts"`
	Words     map[string]map[string]string `yaml:"words"`
	Counts    map[string]map[string]Plural `yaml:"counts"`
}

// Game is a built-in game; Key is its folder in games/src/games.
type Game struct {
	Key       string `yaml:"key" json:"key"`
	Name      string `yaml:"name" json:"name"`
	Category  string `yaml:"category" json:"category"`
	GradeMin  int    `yaml:"gradeMin" json:"gradeMin"`
	GradeMax  int    `yaml:"gradeMax" json:"gradeMax"`
	FreeSkips bool   `yaml:"freeSkips" json:"freeSkips"`
}

// Spec is everything the registries define.
type Spec struct {
	Tabs        []Tab
	Settings    []Setting
	Hardware    []HardwareFeature
	Permissions []Permission
	Services    []Service
	Events      []Event
	NotifyTexts NotifyTexts
	Games       []Game
}

func decode(name string, out any) error {
	b, err := files.ReadFile("data/" + name)
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// Load parses every embedded registry, rejecting unknown fields.
func Load() (Spec, error) {
	var sp Spec
	var settings struct {
		Version  int       `yaml:"schemaVersion"`
		Tabs     []Tab     `yaml:"tabs"`
		Settings []Setting `yaml:"settings"`
	}
	var hw struct {
		Version  int               `yaml:"schemaVersion"`
		Features []HardwareFeature `yaml:"features"`
	}
	var perms struct {
		Permissions []Permission `yaml:"permissions"`
	}
	var notify struct {
		Version  int       `yaml:"schemaVersion"`
		Services []Service `yaml:"services"`
		Events   []Event   `yaml:"events"`
	}
	var games struct {
		Version int    `yaml:"schemaVersion"`
		Games   []Game `yaml:"games"`
	}
	for _, d := range []struct {
		file string
		out  any
	}{{"settings.yaml", &settings}, {"hardware.yaml", &hw}, {"permissions.yaml", &perms}, {"notify.yaml", &notify}, {"notify-texts.yaml", &sp.NotifyTexts}, {"games.yaml", &games}} {
		if err := decode(d.file, d.out); err != nil {
			return sp, err
		}
	}
	sp.Tabs, sp.Settings = settings.Tabs, settings.Settings
	sp.Hardware, sp.Permissions = hw.Features, perms.Permissions
	sp.Services, sp.Events, sp.Games = notify.Services, notify.Events, games.Games
	return sp, nil
}
