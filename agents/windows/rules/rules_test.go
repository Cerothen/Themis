package rules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type fixture struct {
	Bundle Bundle
	Expect []struct {
		At                                       time.Time
		ChildID, Mode, WindowRef, EarningID, App string
		LimitMinutes                             int
		AppAllowed                               bool
		Active                                   []string
	}
}

func load(t *testing.T, name string) fixture {
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var f fixture
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(name, err)
	}
	return f
}

const fixtures = "../../../shared/fixtures/bundle-v2/"

// The same bundles and decisions the server and the Android agent are held to.
func TestFixtures(t *testing.T) {
	files, _ := filepath.Glob(fixtures + "*.json")
	if len(files) < 3 {
		t.Fatal("fixtures are missing")
	}
	for _, name := range files {
		f := load(t, name)
		zone, err := time.LoadLocation(f.Bundle.Device.Timezone)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range f.Expect {
			b := f.Bundle.During(e.Active)
			p := Decide(Input{Bundle: b, Child: b.Child(e.ChildID), Now: e.At, Zone: zone})
			s := p.Slot
			if s == nil || s.Mode != e.Mode || s.Ref != e.WindowRef || s.LimitMinutes != e.LimitMinutes || s.EarningID != e.EarningID {
				t.Errorf("%s %v %s: %+v, want %+v", filepath.Base(name), e.At, e.ChildID, s, e)
			}
			if e.App != "" && e.ChildID != "" {
				if v := p.Verdict(App{Keys: []string{e.App}}); (v.Reason == AlwaysBlocked) == e.AppAllowed {
					t.Errorf("%s %v %s: %+v", filepath.Base(name), e.At, e.App, v)
				}
			}
		}
	}
}

func TestOfflineRepeatsThePlainWeek(t *testing.T) {
	f := load(t, fixtures+"layering.json")
	zone, _ := time.LoadLocation(f.Bundle.Device.Timezone)
	at, _ := time.Parse(time.RFC3339, "2026-12-22T09:00:00-05:00")
	c := &f.Bundle.Children[0]
	fresh, later := At(c, at, zone, nil, nil), At(c, at.In(zone).AddDate(0, 0, 13*7), zone, nil, nil) // across the clock change
	if !later.Stale || later.Mode != fresh.Mode || refDay(later.Ref) != "2027-03-23" || later.Start.In(zone).Format("15:04") != fresh.Start.In(zone).Format("15:04") {
		t.Errorf("%+v\n%+v", fresh, later)
	}
}

func TestNewTemporaryWindowReplacesTheOneBefore(t *testing.T) {
	h := func(n int) time.Time { return time.Date(2026, 12, 22, n, 0, 0, 0, time.UTC) }
	day := Segment{Start: h(0), End: h(24), Mode: TimeLimited, LimitMinutes: 60, WindowRef: "s/0/2026-12-22"}
	c := &Child{ID: "kid", Segments: []Segment{{Start: h(9), End: h(18), Mode: NoAccess, WindowRef: "temp/old"}}, Week: []Segment{day}}
	local := []TempWindow{{ID: "new", ChildID: "kid", Mode: Unlimited, StartsAt: h(12), EndsAt: h(13)}}
	for at, want := range map[int]string{11: "temp/old", 12: "temp/new", 13: day.WindowRef} {
		if s := At(c, h(at), time.UTC, local, nil); s.Ref != want || s.Stale {
			t.Errorf("%d: %+v, want %s", at, s, want)
		}
	}
	// One started later elsewhere counts at once.
	c.Segments = []Segment{{Start: h(12).Add(time.Minute), End: h(13), Mode: NoAccess, WindowRef: "temp/later"}}
	if s := At(c, h(12).Add(2*time.Minute), time.UTC, local, nil); s.Ref != "temp/later" {
		t.Errorf("%+v", s)
	}
}

func now() time.Time { return time.Date(2026, 12, 22, 16, 0, 0, 0, time.UTC) }

func child(settings map[string]any, seg Segment, soft ...Rule) *Bundle {
	seg.Start, seg.End, seg.WindowRef = now().Add(-time.Hour), now().Add(time.Hour), "s/w/2026-12-22"
	return &Bundle{Children: []Child{{ID: "c", Settings: settings, Segments: []Segment{seg}, Software: soft}}}
}

func decide(b *Bundle, a Account, used map[string]int64, es ...Entry) *Policy {
	return Decide(Input{Bundle: b, Account: a, Child: b.Current(a, ""), Now: now(), Zone: time.UTC, Entries: es, UsedToday: used})
}

func TestPartsOfTheSystem(t *testing.T) {
	game, phone := App{Keys: []string{"game.exe"}}, App{Keys: []string{"lockapp.exe"}, Essential: true}
	shell, settings := App{Keys: []string{Shell}, Essential: true}, App{Keys: []string{"settings"}, System: true, Part: true}
	limited, on := Segment{Mode: TimeLimited, LimitMinutes: 30}, map[string]any{"time.count_system_apps": true}
	group := func(action string) Rule { return Rule{Action: action, Entries: []string{"settings"}} }
	for name, c := range map[string]struct {
		b    *Bundle
		app  App
		want bool
	}{
		"a game":                       {child(nil, limited), game, true},
		"settings":                     {child(nil, limited), settings, false},
		"the desktop":                  {child(nil, limited), shell, false},
		"settings, on":                 {child(on, limited), settings, true},
		"the desktop, on":              {child(on, limited), shell, true},
		"the lock screen, on":          {child(on, limited), phone, false},
		"settings under the schedule":  {child(nil, limited, group("schedule")), settings, true},
		"settings always open, and on": {child(on, limited, group("allow")), settings, false},
	} {
		p := decide(c.b, Account{}, nil)
		if v := p.Verdict(c.app); v.Blocked() || v.Counted != c.want || p.Shows(c.app) != c.want {
			t.Errorf("%s: %+v, shown %v", name, v, p.Shows(c.app))
		}
	}
	if v := decide(child(on, Segment{Mode: NoAccess}), Account{}, nil).Verdict(shell); v.Blocked() || v.Counted {
		t.Error("the desktop without time", v)
	}
}

func TestVerdicts(t *testing.T) {
	game := App{Keys: []string{"game.exe"}, Path: "c:/games/fun/game.exe", Publisher: "fun inc."}
	note := App{Keys: []string{"notepad.exe"}, System: true}
	shell := App{Keys: []string{"explorer.exe"}, System: true, Essential: true}
	limited := Segment{Mode: TimeLimited, LimitMinutes: 30}
	spent := Entry{Kind: Used, Seconds: 1800, Ref: "s/w/2026-12-22"}

	p := decide(child(nil, limited), Account{}, nil, Entry{Kind: Used, Seconds: 600, Ref: "s/w/2026-12-22"})
	if v := p.Verdict(game); v.Blocked() || !v.Counted || *p.Remaining != 1200 {
		t.Error(v, *p.Remaining)
	}
	p = decide(child(nil, limited), Account{}, nil, spent)
	if p.Verdict(game).Reason != TimeUp || p.Verdict(note).Reason != TimeUp || p.Verdict(shell).Blocked() {
		t.Error("time is up", p.Verdict(game), p.Verdict(shell))
	}
	for _, entry := range []string{"GAME.exe", `C:\Games\*`, `c:\games\fun\*.exe`, "publisher:Fun Inc."} {
		p = decide(child(nil, limited, Rule{Action: "allow", Entries: []string{entry}}), Account{}, nil, spent)
		if p.Verdict(game).Blocked() {
			t.Errorf("%s should always be allowed", entry)
		}
		p = decide(child(map[string]any{"software.unmatched": "deny"}, limited, Rule{Action: "schedule", Entries: []string{entry}}), Account{}, nil, spent)
		if p.Verdict(game).Reason != TimeUp {
			t.Errorf("%s should follow the schedule", entry)
		}
		p = decide(child(map[string]any{"software.unmatched": "deny"}, limited, Rule{Action: "schedule", Entries: []string{entry}}), Account{}, nil)
		if v := p.Verdict(game); v.Blocked() || !v.Counted {
			t.Errorf("%s should be open and counted while there is time", entry)
		}
		p = decide(child(nil, Segment{Mode: Unlimited}, Rule{Action: "deny", Entries: []string{entry}}), Account{}, nil)
		if p.Verdict(game).Reason != AlwaysBlocked || p.Verdict(note).Blocked() {
			t.Errorf("%s should be blocked", entry)
		}
	}
	p = decide(child(map[string]any{"software.unmatched": "deny"}, Segment{Mode: Unlimited}), Account{}, nil)
	if !p.Verdict(game).Blocked() || p.Verdict(note).Blocked() {
		t.Error("what isn't listed is blocked, except Windows itself")
	}
	p = decide(child(nil, Segment{Mode: Unlimited}), Account{OnlyApps: &OnlyApps{Packages: []string{"other.exe"}}}, nil)
	if p.Verdict(game).Reason != NotInAccount || p.Verdict(note).Blocked() {
		t.Error("the account's list", p.Verdict(game))
	}
	group := Rule{Action: "limit", LimitMinutes: 10, Entries: []string{"game.exe", "other.exe"}}
	p = decide(child(nil, Segment{Mode: Unlimited}, group), Account{}, map[string]int64{"game.exe": 200, "other.exe": 300, "third.exe": 900})
	if n := p.AppSecondsLeft(game); n == nil || *n != 100 {
		t.Error("a group's apps count together", n)
	}
	p = decide(child(nil, limited), Account{Exempt: true}, nil, spent)
	if p.Verdict(game).Blocked() || p.Reason != "" {
		t.Error("a parent's account has no rules")
	}
	b := child(nil, limited)
	b.Device.LoginMode = "ask"
	p = decide(b, Account{}, nil)
	if p.Child != nil || p.Reason != NoChild || p.Verdict(game).Reason != NoChild || p.Verdict(shell).Blocked() {
		t.Error("somebody has to sign in", p.Reason)
	}
	if b.Current(Account{ChildID: "c"}, "") == nil {
		t.Error("the account's own child needs no sign-in")
	}
}

func TestBank(t *testing.T) {
	s := &Slot{Ref: "r", Segment: Segment{Mode: TimeLimited, LimitMinutes: 1, AllowBank: true}}
	es := []Entry{{Kind: Used, Seconds: 60, Ref: "r", Seq: 1}}
	if n := BankToSpend(s, es, PlannedBank(s, es, nil, 90, 500), nil); n != 60 {
		t.Error(n)
	}
	es = append(es, Entry{Kind: BankSpent, Seconds: 60, Ref: "r", Seq: 2}, Entry{Kind: Used, Seconds: 20, Ref: "r", Seq: 3})
	if n := UnusedDraw(s, es, nil); n != 40 {
		t.Error(n)
	}
	if n := Bank(es, 100, 1); n != 40 {
		t.Error(n)
	}
	zero := int64(0)
	if BankToSpend(s, es[:1], 90, &zero) != 0 {
		t.Error("the day's limit comes first")
	}
}

func TestBankedTimeAddedToAWindowIsPartOfTheTimeLeft(t *testing.T) {
	ref := "s/0/2026-01-05"
	noon := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
	used := func(n int64) Entry { return Entry{Kind: Used, Seconds: n, Ref: ref, At: noon} }
	drawn := func(n int64) Entry { return Entry{Kind: BankSpent, Seconds: n, Ref: ref, At: noon} }
	for _, x := range []struct {
		es                                []Entry
		allowance, bank                   int64
		daily                             int
		total, banked, free, added, plan_ int64
	}{
		{[]Entry{used(1800)}, 0, 2400, 0, 1800, 0, 2400, 0, 0},
		{[]Entry{used(1800)}, 1200, 2400, 0, 3000, 1200, 1200, 1200, 1200},
		{[]Entry{used(3630), drawn(60)}, 1200, 2340, 0, 1170, 1170, 1200, 1200, 1140}, // half of the first minute is used
		{[]Entry{used(3630), drawn(60)}, 60, 2340, 0, 30, 30, 2340, 60, 0},            // put back
		{[]Entry{used(1800)}, 1200, 60, 0, 1860, 60, 0, 60, 60},                       // used on another device meanwhile
		{[]Entry{used(1800)}, 1200, 2400, 70, 2400, 1200, 1200, 1200, 1200},           // the day's limit holds
		{[]Entry{used(1800), {Kind: Earned, Seconds: 300, Ref: ref, At: noon}, drawn(300)}, 1200, 2400, 0, 3300, 1200, 1200, 1200, 1200},
	} {
		c := Child{ID: "c", Settings: map[string]any{"time.daily_limit_minutes": float64(x.daily)}, Earnings: map[string]EarningProfile{"e": {MaxMinutesPerWindow: 30}},
			Segments: []Segment{{Start: noon.Add(-time.Hour), End: noon.Add(time.Hour), Mode: TimeLimited, LimitMinutes: 60, AllowBank: true, EarningAllowed: true, EarningID: "e", WindowRef: ref}}}
		p := Decide(Input{Bundle: &Bundle{Children: []Child{c}}, Child: &c, Now: noon, Zone: time.UTC, Entries: x.es, Bank: x.bank, Allowance: func(string) int64 { return x.allowance }})
		if got, want := [5]int64{*p.Total, p.Banked, p.Free, p.Added, p.Planned}, [5]int64{x.total, x.banked, x.free, x.added, x.plan_}; got != want {
			t.Errorf("%+v: %v, want %v", x, got, want)
		}
		if p.UsedOfTotal != x.es[0].Seconds {
			t.Errorf("%+v: used %v of it", x, p.UsedOfTotal)
		}
	}
	// An iPhone measured ten minutes of banked time while the agent didn't run.
	s := &Slot{Ref: ref, Segment: Segment{Mode: TimeLimited, LimitMinutes: 60, AllowBank: true}}
	if n := BankToSpend(s, []Entry{used(4200)}, 1200, nil); n != 660 {
		t.Error(n)
	}
}

func TestGrantedTimeOutlastsItsWindow(t *testing.T) {
	eight := time.Date(2026, 1, 5, 20, 0, 0, 0, time.UTC)
	w, bed := "s/0/2026-01-05", "bed/0/2026-01-05"
	c := Child{ID: "c", Segments: []Segment{
		{Start: eight.Add(-5 * time.Hour), End: eight, Mode: TimeLimited, LimitMinutes: 60, AllowBank: true, WindowRef: w},
		{Start: eight, End: eight.Add(4 * time.Hour), Mode: NoAccess, WindowRef: bed},
	}}
	b := &Bundle{Children: []Child{c}}
	used := func(minutes, after int64, ref string) Entry {
		return Entry{Kind: Used, Seconds: minutes * 60, Ref: ref, At: eight.Add(time.Duration(after) * time.Minute)}
	}
	granted := func(after int) Entry {
		return Entry{Kind: Granted, Seconds: 1800, Ref: w, At: eight.Add(time.Duration(after) * time.Minute)}
	}
	early := []Entry{used(50, -5, w), granted(-10)}
	on := append(early[:2:2], used(20, 20, ExtraRef+w))
	left := []Entry{used(60, -240, w), granted(-240), used(20, -220, w)}
	for _, x := range []struct {
		after       int
		es          []Entry
		reason      string
		left        int64
		windowsOnly bool
	}{
		{-1, early, "", 2400, false},
		{10, early, "", 1800, false},
		{25, early, NoAccessNow, 0, false}, // 30 minutes without use
		{10, early, NoAccessNow, 0, true},
		{45, on, "", 600, false},
		{50, on, NoAccessNow, 0, false},
		{30, append(on[:3:3], used(10, 30, ExtraRef+w)), NoAccessNow, 0, false},
		{1, []Entry{used(80, -1, w), granted(-60)}, "", 600, false},
		{0, []Entry{used(90, -2, w), granted(-120), {Kind: BankSpent, Seconds: 60, Ref: w, At: eight}}, NoAccessNow, 0, false},
		{-191, left, "", 600, false},
		{-190, left, TimeUp, 0, false},
		{-120, append(left[:3:3], granted(-120)), "", 1800, false},
		{-180, []Entry{used(10, -290, w), granted(-290), used(5, -180, w)}, "", 2700, false}, // the window's own time stays
	} {
		now := eight.Add(time.Duration(x.after) * time.Minute)
		p := Decide(Input{Bundle: b, Child: &c, Now: now, Zone: time.UTC, WindowsOnly: x.windowsOnly, Entries: Lapse(&c, nil, x.es, now, time.UTC)})
		if p.Reason != x.reason || x.reason == "" && (p.Remaining == nil || *p.Remaining != x.left) {
			t.Errorf("%+v: %q %v", x, p.Reason, p.Remaining)
		}
	}
}

func TestGrantedTimeGivesWayToTheNextWindow(t *testing.T) {
	eight := time.Date(2026, 1, 5, 20, 0, 0, 0, time.UTC)
	w, late := "s/0/2026-01-05", "late/0/2026-01-05"
	at := func(minutes int) time.Time { return eight.Add(time.Duration(minutes) * time.Minute) }
	forty := []Entry{{Kind: Used, Seconds: 3600, Ref: w, At: at(-10)}, {Kind: Granted, Seconds: 2400, Ref: w, At: at(-10)}}
	for _, x := range []struct {
		mode               string
		limit, used, after int
		reason             string
		left               int64
	}{
		{TimeLimited, 30, 0, 0, "", 1800}, // the window's own time
		{TimeLimited, 30, 30, 35, "", 600},
		{TimeLimited, 45, 45, 50, TimeUp, 0},
		{Unlimited, 0, 120, 121, NoAccessNow, 0},
	} {
		c := Child{ID: "c", Segments: []Segment{
			{Start: at(-300), End: eight, Mode: TimeLimited, LimitMinutes: 60, WindowRef: w},
			{Start: eight, End: at(120), Mode: x.mode, LimitMinutes: x.limit, WindowRef: late},
			{Start: at(120), End: at(240), Mode: NoAccess, WindowRef: "bed/0/2026-01-05"},
		}}
		es := forty
		if x.used > 0 {
			es = append(es[:2:2], Entry{Kind: Used, Seconds: int64(x.used) * 60, Ref: late, At: at(min(x.after, 120))})
		}
		p := Decide(Input{Bundle: &Bundle{Children: []Child{c}}, Child: &c, Now: at(x.after), Zone: time.UTC, Entries: Lapse(&c, nil, es, at(x.after), time.UTC)})
		if p.Reason != x.reason || x.reason == "" && (p.Remaining == nil || *p.Remaining != x.left) {
			t.Errorf("%+v: %q %v", x, p.Reason, p.Remaining)
		}
	}
}

func TestMore(t *testing.T) {
	h := HashSecret("4711")
	if !CheckSecret(h, "4711") || CheckSecret(h, "4712") || CheckSecret("x", "") {
		t.Error("secrets")
	}
	f := NewDomainFilter(&Child{Domains: []Rule{{Action: "allow", Entries: []string{"ok.bad.example"}}, {Action: "deny", Entries: []string{"*.Bad.example"}, Lists: []string{"h"}}}},
		func(string) []string { return []string{"ads.example"} })
	for name, want := range map[string]bool{"ok.bad.example": false, "www.bad.example.": true, "bad.example": true, "x.ads.example": true, "notbad.example": false} {
		if f.Blocks(name) != want {
			t.Error(name)
		}
	}
	for in, want := range map[string]string{"https://Example.org/A/": "example.org/A", "how to fly": "", "about:blank": "", "example.org:8080?q=1": "example.org:8080?q=1", "ftp://a.b": ""} {
		if got := CleanURL(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	if SafeName("www.google.co.uk", true, "") == "" || SafeName("mail.google.com", true, "") != "" || SafeName("youtube.com", false, "strict") != "restrict.youtube.com" {
		t.Error("safe names")
	}
	one := []WeightedGame{{Key: "a", Weight: 1}}
	if Offer(one, map[string]bool{"a": true}, true)[0].Key != BasicGame || Offer(nil, nil, true)[0].Key != BasicGame || Offer(one, nil, true)[0].Key != "a" || len(Offer(nil, nil, false)) != 0 {
		t.Error("something is always offered")
	}
	c := SilentClock{}
	c.Contact(1, 1000, 1000)
	c.Tick(1000+400*dayMs, 2000) // the clock was moved, one second passed
	if c.SilentMs != 1000 || c.Expired(Lockout{ExpireDays: 90}) {
		t.Error(c)
	}
	c.Tick(0, 2000+90*dayMs)
	if !c.Expired(Lockout{ExpireDays: 90}) || c.Expired(Lockout{}) {
		t.Error(c)
	}
	var g Tries
	for range 5 {
		if w := g.Wait(); w > 0 {
			t.Error("too early", w)
		}
		g.Take()
		g.Right() // right ones don't count
		g.Take()
	}
	if w := g.Wait(); w < 59*time.Second || w > time.Minute {
		t.Error(w)
	}
	again := Tries{N: g.N} // after a restart
	if w := again.Wait(); w < 59*time.Second || w > time.Minute {
		t.Error(w)
	}
}

// The same answers every agent is held to.
func TestClickedThrough(t *testing.T) {
	b, err := os.ReadFile("../../../shared/fixtures/clicked-through.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []struct {
			Name    string
			Answers []Answer
			Revoked int
		}
	}
	if err := json.Unmarshal(b, &f); err != nil || len(f.Cases) == 0 {
		t.Fatal(err)
	}
	for _, c := range f.Cases {
		if got := len(ClickedThrough(c.Answers)); got != c.Revoked {
			t.Errorf("%s: %d revoked, want %d", c.Name, got, c.Revoked)
		}
	}
}

func TestVaried(t *testing.T) {
	b, err := os.ReadFile("../../../shared/fixtures/game-variety.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []struct {
			EarningProfile
			Played  []string
			Weights []int
		}
	}
	if err := json.Unmarshal(b, &f); err != nil || len(f.Cases) == 0 {
		t.Fatal(err)
	}
	for _, c := range f.Cases {
		got := c.Varied([]WeightedGame{{Key: "a", Weight: 1}, {Key: "b", Weight: 3}}, c.Played)
		if got[0].Weight != c.Weights[0] || got[1].Weight != c.Weights[1] {
			t.Errorf("%s: %v, want %v", c.Name, got, c.Weights)
		}
	}
}

func TestCredit(t *testing.T) {
	b, err := os.ReadFile("../../../shared/fixtures/game-credit.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []struct {
			EarningProfile
			Game    string
			Seconds int64
		}
	}
	if err := json.Unmarshal(b, &f); err != nil || len(f.Cases) == 0 {
		t.Fatal(err)
	}
	for _, c := range f.Cases {
		if got := c.Credit(c.Game); got != c.Seconds {
			t.Errorf("%s: %d s, want %d", c.Name, got, c.Seconds)
		}
	}
}

func TestRevoke(t *testing.T) {
	s := &Slot{Ref: "w", Segment: Segment{Mode: TimeLimited, LimitMinutes: 10, EarningAllowed: true}}
	bankable, lost := &EarningProfile{MaxMinutesPerWindow: 30, Bankable: true}, &EarningProfile{MaxMinutesPerWindow: 30}
	es := []Entry{{Seq: 1, Kind: Earned, Seconds: 90, Ref: "w"}}
	if k, n := Revoke(s, bankable, 90, 40, es); k != Revoked || n != 40 {
		t.Errorf("more than the bank has: %s %d", k, n)
	}
	if n := Bank([]Entry{{Seq: 1, Kind: Revoked, Seconds: 90}}, 200, 0); n != 110 {
		t.Errorf("bank %d", n)
	}
	if n := Earnable(s, bankable, append(es, Entry{Kind: Revoked, Ref: "w"})); n != 0 {
		t.Errorf("earning goes on: %d", n)
	}
	if n := Earnable(s, bankable, append(es, Entry{Kind: Revoked, Ref: "other"})); n != 1710 {
		t.Errorf("another window's: %d", n)
	}
	es = append(es, Entry{Seq: 2, Kind: BankSpent, Seconds: 90, Ref: "w"})
	k, n := Revoke(s, lost, 90, 0, es)
	if r := Remaining(s, append(es, Entry{Kind: k, Seconds: n, Ref: "w"})); k != RevokedWindow || *r != 600 {
		t.Errorf("window: %s %d, %d left", k, n, *r)
	}
}
