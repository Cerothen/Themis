package core_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Cerothen/themis/agents/windows/core"
	"github.com/Cerothen/themis/agents/windows/fake"
	"github.com/Cerothen/themis/agents/windows/rules"
)

// The Wi-Fi scan comes first, and Bluetooth is searched only where that leaves the answer open.
func TestWifiInRange(t *testing.T) {
	home := rules.Trigger{Kind: rules.WifiSeen, Name: "Home"}
	both := rules.Trigger{Op: "all", Items: []rules.Trigger{home, {Kind: rules.BluetoothSeen, Name: "Car"}}}
	either := rules.Trigger{Op: "any", Items: both.Items}
	near, car := []rules.Nearby{{Name: "Other"}, {Name: "Home", Address: "00:11:22:33:44:55"}}, []rules.Nearby{{Name: "Car"}}
	for _, c := range []struct {
		name            string
		when            rules.Trigger
		on              *rules.Nearby
		networks        []rules.Nearby
		hidden          []rules.Nearby
		scans, searches int
		active          bool
	}{
		{"in range", home, nil, near, nil, 1, 0, true},
		{"not in range", home, nil, near[:1], nil, 1, 0, false},
		{"connected needs no scan", home, &near[1], nil, nil, 0, 0, true},
		{"both", both, nil, near, car, 1, 1, true},
		{"both, without the Wi-Fi", both, nil, nil, car, 1, 0, false},
		{"either, with the Wi-Fi", either, nil, near, car, 1, 0, true},
		{"either, without the Wi-Fi", either, nil, nil, car, 1, 1, true},
	} {
		b := rules.Bundle{Revision: 1, GeneratedAt: time.Now().Format(time.RFC3339), Device: rules.Device{LoginMode: "default_child", DefaultChildID: "c"},
			Children: []rules.Child{{ID: "c", Variants: []rules.Variant{{Active: []string{"p"}}}}},
			Triggers: []rules.PolicyTrigger{{PolicyID: "p", When: c.when}}}
		dir := t.TempDir()
		raw, _ := json.Marshal(b)
		if err := os.WriteFile(filepath.Join(dir, "rules.json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
		pc := fake.New()
		pc.Surround(rules.Surroundings{Wifi: c.on}, c.hidden...)
		pc.InRange(c.networks...)
		a := core.New(dir, pc, core.NewLog(os.Stderr))
		a.Tick()
		a.LookAround(pc, true)
		if got := len(a.Active()) == 1; got != c.active || pc.Scans() != c.scans || pc.Searches() != c.searches {
			t.Errorf("%s: active %v, %d scans, %d searches", c.name, got, pc.Scans(), pc.Searches())
		}
	}
}

// A policy that applies near the car, from what the computer notices to the plan in force.
func TestPolicyWithTrigger(t *testing.T) {
	set := func(settings map[string]any) map[string]json.RawMessage {
		b, _ := json.Marshal(settings)
		return map[string]json.RawMessage{"settings": b}
	}
	loud := func(n int) map[string]any { return map[string]any{"device.volume_speaker_max": n} }
	b := rules.Bundle{Revision: 1, GeneratedAt: time.Now().Format(time.RFC3339), Device: rules.Device{LoginMode: "default_child", DefaultChildID: "c"},
		Children: []rules.Child{{ID: "c", Settings: loud(30), Variants: []rules.Variant{{Active: []string{"car"}, Set: set(loud(60))}}}},
		Triggers: []rules.PolicyTrigger{{PolicyID: "car", Name: "In the car", When: rules.Trigger{Kind: rules.BluetoothSeen, Name: "Car", Address: "00:11:22:33:44:55"}}}}
	dir := t.TempDir()
	raw, err := json.Marshal(b)
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "rules.json"), raw, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
	pc := fake.New()
	a := core.New(dir, pc, core.NewLog(os.Stderr))
	check := func(what string, look bool, searches int, active bool) {
		t.Helper()
		a.LookAround(pc, look)
		if n := pc.Searches(); n != searches {
			t.Errorf("%s: %d searches, want %d", what, n, searches)
		}
		if got := len(a.Active()) == 1; got != active {
			t.Errorf("%s: active %v", what, got)
		}
		a.Tick()
		if v, most := pc.Plan().Volume, map[bool]int{false: 30, true: 60}[active]; pc.Seat().Active() && (v == nil || v.Speaker != most) {
			t.Errorf("%s: the rules in force allow %+v, want %d", what, v, most)
		}
	}
	a.Tick()
	check("nothing there", false, 1, false)
	check("not due", false, 1, false)
	pc.Surround(rules.Surroundings{}, rules.Nearby{Name: "Car", Address: "00:11:22:33:44:55"})
	check("found when asked", true, 2, true)
	pc.Pass(3 * time.Minute)
	pc.Surround(rules.Surroundings{Connected: []rules.Nearby{{Name: "Car", Address: "00:11:22:33:44:55"}}})
	check("connected needs no search", false, 2, true)
	pc.Surround(rules.Surroundings{})
	n := 2
	for _, wait := range []time.Duration{0, 30, 30, 15, 15, 15} {
		pc.Pass(wait * time.Second)
		n++
		check("missed", false, n, true)
	}
	pc.Pass(15 * time.Second)
	check("missed 7 times", false, n+1, false)

	pc.Change(func(s *core.Seat) { s.Locked = true })
	a.Tick()
	pc.Pass(time.Hour)
	check("locked", true, n+1, false)
}
