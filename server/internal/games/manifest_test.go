package games

import (
	"encoding/json"
	"strings"
	"testing"
)

func manifest(version string, change map[string]any) []byte {
	m := map[string]any{"id": "hop", "version": "1.0.0", "name": "Hop", "description": "Jump", "supportedGrades": []string{"JK", "G1"},
		"curriculumStrands": []string{"NUMBER"}, "specVersion": version, "viewportPolicy": "SINGLE_SCREEN_LOCKED",
		"seedContract": map[string]any{"prng": "mulberry32", "replayDescription": ""}, "settingsSchema": []any{}}
	if version == "1.0" {
		m["ttsPolicy"] = "ALLOWED"
	}
	for k, v := range change {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	return b
}

type setting = map[string]any

func field(typ string, def any, more ...any) map[string]any {
	f := setting{"key": "speed", "type": typ, "label": "Speed", "defaultValue": def}
	for i := 0; i < len(more); i += 2 {
		f[more[i].(string)] = more[i+1]
	}
	return setting{"settingsSchema": []any{f}}
}

func TestManifestAccepted(t *testing.T) {
	for _, v := range []string{"1.0", "2.0"} {
		if _, err := ParseManifest(manifest(v, nil)); err != nil {
			t.Errorf("%s: %v", v, err)
		}
	}
	m, err := ParseManifest(manifest("2.0", setting{"contentSchema": setting{"supportedTypes": []string{"MATH"}, "minItems": 0, "maxItems": 10},
		"preloadAssets": []string{"./img/a.png"}, "inputProfile": []string{"MULTI_TOUCH"}, "supportedLocales": []string{"en", "fr-CA"}}))
	if err != nil {
		t.Fatal(err)
	}
	if m.Orientation != "LANDSCAPE" || m.GraphicsBackend != "CANVAS_2D" || m.TTSPolicy != "ALLOWED" || m.SeedContract.SeedMode != "INITIAL_LAYOUT" || !m.HostChrome.ShowSkip {
		t.Errorf("defaults: %+v", m)
	}
}

func TestManifestRefused(t *testing.T) {
	long := strings.Repeat("x", 1001)
	tests := map[string]struct {
		version string
		change  map[string]any
	}{
		"specVersion":            {"3.0", nil},
		"id must":                {"1.0", setting{"id": "Hop!"}},
		"version must":           {"1.0", setting{"version": "a b"}},
		"name must":              {"1.0", setting{"name": " "}},
		"description is longer":  {"1.0", setting{"description": long}},
		"supportedGrades is":     {"1.0", setting{"supportedGrades": []string{}}},
		"unknown or repeated":    {"1.0", setting{"supportedGrades": []string{"G1", "G1"}}},
		"only for grades 4":      {"1.0", setting{"viewportPolicy": "SCROLLABLE_PASSAGE_G4_PLUS"}},
		"ttsPolicy must":         {"1.0", setting{"ttsPolicy": "MAYBE"}},
		"viewportPolicy must":    {"1.0", setting{"viewportPolicy": "ANY"}},
		"prng must name":         {"1.0", setting{"seedContract": setting{}}},
		"replayDescription is":   {"1.0", setting{"seedContract": setting{"prng": "x", "replayDescription": long}}},
		"UPPER_SNAKE_CASE":       {"1.0", setting{"curriculumStrands": []string{"number sense"}}},
		"orientation must":       {"2.0", setting{"orientation": "SIDEWAYS"}},
		"graphicsBackend must":   {"2.0", setting{"graphicsBackend": "FLASH"}},
		"seedMode must":          {"2.0", setting{"seedContract": setting{"seedMode": "SOME"}}},
		"description is req":     {"2.0", setting{"description": ""}},
		"curriculumStrands is":   {"2.0", setting{"curriculumStrands": []string{}}},
		"BCP 47":                 {"2.0", setting{"supportedLocales": []string{"english!"}}},
		"inputProfile":           {"2.0", setting{"inputProfile": []string{"mouse"}}},
		"telemetryKeys":          {"2.0", setting{"seedContract": setting{"telemetryKeys": []string{"a b"}}}},
		"relative path inside":   {"2.0", setting{"preloadAssets": []string{"../secret"}}},
		"minSecondsPerPuzzle":    {"2.0", setting{"minSecondsPerPuzzle": 601}},
		"contentSchema: 1":       {"2.0", setting{"contentSchema": setting{"supportedTypes": []string{"MATH"}, "minItems": 5, "maxItems": 1}}},
		"supportedTypes: \"math": {"2.0", setting{"contentSchema": setting{"supportedTypes": []string{"math"}, "maxItems": 1}}},
		"host setting":           {"1.0", field("BOOLEAN", true, "key", "minSecondsPerPuzzle")},
		"key \"a b\"":            {"1.0", field("BOOLEAN", true, "key", "a b")},
		"label must":             {"1.0", field("BOOLEAN", true, "label", "")},
		"unknown type":           {"1.0", field("COLOR", "red")},
		"true or false":          {"1.0", field("BOOLEAN", "yes")},
		"min < max":              {"1.0", field("INT_RANGE", 1, "min", 5, "max", 5)},
		"step must":              {"1.0", field("INT_RANGE", 1, "min", 0, "max", 5, "step", -1)},
		"whole numbers":          {"1.0", field("INT_RANGE", 1, "min", 0, "max", 5, "step", 0.5)},
		"from min to max":        {"1.0", field("FLOAT_RANGE", 9, "min", 0, "max", 5)},
		"1 to 50 options":        {"1.0", field("ENUM_SELECT", "a")},
		"must be unique":         {"1.0", field("ENUM_SELECT", "a", "options", []any{setting{"value": "a"}, setting{"value": "a"}})},
		"one of the option":      {"1.0", field("ENUM_SELECT", "b", "options", []any{setting{"value": "a"}})},
		"list of strings":        {"1.0", field("STRING_LIST", 1)},
		"at most 100 char":       {"1.0", field("STRING_LIST", []string{long})},
	}
	for want, x := range tests {
		if _, err := ParseManifest(manifest(x.version, x.change)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", want, err)
		}
	}
	if _, err := ParseManifest([]byte("{")); err == nil {
		t.Error("broken JSON accepted")
	}
}

func TestGameSettings(t *testing.T) {
	m, err := ParseManifest(manifest("1.0", setting{"settingsSchema": []any{
		setting{"key": "on", "type": "BOOLEAN", "label": "On", "defaultValue": true},
		setting{"key": "n", "type": "INT_RANGE", "label": "N", "min": 1, "max": 9, "defaultValue": 3},
		setting{"key": "f", "type": "FLOAT_RANGE", "label": "F", "min": 0, "max": 1, "defaultValue": 0.5},
		setting{"key": "mode", "type": "ENUM_SELECT", "label": "Mode", "options": []any{setting{"value": "a"}, setting{"value": "b"}}, "defaultValue": "a"},
		setting{"key": "words", "type": "STRING_LIST", "label": "Words", "defaultValue": []string{"cat"}},
	}}))
	if err != nil {
		t.Fatal(err)
	}
	got, err := m.Chosen(setting{"n": 5.0, "mode": "a", "words": []any{" dog ", ""}, "gone": 1.0})
	if err != nil || len(got) != 2 || got["n"] != 5.0 || got["words"].([]string)[0] != "dog" {
		t.Errorf("only changed values are kept: %v %v", got, err)
	}
	for k, v := range map[string]any{"on": "x", "n": 1.5, "f": 2.0, "mode": "c", "words": []any{1.0}} {
		if _, err := m.Settings(setting{k: v}); err == nil {
			t.Errorf("%s = %v accepted", k, v)
		}
		if kept := m.Settled(setting{k: v}); kept[k] == nil {
			t.Errorf("%s has no default after a value that no longer fits", k)
		}
	}
	if _, err := m.Settings(setting{"words": "cat"}); err == nil {
		t.Error("a text in place of a list accepted")
	}
}
