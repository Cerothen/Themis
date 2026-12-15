// Package games stores custom HTML5 game packages (.tar), checks them, serves them to tablets and
// to the sandboxed replay viewer, and keeps the session log that replays need.
package games

import (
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

// SeedContract describes how a package uses the seed.
type SeedContract struct {
	PRNG                string   `json:"prng"`
	DeterministicInputs []string `json:"deterministicInputs,omitempty" required:"false"`
	ReplayDescription   string   `json:"replayDescription,omitempty" required:"false"`
}

// Manifest is a package's manifest.json.
type Manifest struct {
	SpecVersion       string         `json:"specVersion"`
	ID                string         `json:"id"`
	Name              string         `json:"name"`
	Version           string         `json:"version"`
	Description       string         `json:"description,omitempty" required:"false"`
	SupportedGrades   []string       `json:"supportedGrades"`
	CurriculumStrands []string       `json:"curriculumStrands,omitempty" required:"false"`
	TTSPolicy         string         `json:"ttsPolicy" enum:"ALLOWED,DISABLED_READING_TEST"`
	ViewportPolicy    string         `json:"viewportPolicy" enum:"SINGLE_SCREEN_LOCKED,SCROLLABLE_PASSAGE_G4_PLUS"`
	SeedContract      SeedContract   `json:"seedContract"`
	SettingsSchema    []SettingField `json:"settingsSchema"`
}

// InvalidError explains why a package or settings were refused.
type InvalidError struct{ Msg string }

func (e *InvalidError) Error() string { return e.Msg }

func invalid(f string, a ...any) error { return &InvalidError{fmt.Sprintf(f, a...)} }

var (
	idRe      = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	versionRe = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+-]{0,31}$`)
	keyRe     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,39}$`)
	strandRe  = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,39}$`)
)

// ParseManifest decodes and checks manifest.json.
func ParseManifest(b []byte) (*Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, invalid("manifest.json is not valid JSON: %v", err)
	}
	if err := m.Check(); err != nil {
		return nil, err
	}
	return &m, nil
}

// Check validates every field.
func (m *Manifest) Check() error {
	switch {
	case !strings.HasPrefix(m.SpecVersion, "1."):
		return invalid("specVersion %q is not supported (this server reads 1.x)", m.SpecVersion)
	case len(m.ID) > 64 || !idRe.MatchString(m.ID):
		return invalid("id must be kebab-case letters and digits, at most 64 characters")
	case !versionRe.MatchString(m.Version):
		return invalid("version must be 1 to 32 characters of letters, digits, '.', '+' or '-'")
	case strings.TrimSpace(m.Name) == "" || len([]rune(m.Name)) > 80:
		return invalid("name must be 1 to 80 characters")
	case len([]rune(m.Description)) > 500:
		return invalid("description is longer than 500 characters")
	case len(m.SupportedGrades) == 0:
		return invalid("supportedGrades is empty")
	case m.TTSPolicy != "ALLOWED" && m.TTSPolicy != "DISABLED_READING_TEST":
		return invalid("ttsPolicy must be ALLOWED or DISABLED_READING_TEST")
	case m.ViewportPolicy != "SINGLE_SCREEN_LOCKED" && m.ViewportPolicy != "SCROLLABLE_PASSAGE_G4_PLUS":
		return invalid("viewportPolicy must be SINGLE_SCREEN_LOCKED or SCROLLABLE_PASSAGE_G4_PLUS")
	case m.SeedContract.PRNG == "" || len(m.SeedContract.PRNG) > 40:
		return invalid("seedContract.prng must name the PRNG")
	case len(m.SeedContract.ReplayDescription) > 1000:
		return invalid("seedContract.replayDescription is longer than 1000 characters")
	case len(m.CurriculumStrands) > 20:
		return invalid("curriculumStrands has more than 20 entries")
	case len(m.SettingsSchema) > 30:
		return invalid("settingsSchema has more than 30 fields")
	}
	seen := map[string]bool{}
	for _, g := range m.SupportedGrades {
		i := slices.Index(Grades, g)
		if i < 0 || seen[g] {
			return invalid("supportedGrades: %q is unknown or repeated (use JK, SK, G1..G8)", g)
		}
		if m.ViewportPolicy == "SCROLLABLE_PASSAGE_G4_PLUS" && i < slices.Index(Grades, "G4") {
			return invalid("SCROLLABLE_PASSAGE_G4_PLUS is only for grades 4 to 8, not %s", g)
		}
		seen[g] = true
	}
	for _, s := range m.CurriculumStrands {
		if !strandRe.MatchString(s) {
			return invalid("curriculumStrands: %q must be UPPER_SNAKE_CASE", s)
		}
	}
	keys := map[string]bool{}
	for _, f := range m.SettingsSchema {
		if !keyRe.MatchString(f.Key) || keys[f.Key] {
			return invalid("settingsSchema: key %q is invalid or repeated", f.Key)
		}
		if f.Key == "minSecondsPerPuzzle" {
			return invalid("settingsSchema: minSecondsPerPuzzle is a host setting and can't be redefined")
		}
		keys[f.Key] = true
		if strings.TrimSpace(f.Label) == "" || len([]rune(f.Label)) > 80 || len([]rune(f.Description)) > 300 {
			return invalid("settingsSchema %s: label must be 1 to 80 characters, description at most 300", f.Key)
		}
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
