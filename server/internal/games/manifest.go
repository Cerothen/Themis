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

// SeedContract describes how a package uses the seed.
type SeedContract struct {
	SeedMode             string   `json:"seedMode,omitempty" required:"false" enum:"NONE,INITIAL_LAYOUT,FULL_DETERMINISTIC" doc:"2.0: how far the seed fixes the round; 1.x packages are FULL_DETERMINISTIC"`
	PRNG                 string   `json:"prng,omitempty" required:"false"`
	DeterministicInputs  []string `json:"deterministicInputs,omitempty" required:"false"`
	ReplayDescription    string   `json:"replayDescription,omitempty" required:"false" doc:"1.x"`
	TelemetryKeys        []string `json:"telemetryKeys,omitempty" required:"false" doc:"2.0: keys the game reports in submitAnswer"`
	TelemetryDescription string   `json:"telemetryDescription,omitempty" required:"false" doc:"2.0"`
}

// HostChrome says which controls the host draws (2.0).
type HostChrome struct {
	ShowSkip  bool `json:"showSkip"`
	ShowMute  bool `json:"showMute"`
	ShowPause bool `json:"showPause"`
}

// Accessibility says what a game adapts to (2.0).
type Accessibility struct {
	SupportsReducedMotion  bool `json:"supportsReducedMotion"`
	SupportsColorblindMode bool `json:"supportsColorblindMode"`
	RequiresAudio          bool `json:"requiresAudio"`
}

// ContentSchema declares question content a game accepts in contentPayload (2.0).
type ContentSchema struct {
	SupportedTypes   []string `json:"supportedTypes"`
	MinItems         int      `json:"minItems"`
	MaxItems         int      `json:"maxItems"`
	FallbackToArcade bool     `json:"fallbackToArcade"`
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
	TTSPolicy         string         `json:"ttsPolicy" enum:"ALLOWED,DISABLED_READING_TEST,HOST_MANAGED,DISABLED" doc:"2.0: ALLOWED, HOST_MANAGED or DISABLED (default ALLOWED); 1.x: ALLOWED or DISABLED_READING_TEST"`
	ViewportPolicy    string         `json:"viewportPolicy" enum:"SINGLE_SCREEN_LOCKED,SCROLLABLE_PASSAGE_G4_PLUS"`
	SeedContract      SeedContract   `json:"seedContract"`
	SettingsSchema    []SettingField `json:"settingsSchema"`

	// 2.0 fields; empty for 1.x packages.
	SupportedLocales    []string       `json:"supportedLocales,omitempty" required:"false" doc:"BCP 47 tags; default [\"en\"]"`
	Orientation         string         `json:"orientation,omitempty" required:"false" enum:"LANDSCAPE,PORTRAIT,ANY" doc:"Default LANDSCAPE"`
	GraphicsBackend     string         `json:"graphicsBackend,omitempty" required:"false" enum:"CANVAS_2D,WEBGL2,DOM" doc:"Default CANVAS_2D"`
	MinSecondsPerPuzzle *float64       `json:"minSecondsPerPuzzle,omitempty" required:"false" doc:"2.0: the default for the per-child minimum (3 to 600)"`
	PreloadAssets       []string       `json:"preloadAssets,omitempty" required:"false"`
	HostChrome          *HostChrome    `json:"hostChrome,omitempty" required:"false"`
	InputProfile        []string       `json:"inputProfile,omitempty" required:"false"`
	Accessibility       *Accessibility `json:"accessibility,omitempty" required:"false"`
	ContentSchema       *ContentSchema `json:"contentSchema,omitempty" required:"false"`
}

// V2 reports whether the package follows spec 2.x.
func (m *Manifest) V2() bool { return strings.HasPrefix(m.SpecVersion, "2.") }

// SeedMode is how far the seed fixes a round: 1.x packages are always fully deterministic.
func (m *Manifest) SeedMode() string {
	if !m.V2() {
		return "FULL_DETERMINISTIC"
	}
	return m.SeedContract.SeedMode
}

// Arcade reports a game with no learning goal (curriculumStrands ARCADE_REWARD).
func (m *Manifest) Arcade() bool { return slices.Contains(m.CurriculumStrands, "ARCADE_REWARD") }

// DefaultMinSeconds is the package's own default minimum seconds per puzzle.
func (m *Manifest) DefaultMinSeconds() int {
	if m.MinSecondsPerPuzzle != nil {
		return int(min(max(*m.MinSecondsPerPuzzle, 3), 600))
	}
	return DefaultMinSeconds
}

// InvalidError explains why a package or settings were refused.
type InvalidError struct{ Msg string }

func (e *InvalidError) Error() string { return e.Msg }

func invalid(f string, a ...any) error { return &InvalidError{fmt.Sprintf(f, a...)} }

var (
	localeRe  = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)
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
	if !strings.HasPrefix(m.SpecVersion, "1.") && !m.V2() {
		return invalid("specVersion %q is not supported (this server reads 1.x and 2.x)", m.SpecVersion)
	}
	if m.V2() {
		if err := m.checkV2(); err != nil {
			return err
		}
	}
	switch {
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
	case !m.V2() && m.TTSPolicy != "ALLOWED" && m.TTSPolicy != "DISABLED_READING_TEST":
		return invalid("ttsPolicy must be ALLOWED or DISABLED_READING_TEST")
	case !m.V2() && m.ViewportPolicy != "SINGLE_SCREEN_LOCKED" && m.ViewportPolicy != "SCROLLABLE_PASSAGE_G4_PLUS":
		return invalid("viewportPolicy must be SINGLE_SCREEN_LOCKED or SCROLLABLE_PASSAGE_G4_PLUS")
	case !m.V2() && (m.SeedContract.PRNG == "" || len(m.SeedContract.PRNG) > 40):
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

// checkV2 checks the 2.0 fields and fills in their defaults.
func (m *Manifest) checkV2() error {
	oneOf := func(field, v string, ok ...string) error {
		if !slices.Contains(ok, v) {
			return invalid("%s must be one of %s, not %q", field, strings.Join(ok, ", "), v)
		}
		return nil
	}
	if m.TTSPolicy == "" {
		m.TTSPolicy = "ALLOWED"
	}
	if m.Orientation == "" {
		m.Orientation = "LANDSCAPE"
	}
	if m.GraphicsBackend == "" {
		m.GraphicsBackend = "CANVAS_2D"
	}
	if len(m.SupportedLocales) == 0 {
		m.SupportedLocales = []string{"en"}
	}
	if m.SeedContract.SeedMode == "" {
		m.SeedContract.SeedMode = "NONE"
		if m.SeedContract.PRNG != "" {
			m.SeedContract.SeedMode = "INITIAL_LAYOUT"
		}
	}
	if m.HostChrome == nil {
		m.HostChrome = &HostChrome{ShowSkip: true}
	}
	if m.Accessibility == nil {
		m.Accessibility = &Accessibility{}
	}
	for _, e := range []error{
		oneOf("ttsPolicy", m.TTSPolicy, "ALLOWED", "HOST_MANAGED", "DISABLED"),
		oneOf("viewportPolicy", m.ViewportPolicy, "SINGLE_SCREEN_LOCKED"),
		oneOf("orientation", m.Orientation, "LANDSCAPE", "PORTRAIT", "ANY"),
		oneOf("graphicsBackend", m.GraphicsBackend, "CANVAS_2D", "WEBGL2", "DOM"),
		oneOf("seedContract.seedMode", m.SeedContract.SeedMode, "NONE", "INITIAL_LAYOUT", "FULL_DETERMINISTIC"),
	} {
		if e != nil {
			return e
		}
	}
	switch {
	case strings.TrimSpace(m.Description) == "":
		return invalid("description is required in 2.0")
	case len(m.CurriculumStrands) == 0:
		return invalid("curriculumStrands is required in 2.0 (use [\"ARCADE_REWARD\"] for a game with no learning goal)")
	case len(m.SupportedLocales) > 20:
		return invalid("supportedLocales has more than 20 entries")
	case m.MinSecondsPerPuzzle != nil && (*m.MinSecondsPerPuzzle < 0 || *m.MinSecondsPerPuzzle > 600):
		return invalid("minSecondsPerPuzzle must be 0 to 600")
	case len(m.PreloadAssets) > 200:
		return invalid("preloadAssets has more than 200 entries")
	case len(m.InputProfile) > 10:
		return invalid("inputProfile has more than 10 entries")
	case len(m.SeedContract.PRNG) > 40 || len(m.SeedContract.TelemetryKeys) > 50 || len(m.SeedContract.TelemetryDescription) > 1000:
		return invalid("seedContract: prng at most 40 characters, at most 50 telemetryKeys, telemetryDescription at most 1000 characters")
	}
	for _, l := range m.SupportedLocales {
		if !localeRe.MatchString(l) {
			return invalid("supportedLocales: %q is not a BCP 47 tag", l)
		}
	}
	for _, p := range m.InputProfile {
		if !strandRe.MatchString(p) {
			return invalid("inputProfile: %q must be UPPER_SNAKE_CASE (MULTI_TOUCH, POINTER_DRAG, KEYBOARD)", p)
		}
	}
	for _, k := range m.SeedContract.TelemetryKeys {
		if !keyRe.MatchString(k) {
			return invalid("seedContract.telemetryKeys: %q is not a valid key", k)
		}
	}
	for _, p := range m.PreloadAssets {
		if c, ok := cleanName(strings.TrimPrefix(p, "./")); !ok || c == "" || strings.HasPrefix(p, "/") {
			return invalid("preloadAssets: %q must be a relative path inside the package", p)
		}
	}
	if c := m.ContentSchema; c != nil {
		if len(c.SupportedTypes) == 0 || len(c.SupportedTypes) > 20 || c.MinItems < 0 || c.MaxItems < max(c.MinItems, 1) || c.MaxItems > 200 {
			return invalid("contentSchema: 1 to 20 supportedTypes and 0 <= minItems <= maxItems <= 200")
		}
		for _, t := range c.SupportedTypes {
			if !strandRe.MatchString(t) {
				return invalid("contentSchema.supportedTypes: %q must be UPPER_SNAKE_CASE", t)
			}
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
