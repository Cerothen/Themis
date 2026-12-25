// Package games stores custom HTML5 game packages (.tar), checks them, serves them to tablets and
// to the sandboxed replay viewer, and keeps the session log that replays need.
package games

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
)

// Grades a package may support, youngest first.
var Grades = []string{"JK", "SK", "G1", "G2", "G3", "G4", "G5", "G6", "G7", "G8"}

// Field types of settingsSchema.
const (
	Boolean    = "BOOLEAN"
	IntRange   = "INT_RANGE"
	FloatRange = "FLOAT_RANGE"
	EnumSelect = "ENUM_SELECT"
	StringList = "STRING_LIST"
)

// Option is one choice of an ENUM_SELECT field.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// SettingField is one entry of a manifest's settingsSchema.
type SettingField struct {
	Key          string          `json:"key"`
	Type         string          `json:"type" enum:"BOOLEAN,INT_RANGE,FLOAT_RANGE,ENUM_SELECT,STRING_LIST"`
	Label        string          `json:"label"`
	Description  string          `json:"description,omitempty" required:"false"`
	DefaultValue json.RawMessage `json:"defaultValue" doc:"bool, number, string or string list, by type"`
	Min          *float64        `json:"min,omitempty" required:"false"`
	Max          *float64        `json:"max,omitempty" required:"false"`
	Step         *float64        `json:"step,omitempty" required:"false"`
	Options      []Option        `json:"options,omitempty" required:"false"`
}

// HostChrome says which controls the host draws around the game.
type HostChrome struct {
	ShowSkip  bool `json:"showSkip"`
	ShowMute  bool `json:"showMute"`
	ShowPause bool `json:"showPause"`
}

// How far a replay shows what the child saw.
const (
	ReplayExact = "EXACT" // seed, grade and settings rebuild the round
	ReplayStart = "START" // they rebuild the question, not how it was played
	ReplayNone  = "NONE"  // the game isn't opened again
)

// Manifest is what Themis understood of a package's manifest.json, whichever spec version it was
// written for. Keys it doesn't know are ignored, and Notes says what was left out or corrected.
type Manifest struct {
	SpecVersion       string         `json:"specVersion"`
	ID                string         `json:"id"`
	Name              string         `json:"name"`
	Version           string         `json:"version"`
	Kind              string         `json:"kind" enum:"LEARNING,ARCADE" doc:"ARCADE games have no learning goal and earn nothing by themselves"`
	Description       string         `json:"description,omitempty" required:"false"`
	Preview           string         `json:"preview,omitempty" required:"false" doc:"The picture in the package that children see where they pick a game"`
	SupportedGrades   []string       `json:"supportedGrades"`
	CurriculumStrands []string       `json:"curriculumStrands,omitempty" required:"false"`
	SupportedLocales  []string       `json:"supportedLocales"`
	Orientation       string         `json:"orientation" enum:"LANDSCAPE,PORTRAIT,ANY"`
	Replay            string         `json:"replay" enum:"EXACT,START,NONE"`
	EcmaVersion       int            `json:"ecmaVersion" doc:"The oldest JavaScript version (year) that runs the game"`
	MinChrome         int            `json:"minChrome" doc:"The first Chrome or Android System WebView with all of it; 0 is any. Devices with an older one don't offer the game"`
	MinSeconds        int            `json:"minSecondsPerPuzzle" doc:"Rounds finished faster earn nothing"`
	HostChrome        HostChrome     `json:"hostChrome"`
	RequiresAudio     bool           `json:"requiresAudio"`
	Permissions       []Permission   `json:"permissions" doc:"What the game asks for beyond a browser page"`
	SettingsSchema    []SettingField `json:"settingsSchema"`
	Notes             []string       `json:"notes" doc:"Things in the package that were ignored or look wrong"`
}

// Arcade reports a game with no learning goal.
func (m *Manifest) Arcade() bool { return m.Kind == "ARCADE" }

// InvalidError explains why a package or settings were refused.
type InvalidError struct{ Msg string }

func (e *InvalidError) Error() string { return e.Msg }

func invalid(f string, a ...any) error { return &InvalidError{fmt.Sprintf(f, a...)} }

var (
	localeRe  = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)
	idRe      = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	versionRe = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+-]{0,31}$`)
	keyRe     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,39}$`)
)

// raw reads manifest keys one by one, so that a wrong optional key costs a note, not the package.
type raw struct {
	keys  map[string]json.RawMessage
	notes *[]string
}

func (r raw) note(f string, a ...any) { *r.notes = append(*r.notes, fmt.Sprintf(f, a...)) }

// optional decodes a key, or keeps the default when it is absent or has the wrong type.
func optional[T any](r raw, key string, def T) T {
	b, ok := r.keys[key]
	if !ok || string(b) == "null" {
		return def
	}
	var v T
	if json.Unmarshal(b, &v) != nil {
		r.note("%s has the wrong type and was ignored", key)
		return def
	}
	return v
}

func (r raw) object(key string) raw {
	return raw{optional(r, key, map[string]json.RawMessage{}), r.notes}
}

// choice reads a key with a fixed set of values.
func (r raw) choice(key, def string, ok ...string) string {
	v := optional(r, key, def)
	if v != def && !slices.Contains(ok, v) {
		r.note("%s: %q is not one of %s; %s is used", key, v, strings.Join(ok, ", "), def)
		return def
	}
	return v
}

// ParseManifest decodes manifest.json. Only what Themis can't do without is refused: a readable
// file of a known spec, id, name, version, grades, and settings that can be drawn.
func ParseManifest(b []byte) (*Manifest, error) {
	m := Manifest{Notes: []string{}, Permissions: []Permission{}, SettingsSchema: []SettingField{}}
	r := raw{notes: &m.Notes}
	b = bytes.TrimPrefix(b, []byte("\ufeff")) // Windows editors put it there
	if err := json.Unmarshal(b, &r.keys); err != nil {
		return nil, invalid("manifest.json is not valid JSON: %v", err)
	}
	m.SpecVersion = optional(r, "specVersion", "")
	major, _, _ := strings.Cut(m.SpecVersion, ".")
	if major != "1" && major != "2" && major != "3" {
		return nil, invalid("specVersion %q is not supported (this server reads 1.x, 2.x and 3.x)", m.SpecVersion)
	}
	m.ID, m.Version = optional(r, "id", ""), optional(r, "version", "")
	m.Name = strings.TrimSpace(optional(r, "name", ""))
	m.Description = cut(optional(r, "description", ""), 1000)
	m.Preview = optional(r, "preview", "")
	switch {
	case len(m.ID) > 64 || !idRe.MatchString(m.ID):
		return nil, invalid("id must be kebab-case letters and digits, at most 64 characters")
	case !versionRe.MatchString(m.Version):
		return nil, invalid("version must be 1 to 32 characters of letters, digits, '.', '+' or '-'")
	case m.Name == "" || len([]rune(m.Name)) > 80:
		return nil, invalid("name must be 1 to 80 characters")
	}
	for _, g := range optional(r, "supportedGrades", []string{}) {
		if !slices.Contains(Grades, g) {
			r.note("supportedGrades: %q is unknown (use JK, SK, G1 to G8)", g)
		} else if !slices.Contains(m.SupportedGrades, g) {
			m.SupportedGrades = append(m.SupportedGrades, g)
		}
	}
	if len(m.SupportedGrades) == 0 {
		return nil, invalid("supportedGrades must name at least one of JK, SK, G1 to G8")
	}
	strands := optional(r, "curriculumStrands", []string{})
	m.CurriculumStrands = strands[:min(len(strands), 50)]
	m.Kind = "LEARNING"
	if slices.Contains(m.CurriculumStrands, "ARCADE_REWARD") {
		m.Kind = "ARCADE"
	}
	m.Kind = r.choice("kind", m.Kind, "LEARNING", "ARCADE")
	for _, l := range optional(r, "supportedLocales", []string{"en"}) {
		if localeRe.MatchString(l) {
			m.SupportedLocales = append(m.SupportedLocales, l)
		} else {
			r.note("supportedLocales: %q is not a language tag", l)
		}
	}
	if len(m.SupportedLocales) == 0 {
		m.SupportedLocales = []string{"en"}
	}
	orientation := map[string]string{"1": "ANY", "2": "LANDSCAPE", "3": "ANY"}[major]
	m.Orientation = r.choice("orientation", orientation, "LANDSCAPE", "PORTRAIT", "ANY")
	// The 2.x text asked for ES2020; 1.x didn't say.
	m.EcmaVersion = r.ecmaVersion(map[string]int{"1": OldestEcma, "2": 2020, "3": DefaultEcma}[major])
	m.MinSeconds = int(min(max(optional(r, "minSecondsPerPuzzle", float64(DefaultMinSeconds)), 0), 600))
	chrome := r.object("hostChrome")
	m.HostChrome = HostChrome{ShowSkip: optional(chrome, "showSkip", true), ShowMute: optional(chrome, "showMute", false), ShowPause: optional(chrome, "showPause", false)}
	m.RequiresAudio = optional(r, "requiresAudio", optional(r.object("accessibility"), "requiresAudio", false))
	if major == "3" {
		// What a child earned with must be open to a second look; an arcade round needn't be.
		def := ReplayStart
		if m.Arcade() {
			def = ReplayNone
		}
		m.Replay = r.choice("replay", def, ReplayExact, ReplayStart, ReplayNone)
		m.Permissions = r.permissions()
	} else {
		m.Replay = oldReplay(major, r.object("seedContract"))
		m.Permissions = oldPermissions(optional(r, "ttsPolicy", "ALLOWED"))
	}
	if b, ok := r.keys["settingsSchema"]; ok && string(b) != "null" {
		if err := json.Unmarshal(b, &m.SettingsSchema); err != nil {
			return nil, invalid("settingsSchema: %v", err)
		}
	}
	return &m, m.checkSettings()
}

// oldReplay is what the 1.x and 2.x seedContract says about replays.
func oldReplay(major string, c raw) string {
	if major == "1" {
		return ReplayExact
	}
	def := "NONE"
	if optional(c, "prng", "") != "" {
		def = "INITIAL_LAYOUT"
	}
	switch optional(c, "seedMode", def) {
	case "FULL_DETERMINISTIC":
		return ReplayExact
	case "INITIAL_LAYOUT":
		return ReplayStart
	}
	return ReplayNone
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// checkSettings checks the fields a parent will be shown.
func (m *Manifest) checkSettings() error {
	if len(m.SettingsSchema) > 100 {
		return invalid("settingsSchema has more than 100 fields")
	}
	seen := map[string]bool{}
	for i := range m.SettingsSchema {
		f := &m.SettingsSchema[i]
		if !keyRe.MatchString(f.Key) || seen[f.Key] {
			return invalid("settingsSchema: key %q is invalid or repeated", f.Key)
		}
		seen[f.Key] = true
		if f.Label = cut(strings.TrimSpace(f.Label), 80); f.Label == "" {
			f.Label = f.Key
		}
		f.Description = cut(f.Description, 500)
		if err := f.check(); err != nil {
			return err
		}
	}
	return nil
}

func (f *SettingField) check() error {
	bad := func(why string) error { return invalid("settingsSchema %s (%s): %s", f.Key, f.Type, why) }
	switch f.Type {
	case Boolean:
		var v bool
		if json.Unmarshal(f.DefaultValue, &v) != nil {
			return bad("defaultValue must be true or false")
		}
	case IntRange, FloatRange:
		if f.Min == nil || f.Max == nil || *f.Min >= *f.Max {
			return bad("needs min < max")
		}
		if f.Step == nil {
			one := 1.0
			if f.Type == FloatRange {
				one = (*f.Max - *f.Min) / 100
			}
			f.Step = &one
		}
		if *f.Step <= 0 {
			return bad("step must be above 0")
		}
		if f.Type == IntRange && (!whole(*f.Min) || !whole(*f.Max) || !whole(*f.Step)) {
			return bad("min, max and step must be whole numbers")
		}
		var v float64
		if json.Unmarshal(f.DefaultValue, &v) != nil || v < *f.Min || v > *f.Max || (f.Type == IntRange && !whole(v)) {
			return bad("defaultValue must be a number from min to max")
		}
	case EnumSelect:
		if len(f.Options) == 0 || len(f.Options) > 50 {
			return bad("needs 1 to 50 options")
		}
		vals := map[string]bool{}
		for _, o := range f.Options {
			if o.Value == "" || len(o.Value) > 64 || vals[o.Value] || len([]rune(o.Label)) > 80 {
				return bad("option values must be unique, 1 to 64 characters, labels at most 80")
			}
			vals[o.Value] = true
		}
		var v string
		if json.Unmarshal(f.DefaultValue, &v) != nil || !vals[v] {
			return bad("defaultValue must be one of the option values")
		}
	case StringList:
		var v []string
		if json.Unmarshal(f.DefaultValue, &v) != nil {
			return bad("defaultValue must be a list of strings")
		}
		if err := checkList(v); err != nil {
			return bad(err.Error())
		}
	default:
		return invalid("settingsSchema %s: unknown type %q", f.Key, f.Type)
	}
	return nil
}

func whole(v float64) bool { return v == math.Trunc(v) && !math.IsInf(v, 0) }

func checkList(v []string) error {
	if len(v) > 200 {
		return fmt.Errorf("at most 200 entries")
	}
	for _, s := range v {
		if len([]rune(s)) > 100 {
			return fmt.Errorf("entries must be at most 100 characters")
		}
	}
	return nil
}

// Chosen checks settings a parent chose and returns the ones that differ from the
// game's defaults, so later versions can change a default nobody touched.
func (m *Manifest) Chosen(in map[string]any) (map[string]any, error) {
	all, err := m.Settings(in)
	if err != nil {
		return nil, err
	}
	defaults, _ := m.Settings(nil)
	for k, v := range all {
		a, _ := json.Marshal(v)
		b, _ := json.Marshal(defaults[k])
		if bytes.Equal(a, b) {
			delete(all, k)
		}
	}
	return all, nil
}

// Settled is Settings for values saved with another version: a value that no
// longer fits falls back to the default.
func (m *Manifest) Settled(in map[string]any) map[string]any {
	keep := map[string]any{}
	for k, v := range in {
		if _, err := m.Settings(map[string]any{k: v}); err == nil {
			keep[k] = v
		}
	}
	out, _ := m.Settings(keep)
	return out
}

// Settings checks a child's settings for a package and fills in defaults. Unknown keys are dropped,
// so settings saved for an older version still load.
func (m *Manifest) Settings(in map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for _, f := range m.SettingsSchema {
		v, ok := in[f.Key]
		if !ok || v == nil {
			var d any
			_ = json.Unmarshal(f.DefaultValue, &d)
			out[f.Key] = d
			continue
		}
		bad := func() error { return invalid("%s: value %v doesn't fit %s", f.Label, v, strings.ToLower(f.Type)) }
		switch f.Type {
		case Boolean:
			if _, ok := v.(bool); !ok {
				return nil, bad()
			}
		case IntRange, FloatRange:
			n, ok := v.(float64)
			if !ok || n < *f.Min || n > *f.Max || (f.Type == IntRange && !whole(n)) {
				return nil, bad()
			}
		case EnumSelect:
			s, ok := v.(string)
			if !ok || !slices.ContainsFunc(f.Options, func(o Option) bool { return o.Value == s }) {
				return nil, bad()
			}
		case StringList:
			raw, ok := v.([]any)
			if !ok {
				return nil, bad()
			}
			list := make([]string, 0, len(raw))
			for _, x := range raw {
				s, ok := x.(string)
				if !ok {
					return nil, bad()
				}
				if s = strings.TrimSpace(s); s != "" {
					list = append(list, s)
				}
			}
			if err := checkList(list); err != nil {
				return nil, invalid("%s: %v", f.Label, err)
			}
			v = list
		}
		out[f.Key] = v
	}
	return out, nil
}
