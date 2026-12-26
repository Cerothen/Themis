package policy

import (
	"strings"
	"testing"
	"time"

	"github.com/Cerothen/themis/server/internal/capabilities"
	"github.com/Cerothen/themis/server/internal/policyspec"
)

var spec = func() policyspec.Spec {
	s, err := policyspec.Load()
	if err != nil {
		panic(err)
	}
	return s
}()

var toronto, _ = time.LoadLocation("America/Toronto")

// monday is Monday 2026-12-21 10:00 in Toronto.
var monday = time.Date(2026, 12, 21, 10, 0, 0, 0, toronto)

func defaults(os string) map[string]any {
	out := map[string]any{}
	for _, s := range spec.Settings {
		if v, ok := s.DefaultFor(os); ok {
			out[s.Key] = v
		}
	}
	return out
}

func lib() Library {
	return Library{
		Software: map[string]SoftwareGroup{
			"homework": {ID: "homework", Name: "Homework", OS: "android", Packages: []string{"org.school", "com.video"}},
			"video":    {ID: "video", Name: "Video", OS: "android", Packages: []string{"com.video"}},
			"social":   {ID: "social", Name: "Social", OS: "android", Packages: []string{"com.video", "com.chat"}},
			"winapps":  {ID: "winapps", Name: "Win", OS: "windows", Packages: []string{"com.chat"}},
		},
		Hardware: map[string]HardwareGroup{
			"cam": {ID: "cam", Name: "No camera", OS: "android", Features: []HardwareFeature{{"camera", "block"}, {"bluetooth", "allow"}}},
			"bt":  {ID: "bt", Name: "No bluetooth", OS: "android", Features: []HardwareFeature{{"bluetooth", "block"}, {"camera", "allow"}}},
			"nfc": {ID: "nfc", Name: "No NFC", OS: "android", Features: []HardwareFeature{{"nfc", "block"}}},
		},
		Wifi: map[string]WifiGroup{
			"home":  {ID: "home", Name: "Home", Networks: []WifiNetwork{{SSID: "House", Action: "add", Password: "pw"}, {SSID: "Cafe", Action: "allow", Password: "leak"}}},
			"block": {ID: "block", Name: "Blocked", Networks: []WifiNetwork{{SSID: "House", Action: "block"}, {SSID: "Mall", Action: "block"}}},
		},
		Domains: map[string]DomainGroup{
			"bad":  {ID: "bad", Name: "Bad", Domains: []string{"example.com"}},
			"good": {ID: "good", Name: "Good", Domains: []string{"school.example.com", "example.com"}},
		},
		Phones: map[string]PhoneGroup{
			"family": {ID: "family", Name: "Family", Numbers: []string{"+1 (416) 555-0100"}},
			"deny":   {ID: "deny", Name: "Deny", Numbers: []string{"4165550100", "911"}},
		},
		Places: map[string]Place{"school": {ID: "school", Name: "School", Lat: 43.6, Lon: -79.4, RadiusM: 200}},
		Schedules: map[string]Schedule{
			"high":  {ID: "high", Name: "High", Windows: []Window{{Days: 127, Start: "08:00", End: "16:00", Mode: "time_limited", LimitMinutes: 60, EarningAllowed: true, EarningID: "math", AllowBank: true}}},
			"low":   {ID: "low", Name: "Low", Windows: []Window{{Days: 127, Start: "14:00", End: "21:00", Mode: "time_limited", LimitMinutes: 90}}},
			"night": {ID: "night", Name: "Night", Windows: []Window{{Days: 127, Start: "21:00", End: "07:00", Mode: "no_access", LockStatusBar: true}}},
			"hol":   {ID: "hol", Name: "With holidays", Holidays: []string{"xmas", "xmas2"}, Windows: []Window{{Days: 31, Start: "15:00", End: "17:00", Mode: "time_limited", LimitMinutes: 30}, {Days: 96, Start: "09:00", End: "19:00", Mode: "unlimited", EarningAllowed: true, EarningID: "math"}}},
			"asday": {ID: "asday", Name: "As Saturday", Holidays: []string{"sat"}, Windows: []Window{{Days: 31, Start: "15:00", End: "17:00", Mode: "time_limited", LimitMinutes: 30}, {Days: 32, Start: "10:00", End: "12:00", Mode: "time_limited", LimitMinutes: 45}}},
			"dst":   {ID: "dst", Name: "DST", Windows: []Window{{Days: 127, Start: "01:00", End: "04:00", Mode: "unlimited"}}},
		},
		Holidays: map[string]Holiday{
			"xmas":  {ID: "xmas", Name: "Christmas", StartDate: "2026-12-24", EndDate: "2026-12-26", Behavior: "unlimited"},
			"xmas2": {ID: "xmas2", Name: "Later", StartDate: "2026-12-26", EndDate: "2026-12-27", Behavior: "no_access"},
			"sat":   {ID: "sat", Name: "Like Saturday", StartDate: "2026-12-22", EndDate: "2026-12-22", Behavior: "as_day", Weekday: 6},
		},
		Earnings: map[string]Earning{
			"math": {ID: "math", Name: "Math", SecondsPerCorrect: 60, MaxMinutesPerWindow: 30, Bankable: true,
				Items: []EarningItem{{GameGroupID: "gg", Weight: new(1), GradeOffset: new(-1), TimeMultiplierPct: new(200)}, {GameID: "g1", Weight: new(3), GradeOffset: new(0)}}},
			"words": {ID: "words", Name: "Words", SecondsPerCorrect: 30, Items: []EarningItem{{GameID: "g3", Weight: new(2)}}},
		},
		Games: map[string]Game{
			"g1": {ID: "g1", Key: "arithmetic", Name: "Arithmetic", Type: "builtin", GradeMin: -1, GradeMax: 8},
			"g2": {ID: "g2", Key: "balance", Name: "Scale Balancer", Type: "builtin", GradeMin: -1, GradeMax: 8},
			"g3": {ID: "g3", Key: "word_forge", Name: "Word Forge", Type: "builtin", GradeMin: -1, GradeMax: 8},
		},
		GameGroups: map[string]GameGroup{"gg": {ID: "gg", Name: "Math games", Games: []string{"g1", "g2"}}},
	}
}

// in builds an input: child policies and device policies hold the given items and settings.
func in(child *Policy, device *Policy) Input {
	ps := map[string]Policy{
		"def-android": {ID: "def-android", Name: "Default Android", Kind: "device", OS: "android", IsDefault: true, Settings: defaults("android")},
		"def-windows": {ID: "def-windows", Name: "Default Windows", Kind: "device", OS: "windows", IsDefault: true, Settings: defaults("windows")},
	}
	c := &Child{ID: "c1", Name: "Ada", Grade: "2"}
	d := Device{ID: "d1", OS: "android", Timezone: "America/Toronto", SDK: 34, Tier: "device_owner"}
	if child != nil {
		child.Kind = "child"
		ps[child.ID] = *child
		c.Policies = []string{child.ID}
	}
	if device != nil {
		device.Kind, device.OS = "device", "android"
		ps[device.ID] = *device
		d.Policies = []string{device.ID}
	}
	return Input{Policies: ps, Library: lib(), Child: c, Device: d, Now: monday}
}

func resolve(t *testing.T, i Input) Effective {
	t.Helper()
	e, err := Resolve(spec, i)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestSettingsChain(t *testing.T) {
	cases := []struct {
		name       string
		child, dev map[string]any
		key        string
		want       any
		from       string
		noChild    bool
	}{
		{"default only", nil, nil, "games.arcade", false, "def-android", false},
		{"child wins", map[string]any{"games.arcade": true}, map[string]any{"games.arcade": false}, "games.arcade", true, "pc", false},
		{"unset passes to device", map[string]any{}, map[string]any{"device.checkin_minutes": 7}, "device.checkin_minutes", 7, "pd", false},
		{"no child ignores child policy", map[string]any{"games.arcade": true}, nil, "games.arcade", false, "def-android", true},
		{"no child uses device policy", nil, map[string]any{"device.no_child_access": "unrestricted"}, "device.no_child_access", "unrestricted", "pd", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			i := in(&Policy{ID: "pc", Name: "Kids", Settings: c.child}, &Policy{ID: "pd", Name: "Tablets", Settings: c.dev})
			if c.noChild {
				i.Child = nil
			}
			e := resolve(t, i)
			v := e.Settings[c.key]
			if v.Value != c.want || v.Source.PolicyID != c.from {
				t.Errorf("%s = %v from %s, want %v from %s", c.key, v.Value, v.Source.PolicyID, c.want, c.from)
			}
			if e.NoChild != c.noChild {
				t.Error("NoChild flag wrong")
			}
		})
	}
}

func TestOtherOSSettingsAndLinkErrors(t *testing.T) {
	e := resolve(t, in(&Policy{ID: "pc", Settings: map[string]any{"windows.block_task_manager": false}}, nil))
	if _, ok := e.Settings["windows.block_task_manager"]; ok {
		t.Error("a Windows setting resolved on Android")
	}
	if _, ok := e.Settings["android.settings_guard"]; !ok {
		t.Error("Android setting missing")
	}
	i := in(nil, nil)
	i.Device.Policies = []string{"def-windows"}
	if _, err := Resolve(spec, i); err == nil {
		t.Error("linking a default or other-OS policy must fail")
	}
	i = in(nil, nil)
	i.Child.Policies = []string{"nope"}
	if _, err := Resolve(spec, i); err == nil {
		t.Error("unknown policy must fail")
	}
	i = in(nil, nil)
	i.Device.OS = "macos"
	if _, err := Resolve(spec, i); err == nil {
		t.Error("missing default must fail")
	}
}

func TestFirstMatch(t *testing.T) {
	child := &Policy{ID: "pc", Name: "Kids", Items: []Item{
		{Kind: KindSoftware, Ref: "homework", Action: "allow"},
		{Kind: KindSoftware, Ref: "social", Action: "deny"},
		{Kind: KindSoftware, Ref: "winapps", Action: "allow"},
		{Kind: KindDomain, Ref: "bad", Action: "deny"},
		{Kind: KindPhone, Ref: "deny", Action: "deny"},
	}}
	dev := &Policy{ID: "pd", Name: "Tablets", Items: []Item{
		{Kind: KindDomain, Ref: "good", Action: "allow"},
		{Kind: KindPhone, Ref: "family", Action: "allow"},
	}}
	e := resolve(t, in(child, dev))
	tests := []struct {
		name    string
		m       Match
		allowed bool
		block   string
	}{
		{"app in both: higher Allow wins", e.MatchApp("com.video"), true, "homework"},
		{"app only in Deny", e.MatchApp("com.chat"), false, "social"},
		{"app in no group follows software.unmatched", e.MatchApp("com.other"), true, ""},
		{"subdomain of a denied domain", e.MatchDomain("www.EXAMPLE.com."), false, "bad"},
		{"child deny outranks device allow", e.MatchDomain("school.example.com"), false, "bad"},
		{"unknown domain", e.MatchDomain("kids.org"), true, ""},
		{"same number with country code, child deny first", e.MatchNumber("+14165550100"), false, "deny"},
		{"emergency always allowed", e.MatchNumber("911"), true, ""},
	}
	for _, c := range tests {
		got := ""
		if c.m.Source != nil {
			got = c.m.Source.BlockID
		}
		if c.m.Allowed != c.allowed || got != c.block {
			t.Errorf("%s: allowed %v by %q, want %v by %q (%s)", c.name, c.m.Allowed, got, c.allowed, c.block, c.m.Reason)
		}
	}
	if len(e.Software) != 2 {
		t.Errorf("the Windows group must not apply on Android: %d groups", len(e.Software))
	}
}

func TestHardwareAndWifi(t *testing.T) {
	child := &Policy{ID: "pc", Name: "Kids", Items: []Item{{Kind: KindHardware, Ref: "cam"}, {Kind: KindWifi, Ref: "home"}}}
	dev := &Policy{ID: "pd", Name: "Tablets", Settings: map[string]any{"wifi.unmatched": "block"}, Items: []Item{{Kind: KindHardware, Ref: "bt"}, {Kind: KindWifi, Ref: "block"}}}
	e := resolve(t, in(child, dev))
	if e.Hardware["camera"].Action != "block" || e.Hardware["bluetooth"].Action != "allow" || e.Hardware["bluetooth"].Source.BlockID != "cam" {
		t.Errorf("hardware first match wrong: %+v", e.Hardware)
	}
	if e.Hardware["*"].Action != "allow" {
		t.Error("unmatched hardware defaults to allow")
	}
	if m := e.MatchWifi("House"); m.Action != "add" || !m.Allowed {
		t.Errorf("House: %+v", m)
	}
	if m := e.MatchWifi("Mall"); m.Allowed {
		t.Error("Mall must be blocked")
	}
	if m := e.MatchWifi("Neighbour"); m.Allowed {
		t.Error("wifi.unmatched = block must block unknown networks")
	}
	for _, w := range e.Wifi {
		if w.SSID == "Cafe" && w.Password != "" {
			t.Error("a password leaked for a network that is only allowed")
		}
	}
}

func seg(t *testing.T, e Effective, hhmm string, day int) Segment {
	t.Helper()
	h, m, _ := clock(hhmm)
	at := time.Date(2026, 12, 21+day, h, m, 0, 0, toronto)
	s, ok := e.At(at)
	if !ok {
		t.Fatalf("no segment at %s", at)
	}
	return s
}

func schedules(ids ...string) *Policy {
	p := &Policy{ID: "pc", Name: "Kids"}
	for _, id := range ids {
		p.Items = append(p.Items, Item{Kind: KindSchedule, Ref: id})
	}
	return p
}

func TestLayering(t *testing.T) {
	e := resolve(t, in(schedules("high", "low"), nil))
	cases := []struct {
		at, mode, ref string
		limit         int
	}{
		{"07:00", "no_access", "outside/2026-12-21", 0},
		{"09:00", "time_limited", "high/0/2026-12-21", 60},
		{"15:00", "time_limited", "high/0/2026-12-21", 60},
		{"16:00", "time_limited", "low/0/2026-12-21", 90}, // clipped, keeps its own limit and ref
		{"20:59", "time_limited", "low/0/2026-12-21", 90},
		{"21:00", "no_access", "outside/2026-12-21", 0},
	}
	for _, c := range cases {
		s := seg(t, e, c.at, 0)
		if s.Mode != c.mode || s.WindowRef != c.ref || s.LimitMinutes != c.limit {
			t.Errorf("%s: %s %s %d, want %s %s %d", c.at, s.Mode, s.WindowRef, s.LimitMinutes, c.mode, c.ref, c.limit)
		}
	}
	if s := seg(t, e, "16:00", 0); !s.Start.Equal(time.Date(2026, 12, 21, 16, 0, 0, 0, toronto)) || !s.End.Equal(time.Date(2026, 12, 21, 21, 0, 0, 0, toronto)) {
		t.Errorf("clipped segment %v to %v", s.Start, s.End)
	}
	// Lower layer first: the low window now governs 14:00-21:00.
	e = resolve(t, in(schedules("low", "high"), nil))
	if s := seg(t, e, "15:00", 0); s.WindowRef != "low/0/2026-12-21" {
		t.Errorf("order not respected: %s", s.WindowRef)
	}
}

func TestSegmentsCoverEightDaysWithoutGaps(t *testing.T) {
	e := resolve(t, in(schedules("high", "low", "night"), nil))
	start := time.Date(2026, 12, 21, 0, 0, 0, 0, toronto)
	if !e.Segments[0].Start.Equal(start) || !e.Segments[len(e.Segments)-1].End.Equal(start.AddDate(0, 0, 8)) {
		t.Fatalf("coverage %v to %v", e.Segments[0].Start, e.Segments[len(e.Segments)-1].End)
	}
	for i := 1; i < len(e.Segments); i++ {
		if !e.Segments[i].Start.Equal(e.Segments[i-1].End) {
			t.Fatalf("gap or overlap at %d", i)
		}
		if e.Segments[i].WindowRef == e.Segments[i-1].WindowRef {
			t.Fatalf("unmerged neighbours at %d", i)
		}
	}
	// Overnight: the Sunday-night window covers early Monday morning.
	if s := seg(t, e, "03:00", 0); s.WindowRef != "night/0/2026-12-20" || !s.LockStatusBar {
		t.Errorf("overnight from the day before: %+v", s)
	}
}

func TestHolidays(t *testing.T) {
	e := resolve(t, in(schedules("hol", "low"), nil))
	// Thursday 24th: unlimited all day replaces only that schedule's windows and outranks the lower one.
	if s := seg(t, e, "18:00", 3); s.Mode != "unlimited" || s.HolidayID != "xmas" || s.EarningAllowed {
		t.Errorf("holiday: %+v", s)
	}
	// Saturday 26th is in both holidays: the first linked wins.
	if s := seg(t, e, "12:00", 5); s.HolidayID != "xmas" {
		t.Errorf("first holiday must win: %+v", s)
	}
	// Sunday 27th only the second: no access all day, even where the lower schedule has a window.
	if s := seg(t, e, "15:00", 6); s.Mode != "no_access" || s.HolidayID != "xmas2" {
		t.Errorf("second holiday: %+v", s)
	}
	// Monday: ordinary.
	if s := seg(t, e, "15:30", 0); s.WindowRef != "hol/0/2026-12-21" {
		t.Errorf("ordinary day: %+v", s)
	}
	// As-Saturday on Tuesday 22nd: Saturday's window (index 1) runs instead of the weekday one.
	e = resolve(t, in(schedules("asday"), nil))
	if s := seg(t, e, "11:00", 1); s.WindowRef != "asday/1/2026-12-22" || s.LimitMinutes != 45 || s.HolidayID != "sat" {
		t.Errorf("as_day: %+v", s)
	}
	if s := seg(t, e, "15:30", 1); s.Mode != "no_access" {
		t.Errorf("weekday window must not run on an as-Saturday holiday: %+v", s)
	}
}

func TestEarningOverrideTempWindowsAndOutside(t *testing.T) {
	i := in(schedules("high"), &Policy{ID: "pd", Settings: map[string]any{"time.outside_windows": "unlimited"}})
	e := resolve(t, i)
	if s := seg(t, e, "09:00", 0); s.EarningID != "math" || !s.AllowBank {
		t.Errorf("window earning: %+v", s)
	}
	p := e.Earnings["math"]
	if len(p.Games) != 2 || p.Games[0].Key != "arithmetic" || p.Games[0].Weight != 3 || p.Games[0].GradeOffset != 0 || p.Games[0].TimeMultiplierPct != 200 || p.Games[1].Key != "balance" || p.Games[1].GradeOffset != -1 {
		t.Errorf("profile games: %+v", p.Games)
	}
	if s := seg(t, e, "18:00", 0); s.Mode != "unlimited" || !strings.HasPrefix(s.WindowRef, "outside/") {
		t.Errorf("outside follows the setting: %+v", s)
	}

	i.Child.EarningOverride = "words"
	i.Temp = []TempWindow{{ID: "t1", Mode: "no_access", Starts: monday.Add(time.Hour), Ends: monday.Add(2 * time.Hour)}}
	e = resolve(t, i)
	if s := seg(t, e, "09:00", 0); s.EarningID != "words" {
		t.Errorf("override must win: %+v", s)
	}
	if _, ok := e.Earnings["math"]; ok {
		t.Error("unused earning in profiles")
	}
	if s := seg(t, e, "11:30", 0); s.Mode != "no_access" || s.WindowRef != "temp/t1" {
		t.Errorf("temp window must outrank: %+v", s)
	}
	if s := seg(t, e, "12:30", 0); s.WindowRef != "high/0/2026-12-21" {
		t.Errorf("after the temp window: %+v", s)
	}
}

func TestMix(t *testing.T) {
	lib := in(nil, nil).Library
	lib.GameGroups = map[string]GameGroup{
		"numbers": {ID: "numbers", Games: []string{"g1", "g2"}},
		"double":  {ID: "double", Games: []string{"g2", "g3"}},
	}
	lib.Games["fun"] = Game{ID: "fun", Key: "puzzle", Arcade: true}
	lib.Games["own"] = Game{ID: "own", Key: "custom:own"}
	none := func(v int) Modifier { return Modifier{Value: v} }
	from := func(g string, v int) Modifier { return Modifier{Value: v, Source: "group", GameGroupID: g} }
	own := func(v int) Modifier { return Modifier{Value: v, Source: "game"} }
	numbers := EarningItem{GameGroupID: "numbers", Weight: new(4), GradeOffset: new(1)}
	double := EarningItem{GameGroupID: "double", Weight: new(2), TimeMultiplierPct: new(200)}
	type want struct{ weight, offset, pct Modifier }
	for _, c := range []struct {
		name  string
		items []EarningItem
		want  map[string]want
	}{
		{"the upper group decides, what it leaves out comes from the next", []EarningItem{numbers, double}, map[string]want{
			"arithmetic": {from("numbers", 4), from("numbers", 1), none(100)},
			"balance":    {from("numbers", 4), from("numbers", 1), from("double", 200)},
			"word_forge": {from("double", 2), none(0), from("double", 200)}}},
		{"the other way round", []EarningItem{double, numbers}, map[string]want{
			"balance": {from("double", 2), from("numbers", 1), from("double", 200)}}},
		{"a game's own values go first wherever it stands", []EarningItem{numbers, double, {GameID: "g2", Weight: new(1), TimeMultiplierPct: new(50)}}, map[string]want{
			"balance": {own(1), from("numbers", 1), own(50)}}},
		{"no list is every learning game of the server", nil, map[string]want{
			"arithmetic": {none(1), none(0), none(100)}, "balance": {none(1), none(0), none(100)}, "word_forge": {none(1), none(0), none(100)}}},
	} {
		got := map[string]want{}
		for _, g := range Mix(lib, c.items) {
			if _, twice := got[g.Key]; twice {
				t.Errorf("%s: %s is there twice", c.name, g.Key)
			}
			got[g.Key] = want{g.Weight, g.GradeOffset, g.TimeMultiplierPct}
		}
		if len(got) != 3 {
			t.Errorf("%s: %d games, want 3", c.name, len(got))
		}
		for k, w := range c.want {
			if got[k] != w {
				t.Errorf("%s: %s is %+v, want %+v", c.name, k, got[k], w)
			}
		}
	}
}

func TestDST(t *testing.T) {
	i := in(schedules("dst"), nil)
	i.Now = time.Date(2027, 3, 14, 0, 30, 0, 0, toronto) // clocks jump 02:00 -> 03:00
	e := resolve(t, i)
	s, _ := e.At(time.Date(2027, 3, 14, 1, 30, 0, 0, toronto))
	if d := s.End.Sub(s.Start); d != 2*time.Hour {
		t.Errorf("01:00-04:00 on the spring-forward night lasts %v, want 2h", d)
	}
}

func TestArcade(t *testing.T) {
	i := in(&Policy{ID: "pc", Settings: map[string]any{"games.arcade": true}}, nil)
	i.Child.Arcade = []ArcadeEntry{{GameGroupID: "gg"}, {GameID: "g1"}, {GameID: "g3"}}
	e := resolve(t, i)
	if len(e.Arcade) != 3 || e.Arcade[0].Key != "arithmetic" || e.Arcade[2].Key != "word_forge" {
		t.Errorf("arcade: %+v", e.Arcade)
	}
	i = in(&Policy{ID: "pc", Settings: map[string]any{"games.arcade": false}}, nil)
	i.Child.Arcade = []ArcadeEntry{{GameID: "g1"}}
	if e := resolve(t, i); len(e.Arcade) != 0 {
		t.Error("games.arcade off must hide the list")
	}
}

func TestNotApplied(t *testing.T) {
	m := capabilities.Get()
	child := &Policy{ID: "pc", Name: "Kids", Items: []Item{{Kind: KindHardware, Ref: "cam"}, {Kind: KindHardware, Ref: "nfc"}}}
	e := resolve(t, in(child, nil))
	reasons := func(c DeviceCaps) map[string]string {
		out := map[string]string{}
		for _, n := range NotAppliedFor(e, spec, m, c) {
			out[n.Feature] = n.Reason
		}
		return out
	}
	full := map[string]Capability{"hardware.camera": {Available: true}}
	got := reasons(DeviceCaps{OS: "android", SDK: 30, Tier: "device_owner", Reported: full})
	if got["hardware.nfc"] != ReasonOSVersion || got["hardware.camera"] != "" {
		t.Errorf("sdk 30: %v", got)
	}
	got = reasons(DeviceCaps{OS: "android", SDK: 34, Tier: "accessibility", Reported: full})
	if got["hardware.camera"] != ReasonControlTier {
		t.Errorf("accessibility tier: %v", got)
	}
	got = reasons(DeviceCaps{OS: "android", SDK: 34, Tier: "device_owner"})
	if got["hardware.camera"] != ReasonNotReported {
		t.Errorf("nothing reported: %v", got)
	}
	got = reasons(DeviceCaps{OS: "android", SDK: 34, Tier: "device_owner", Reported: map[string]Capability{"hardware.camera": {Available: false, Reason: "service off"}}})
	if got["hardware.camera"] != ReasonPermissionMissing {
		t.Errorf("reported unavailable: %v", got)
	}
	got = reasons(DeviceCaps{OS: "ios", Reported: full})
	if got["calls.log"] != ReasonOSUnsupported {
		t.Errorf("ios: %v", got)
	}
}

func TestPreview(t *testing.T) {
	child := &Policy{ID: "pc", Name: "Kids", Items: []Item{{Kind: KindSchedule, Ref: "high"}, {Kind: KindSoftware, Ref: "social", Action: "deny"}}}
	r, err := Preview(spec, capabilities.Get(), in(child, nil), DeviceCaps{OS: "android", SDK: 34, Tier: "device_owner"}, Tests{App: "com.chat", Number: "112", SSID: "X"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Window == nil || r.Window.WindowRef != "high/0/2026-12-21" {
		t.Errorf("window at now: %+v", r.Window)
	}
	if r.Tests["app"].Allowed || !r.Tests["number"].Allowed || !r.Tests["wifi"].Allowed {
		t.Errorf("tests: %+v", r.Tests)
	}
	if len(r.NotApplied) == 0 {
		t.Error("nothing reported must list not_reported items")
	}
}
