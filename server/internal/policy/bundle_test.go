package policy

import (
	"bytes"
	"encoding/json"
	"flag"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Cerothen/themis/server/internal/capabilities"
)

var update = flag.Bool("update", false, "rewrite shared/fixtures/bundle-v2")

const fixtureDir = "../../../shared/fixtures/bundle-v2"

// Fixture is a bundle plus expectations the Kotlin agent checks against
// its own evaluator: at each instant, which window governs.
type Fixture struct {
	Description string   `json:"description"`
	Bundle      Bundle   `json:"bundle"`
	Expect      []Expect `json:"expect"`
}

// Expect is one instant and what must govern it.
type Expect struct {
	At        time.Time `json:"at"`
	ChildID   string    `json:"childId,omitempty"` // empty: nobody signed in
	Mode      string    `json:"mode"`
	WindowRef string    `json:"windowRef"`
	Limit     int       `json:"limitMinutes"`
	EarningID string    `json:"earningId,omitempty"`
	App       string    `json:"app,omitempty"`
	AppAllow  *bool     `json:"appAllowed,omitempty"`
	Active    []string  `json:"active,omitempty"` // policies whose triggers are met
}

func scenarios() map[string]Fixture {
	caps := DeviceCaps{OS: "android", SDK: 34, Tier: "device_owner", Reported: map[string]Capability{"hardware.camera": {Available: true}}}
	mk := func(desc string, child *Policy, dev *Policy, mut func(*BundleInput)) Fixture {
		i := in(child, dev)
		bi := BundleInput{Base: i, Revision: 42, LoginMode: "ask", DefaultChildID: "c1", OverridePinHash: "argon2id$example",
			Lockout: Lockout{ExpireDays: 90, NTPServer: "time.android.com"}, Caps: caps,
			Children: []BundleChildInput{{Child: *i.Child, Credential: &Credential{Kind: "pattern", Hash: "salted$hash"},
				Chores: []Chore{{ID: "ch1", Name: "Make the bed", RewardSeconds: 600, Days: 127}}}}}
		if mut != nil {
			mut(&bi)
		}
		b, err := BuildBundle(spec, capabilities.Get(), bi)
		if err != nil {
			panic(err)
		}
		return Fixture{Description: desc, Bundle: b}
	}
	f := map[string]Fixture{}
	f["layering"] = mk("Two schedules: the higher 08:00-16:00 clips the lower 14:00-21:00; overnight no-access; first-match software",
		&Policy{ID: "pc", Name: "Kids", Items: []Item{{Kind: KindSchedule, Ref: "high"}, {Kind: KindSchedule, Ref: "low"},
			{Kind: KindSoftware, Ref: "homework", Action: "allow"}, {Kind: KindSoftware, Ref: "social", Action: "deny"}}},
		&Policy{ID: "pd", Name: "Tablets", Items: []Item{{Kind: KindSchedule, Ref: "night"}}}, nil)
	f["holidays"] = mk("Holidays replace one schedule's windows: unlimited, first-linked wins, as-Saturday",
		&Policy{ID: "pc", Name: "Kids", Items: []Item{{Kind: KindSchedule, Ref: "hol"}, {Kind: KindSchedule, Ref: "asday"}}}, nil, nil)
	f["override-temp"] = mk("The child's earning override wins; a temporary no-access window outranks every schedule; nobody signed in gets device policies only",
		&Policy{ID: "pc", Name: "Kids", Items: []Item{{Kind: KindSchedule, Ref: "high"}}},
		&Policy{ID: "pd", Name: "Tablets", Settings: map[string]any{"time.outside_windows": "unlimited"}},
		func(bi *BundleInput) {
			bi.Children[0].Child.EarningOverride = "words"
			bi.Children[0].Temp = []TempWindow{{ID: "t1", Mode: "no_access", Starts: monday.Add(time.Hour), Ends: monday.Add(2 * time.Hour)}}
		})
	f["triggers"] = mk("Two policies with triggers: the one above the normal policy changes its schedule and limit, the one below only adds a rule for an app nothing else names; a device policy with a trigger holds with nobody signed in too",
		&Policy{ID: "pc", Name: "Kids", Items: []Item{{Kind: KindSchedule, Ref: "low"}, {Kind: KindSoftware, Ref: "video", Action: "limit", LimitMinutes: 30}}},
		&Policy{ID: "pd", Name: "At home", Settings: map[string]any{"time.outside_windows": "unlimited"}, Triggers: &Trigger{Kind: "wifi", Name: "Home"}},
		func(bi *BundleInput) {
			ps := bi.Base.Policies
			ps["car"] = Policy{ID: "car", Name: "In the car", Kind: "child", Triggers: &Trigger{Op: "any", Items: []Trigger{{Kind: "bluetooth_connected", Name: "Family car", Address: "00:11:22:AA:BB:CC"},
				{Op: "all", Items: []Trigger{{Kind: "bluetooth_seen", Name: "Car beacon", Address: "00:11:22:AA:BB:DD"}, {Kind: "no_internet"}}}}},
				Items: []Item{{Kind: KindSchedule, Ref: "high"}, {Kind: KindSoftware, Ref: "video", Action: "limit", LimitMinutes: 45}}}
			ps["below"] = Policy{ID: "below", Name: "Charging", Kind: "child", Triggers: &Trigger{Kind: "charging"},
				Items: []Item{{Kind: KindSoftware, Ref: "video", Action: "deny"}, {Kind: KindSoftware, Ref: "social", Action: "deny"}}}
			bi.Children[0].Child.Policies = []string{"car", "pc", "below"}
		})
	for name, fx := range f {
		for _, hh := range []string{"03:00", "09:00", "11:30", "15:00", "16:30", "22:00"} {
			for _, day := range []int{0, 1, 3, 5} {
				h, m, _ := clock(hh)
				at := time.Date(2026, 12, 21+day, h, m, 0, 0, toronto)
				for _, c := range states(append([]BundleChild{fx.Bundle.NoChild}, fx.Bundle.Children...)) {
					s, ok := Effective{Segments: c.Segments}.At(at)
					if !ok {
						panic("no segment")
					}
					x := Expect{At: at, ChildID: c.ID, Mode: s.Mode, WindowRef: s.WindowRef, Limit: s.LimitMinutes, EarningID: s.EarningID, Active: c.active}
					if len(c.Software) > 0 && hh == "09:00" && day == 0 {
						e := Effective{Software: c.Software, Settings: map[string]Value{"software.unmatched": {Value: c.Settings["software.unmatched"]}}}
						for _, app := range []string{"com.video", "com.chat", "org.unknown"} {
							mm := e.MatchApp(app)
							allowed := mm.Allowed
							y := x
							y.App, y.AppAllow = app, &allowed
							fx.Expect = append(fx.Expect, y)
						}
						continue
					}
					fx.Expect = append(fx.Expect, x)
				}
			}
		}
		f[name] = fx
	}
	return f
}

type state struct {
	BundleChild
	active []string
}

// states are the rules without any policy with triggers, and each variant, as a device works them out.
func states(cs []BundleChild) []state {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	var out []state
	for _, c := range cs {
		out = append(out, state{c, nil})
		plain, err := json.Marshal(c)
		must(err)
		for _, v := range c.Variants {
			fields := map[string]json.RawMessage{}
			must(json.Unmarshal(plain, &fields))
			maps.Copy(fields, v.Set)
			b, err := json.Marshal(fields)
			must(err)
			var x BundleChild // a new one: decoding into c would change c
			must(json.Unmarshal(b, &x))
			out = append(out, state{x, v.Active})
		}
	}
	return out
}

func TestFixtures(t *testing.T) {
	for name, fx := range scenarios() {
		got, err := json.MarshalIndent(fx, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, '\n')
		if strings.Contains(string(got), ": null") {
			t.Errorf("%s: bundle has nulls", name)
		}
		path := filepath.Join(fixtureDir, name+".json")
		if *update {
			if err := os.MkdirAll(fixtureDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v (run go test ./internal/policy -run TestFixtures -update)", name, err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s.json is stale: run go test ./internal/policy -run TestFixtures -update", name)
		}
	}
}

func TestBundleShape(t *testing.T) {
	fx := scenarios()["override-temp"]
	b := fx.Bundle
	if b.Version != 2 || len(b.Children) != 1 || b.Children[0].Credential.Kind != "pattern" || len(b.Children[0].Chores) != 1 {
		t.Fatalf("bundle: %+v", b)
	}
	if b.NoChild.ID != "" || len(b.NoChild.Arcade) != 0 {
		t.Error("nobody-signed-in part must have no child data")
	}
	if b.Children[0].NotApplied != 0 && b.Children[0].NotApplied > 50 {
		t.Error("implausible not-applied count")
	}
	if _, ok := b.Children[0].Settings["time.outside_windows"]; !ok {
		t.Error("settings must be plain resolved values")
	}
}

// Arithmetic goes along whenever there is anything to play, for a device on which nothing else runs.
func TestBasicGameAlwaysTravels(t *testing.T) {
	i := in(&Policy{ID: "pc", Name: "Kids", Settings: map[string]any{"games.arcade": true}}, nil)
	i.Child.Arcade = []ArcadeEntry{{GameID: "g1"}}
	b, err := BuildBundle(spec, capabilities.Get(), BundleInput{Base: i, LoginMode: "ask", Caps: DeviceCaps{OS: "windows"},
		Children:    []BundleChildInput{{Child: *i.Child}},
		CustomGames: []CustomGame{{Key: BasicGame}, {Key: "never-used"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(b.CustomGames) != 1 || b.CustomGames[0].Key != BasicGame {
		t.Errorf("games: %+v", b.CustomGames)
	}
}
