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
	m, err := ParseManifest([]byte(`{"specVersion":"3.0","id":"hop","name":"Hop","version":"1","supportedGrades":["G1"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if m.Kind != "LEARNING" || m.Orientation != "ANY" || m.Replay != ReplayStart || !m.HostChrome.ShowSkip || m.MinSeconds != 10 || len(m.Permissions)+len(m.Notes) != 0 {
		t.Errorf("defaults: %+v", m)
	}
	m, err = ParseManifest([]byte(`{"specVersion":"3.0","id":"hop","name":"Hop","version":"1","kind":"ARCADE","supportedGrades":["G1"]}`))
	if err != nil || m.Replay != ReplayNone || len(m.Notes) != 0 {
		t.Errorf("an arcade game needs no replay: %v %+v", err, m)
	}
}

// The JavaScript version a game needs decides which devices offer it.
func TestEcmaVersion(t *testing.T) {
	read := func(spec, value string) (year, chrome, notes int) {
		m, err := ParseManifest([]byte(`{"specVersion":"` + spec + `","id":"hop","name":"Hop","version":"1","supportedGrades":["G1"]` + value + `}`))
		if err != nil {
			t.Fatal(err)
		}
		return m.EcmaVersion, MinChrome(m.EcmaVersion), len(m.Notes)
	}
	for _, c := range []struct {
		spec, value         string
		year, chrome, notes int
	}{
		{"3.0", "", 2022, 94, 0}, {"2.0", "", 2020, 80, 0}, {"1.0", "", 2018, 0, 0},
		{"3.0", `,"ecmaVersion":2018`, 2018, 0, 0}, {"3.0", `,"ecmaVersion":2015`, 2018, 0, 0}, {"3.0", `,"ecmaVersion":2025`, 2025, 136, 0},
		{"3.0", `,"ecmaVersion":"ES2021"`, 2021, 85, 0}, {"3.0", `,"ecmaVersion":13`, 2022, 94, 0}, {"3.0", `,"ecmaVersion":5`, 2018, 0, 0},
		{"3.0", `,"ecmaVersion":2031`, 2025, 136, 1}, {"3.0", `,"ecmaVersion":"latest"`, 2022, 94, 1}, {"3.0", `,"ecmaVersion":[1]`, 2022, 94, 1},
	} {
		if y, ch, n := read(c.spec, c.value); y != c.year || ch != c.chrome || n != c.notes {
			t.Errorf("%s%s: %d, Chrome %d, %d notes", c.spec, c.value, y, ch, n)
		}
	}
}

// Keys Themis doesn't need never stop an upload, whatever is in them.
func TestManifestNotes(t *testing.T) {
	m, err := ParseManifest(manifest("2.0", setting{"graphicsBackend": "FLASH", "inputProfile": 7, "madeUp": setting{"a": 1}, "contentSchema": "none",
		"preloadAssets": []string{"../x"}, "curriculumStrands": []string{"number sense"}, "description": "", "seedContract": setting{"telemetryKeys": []string{"a b"}},
		"orientation": "SIDEWAYS", "supportedLocales": []string{"english!", "fr"}, "minSecondsPerPuzzle": "ten", "supportedGrades": []string{"G1", "G1", "G9"}}))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Notes) != 4 || m.Orientation != "LANDSCAPE" || m.MinSeconds != 10 || len(m.SupportedGrades) != 1 || m.SupportedLocales[0] != "fr" {
		t.Errorf("%+v", m)
	}
	for mode, want := range map[string]string{"FULL_DETERMINISTIC": ReplayExact, "INITIAL_LAYOUT": ReplayStart, "NONE": ReplayNone} {
		if m, _ := ParseManifest(manifest("2.0", setting{"seedContract": setting{"seedMode": mode}})); m.Replay != want {
			t.Errorf("%s: %s", mode, m.Replay)
		}
	}
}

func TestPermissions(t *testing.T) {
	old, _ := ParseManifest(manifest("2.0", setting{"permissions": []string{"camera"}}))
	if n, _ := old.Granted(allowAll(old)); strings.Join(n, " ") != "speak vibrate" {
		t.Errorf("2.0 games keep only what they could always do: %v", n)
	}
	quiet, _ := ParseManifest(manifest("2.0", setting{"ttsPolicy": "DISABLED"}))
	if n, _ := quiet.Granted(nil); strings.Join(n, " ") != "vibrate" {
		t.Errorf("reading test: %v", n)
	}
	m, err := ParseManifest(manifest("3.0", setting{"permissions": []any{"speak", "camera", "teleport", "camera", 5,
		setting{"name": "internet", "reason": "High scores", "hosts": []string{"api.example.org", "*.Example.com", "10.0.0.1", "localhost", "example.org:81", "*"}}}}))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Permissions) != 3 || len(m.Notes) != 6 {
		t.Fatalf("%+v", m)
	}
	names, hosts := m.Granted(nil)
	if strings.Join(names, " ") != "speak" || len(hosts) != 0 {
		t.Errorf("nothing but harmless permissions before a parent decides: %v %v", names, hosts)
	}
	if got := strings.Join(m.Undecided(nil), " "); got != "camera internet:api.example.org internet:*.example.com" {
		t.Errorf("undecided: %s", got)
	}
	names, hosts = m.Granted(Allowed{"speak": false, "camera": true, "internet:*.example.com": true, "location": true})
	if strings.Join(names, " ") != "camera internet" || strings.Join(hosts, " ") != "*.example.com" {
		t.Errorf("decided: %v %v", names, hosts)
	}
}

func TestReferenceNotes(t *testing.T) {
	m := &Manifest{}
	noteRefs(m, []file{{"index.html", []byte(`<script src="Game.js"></script><img src="/a.png"><img src="ok.png"><img src="https://x.org/a.png"><a href="data:,x">`)}, {"game.js", nil}, {"ok.png", nil},
		{"css/a.css", []byte(`a{background:url(../ok.png)} b{background:url(no.png)}`)}})
	if len(m.Notes) != 4 {
		t.Errorf("%q", m.Notes)
	}
}

func TestManifestRefused(t *testing.T) {
	long := strings.Repeat("x", 1001)
	tests := map[string]struct {
		version string
		change  map[string]any
	}{
		"specVersion":          {"4.0", nil},
		"id must":              {"1.0", setting{"id": "Hop!"}},
		"version must":         {"1.0", setting{"version": "a b"}},
		"name must":            {"1.0", setting{"name": " "}},
		"supportedGrades must": {"1.0", setting{"supportedGrades": []string{}}},
		"key \"a b\"":          {"1.0", field("BOOLEAN", true, "key", "a b")},
		"unknown type":         {"1.0", field("COLOR", "red")},
		"true or false":        {"1.0", field("BOOLEAN", "yes")},
		"min < max":            {"1.0", field("INT_RANGE", 1, "min", 5, "max", 5)},
		"step must":            {"1.0", field("INT_RANGE", 1, "min", 0, "max", 5, "step", -1)},
		"whole numbers":        {"1.0", field("INT_RANGE", 1, "min", 0, "max", 5, "step", 0.5)},
		"from min to max":      {"1.0", field("FLOAT_RANGE", 9, "min", 0, "max", 5)},
		"1 to 50 options":      {"1.0", field("ENUM_SELECT", "a")},
		"must be unique":       {"1.0", field("ENUM_SELECT", "a", "options", []any{setting{"value": "a"}, setting{"value": "a"}})},
		"one of the option":    {"1.0", field("ENUM_SELECT", "b", "options", []any{setting{"value": "a"}})},
		"list of strings":      {"1.0", field("STRING_LIST", 1)},
		"at most 100 char":     {"1.0", field("STRING_LIST", []string{long})},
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
