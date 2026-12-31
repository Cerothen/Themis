package policyspec

import (
	"bytes"
	"os"
	"slices"
	"testing"

	"github.com/Cerothen/themis/server/internal/capabilities"
)

var copies = map[string]string{
	"settings.yaml":     "../../../shared/policy/settings.yaml",
	"hardware.yaml":     "../../../shared/hardware/features.yaml",
	"permissions.yaml":  "../../../shared/permissions.yaml",
	"notify.yaml":       "../../../shared/notify/services.yaml",
	"notify-texts.yaml": "../../../shared/notify/texts.yaml",
	"games.yaml":        "../../../shared/games/registry.yaml",
}

func TestCopiesAreCurrent(t *testing.T) {
	for name, src := range copies {
		want, err := os.ReadFile(src)
		if err != nil {
			t.Skip("shared source not present:", err)
		}
		got, _ := files.ReadFile("data/" + name)
		if !bytes.Equal(want, got) {
			t.Errorf("data/%s is stale: run go generate ./...", name)
		}
	}
}

func features() map[string]bool {
	m := map[string]bool{}
	for _, f := range capabilities.Get().Features {
		m[f.ID] = true
	}
	return m
}

func TestSettings(t *testing.T) {
	sp, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	tabs := map[string]bool{}
	for _, tb := range sp.Tabs {
		if tabs[tb.ID] {
			t.Errorf("duplicate tab %s", tb.ID)
		}
		tabs[tb.ID] = true
	}
	feats := features()
	osOK := map[string]bool{"android": true, "ios": true, "windows": true, "macos": true}
	seen := map[string]bool{}
	for _, s := range sp.Settings {
		if seen[s.Key] {
			t.Errorf("duplicate setting %s", s.Key)
		}
		seen[s.Key] = true
		if !tabs[s.Tab] {
			t.Errorf("%s: unknown tab %q", s.Key, s.Tab)
		}
		if s.Feature != "" && !feats[s.Feature] {
			t.Errorf("%s: feature %q is not in the capability matrix", s.Key, s.Feature)
		}
		if s.Type == "enum" && len(s.Options) < 2 {
			t.Errorf("%s: enum needs options", s.Key)
		}
		for _, o := range s.OS {
			if !osOK[o] {
				t.Errorf("%s: unknown os %q", s.Key, o)
			}
			v, ok := s.DefaultFor(o)
			if !ok {
				t.Errorf("%s: no default for %s", s.Key, o)
				continue
			}
			checkValue(t, s, v)
		}
		if m, ok := s.Default.(map[string]any); ok && len(m) != len(s.OS) {
			t.Errorf("%s: per-OS default must list exactly the OSes in os", s.Key)
		}
	}
}

func checkValue(t *testing.T, s Setting, v any) {
	t.Helper()
	switch s.Type {
	case "bool":
		if _, ok := v.(bool); !ok {
			t.Errorf("%s: default %v is not a bool", s.Key, v)
		}
	case "int":
		n, ok := v.(int)
		if !ok {
			t.Errorf("%s: default %v is not an int", s.Key, v)
			return
		}
		if (s.Min != nil && n < *s.Min) || (s.Max != nil && n > *s.Max) {
			t.Errorf("%s: default %d outside min and max", s.Key, n)
		}
	case "enum":
		str, _ := v.(string)
		for _, o := range s.Options {
			if o.Value == str {
				return
			}
		}
		t.Errorf("%s: default %v is not one of the options", s.Key, v)
	case "app":
		if v != "" || s.None == "" {
			t.Errorf("%s: an app setting starts empty and says what that means", s.Key)
		}
	case "apps":
		if l, ok := v.([]any); !ok || len(l) > 0 || s.None == "" {
			t.Errorf("%s: a list of apps starts empty and says what that means", s.Key)
		}
	default:
		t.Errorf("%s: unknown type %q", s.Key, s.Type)
	}
}

func TestRemovedSettingsStayRemoved(t *testing.T) {
	sp, _ := Load()
	for _, s := range sp.Settings {
		switch s.Key {
		case "android.block_airplane", "android.block_wifi_config", "android.block_camera", "android.block_screen_capture":
			t.Errorf("%s moved to hardware groups", s.Key)
		}
	}
}

func TestHardwareFeatures(t *testing.T) {
	sp, _ := Load()
	feats := features()
	seen := map[string]bool{}
	for _, h := range sp.Hardware {
		if seen[h.OS+"/"+h.ID] {
			t.Errorf("duplicate hardware feature %s", h.ID)
		}
		seen[h.OS+"/"+h.ID] = true
		if !feats[h.Feature] {
			t.Errorf("hardware %s: feature %q is not in the capability matrix", h.ID, h.Feature)
		}
	}
	if len(sp.Hardware) == 0 {
		t.Error("no hardware features")
	}
}

func TestPermissions(t *testing.T) {
	sp, _ := Load()
	seen := map[string]bool{}
	for _, p := range sp.Permissions {
		if seen[p.ID] {
			t.Errorf("duplicate permission %s", p.ID)
		}
		seen[p.ID] = true
		if p.Group == "" || p.Name == "" {
			t.Errorf("permission %s needs a group and a name", p.ID)
		}
		if !slices.Contains([]string{"child", "device", "server"}, p.Applies) {
			t.Errorf("permission %s applies to %q", p.ID, p.Applies)
		}
	}
	for _, need := range []string{"devices.files", "devices.files.write", "devices.remove", "devices.pin", "devices.erase", "settings.server"} {
		if !seen[need] {
			t.Errorf("missing permission %s", need)
		}
	}
}

func TestNotifyAndGames(t *testing.T) {
	sp, _ := Load()
	ids := map[string]bool{}
	for _, s := range sp.Services {
		if ids[s.ID] || len(s.Fields) == 0 {
			t.Errorf("service %s: duplicate or no fields", s.ID)
		}
		ids[s.ID] = true
	}
	if len(sp.Services) != 24 {
		t.Errorf("expected 24 services, have %d", len(sp.Services))
	}
	ev := map[string]bool{}
	for _, e := range sp.Events {
		if ev[e.ID] {
			t.Errorf("duplicate event %s", e.ID)
		}
		ev[e.ID] = true
	}
	keys := map[string]bool{}
	for _, g := range sp.Games {
		if keys[g.Key] || g.GradeMin > g.GradeMax {
			t.Errorf("game %s: duplicate key or bad grade range", g.Key)
		}
		keys[g.Key] = true
	}
	if len(sp.Games) != 32 {
		t.Errorf("expected 32 built-in games, have %d", len(sp.Games))
	}
}

// Importing each template is tested in internal/app.
func TestTemplates(t *testing.T) {
	ts, err := Templates()
	if err != nil {
		t.Fatal(err)
	}
	if len(ts) != 4 {
		t.Fatalf("want 4 starter templates, have %d", len(ts))
	}
	sp, _ := Load()
	byKey := map[string]Setting{}
	for _, s := range sp.Settings {
		byKey[s.Key] = s
	}
	for _, tp := range ts {
		for k, v := range tp.Settings {
			s, ok := byKey[k]
			if !ok {
				t.Errorf("%s: unknown setting %s", tp.ID, k)
				continue
			}
			checkValue(t, s, v)
		}
	}
	src, err := os.ReadDir("../../../shared/policy/templates")
	if err == nil && len(src) != len(ts) {
		t.Error("data/templates is stale: run go generate ./...")
	}
}
