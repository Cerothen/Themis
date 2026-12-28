package rules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Cerothen/themis/shared/screentime"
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
	fresh, later := At(c, at, zone, nil), At(c, at.In(zone).AddDate(0, 0, 13*7), zone, nil) // across the clock change
	if !later.Stale || later.Mode != fresh.Mode || screentime.RefDay(later.Ref) != "2027-03-23" || later.Start.In(zone).Format("15:04") != fresh.Start.In(zone).Format("15:04") {
		t.Errorf("%+v\n%+v", fresh, later)
	}
}

func TestNewTemporaryWindowReplacesTheOneBefore(t *testing.T) {
	h := func(n int) time.Time { return time.Date(2026, 12, 22, n, 0, 0, 0, time.UTC) }
	day := Segment{Start: h(0), End: h(24), Mode: TimeLimited, LimitMinutes: 60, WindowRef: "s/0/2026-12-22"}
	c := &Child{ID: "kid", Segments: []Segment{{Start: h(9), End: h(18), Mode: NoAccess, WindowRef: "temp/old"}}, Week: []Segment{day}}
	local := []TempWindow{{ID: "new", ChildID: "kid", Mode: Unlimited, StartsAt: h(12), EndsAt: h(13)}}
	for at, want := range map[int]string{11: "temp/old", 12: "temp/new", 13: day.WindowRef} {
		if s := At(c, h(at), time.UTC, local); s.Ref != want || s.Stale {
			t.Errorf("%d: %+v, want %s", at, s, want)
		}
	}
	// One started later elsewhere counts at once.
	c.Segments = []Segment{{Start: h(12).Add(time.Minute), End: h(13), Mode: NoAccess, WindowRef: "temp/later"}}
	if s := At(c, h(12).Add(2*time.Minute), time.UTC, local); s.Ref != "temp/later" {
		t.Errorf("%+v", s)
	}
}

func now() time.Time { return time.Date(2026, 12, 22, 16, 0, 0, 0, time.UTC) }

func child(settings map[string]any, seg Segment, soft ...Rule) *Bundle {
	seg.WindowStart, seg.WindowEnd = now().Add(-time.Hour), now().Add(time.Hour)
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
	spent := Entry{Kind: Used, Seconds: 1800, Ref: "s/w/2026-12-22", At: now()}

	p := decide(child(nil, limited), Account{}, nil, Entry{Kind: Used, Seconds: 600, Ref: "s/w/2026-12-22", At: now()})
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
	ref := "s/w/2026-12-22"
	at := func(minutes int) time.Time { return now().Add(time.Duration(minutes) * time.Minute) }
	used := func(n int64) Entry { return Entry{Seq: 1, Kind: Used, Seconds: n, Ref: ref, At: now()} }
	out := func(n int64) Entry { return Entry{Seq: 2, Kind: Withdrawn, Seconds: n, Ref: ref, At: now()} }
	b := child(nil, Segment{Mode: TimeLimited, LimitMinutes: 60, AllowBank: true})
	for _, x := range []struct {
		es                             []Entry
		daily                          int
		left, banked, free, added, put int64
		offers                         bool
	}{
		{[]Entry{used(1800)}, 0, 1800, 0, 2400, 0, 0, false},
		{[]Entry{used(3500)}, 0, 100, 0, 2400, 0, 0, true},
		{[]Entry{used(1800), out(1200)}, 0, 3000, 1200, 1200, 1200, 1200, false},
		{[]Entry{out(1200), used(3630)}, 0, 1170, 1170, 1200, 1200, 1170, false}, // half a minute of it is used
		{[]Entry{used(1800), out(1200), {Seq: 3, Kind: Returned, Seconds: 1200, Ref: ref, At: now()}}, 0, 1800, 0, 2400, 0, 0, false},
		{[]Entry{used(1800), out(1200)}, 40, 600, 600, 1200, 1200, 1200, false}, // the day's limit holds
	} {
		b.Children[0].Settings = map[string]any{"time.daily_limit_minutes": float64(x.daily)}
		p := Decide(Input{Bundle: b, Child: &b.Children[0], Now: now(), Zone: time.UTC, Entries: x.es, Bank: Bank(x.es, 2400, 0)})
		if got, want := [5]int64{*p.Remaining, p.Banked, p.Free, p.Added, p.Planned}, [5]int64{x.left, x.banked, x.free, x.added, x.put}; got != want || p.OffersBank() != x.offers {
			t.Errorf("%+v: %v, want %v; offers %v", x, got, want, p.OffersBank())
		}
	}
	// After two hours it is in the bank again, before the server notes that and after.
	es := []Entry{out(600)}
	back := append(es, Entry{Kind: Returned, Ref: "auto", Seconds: 600, At: at(120)})
	for _, x := range []struct {
		after    int
		es       []Entry
		bank     int64
		put, all int64
	}{{119, es, 0, 600, 0}, {121, es, 0, 0, 600}, {121, back, 600, 0, 600}} {
		p := Decide(Input{Bundle: b, Child: &b.Children[0], Now: at(x.after), Zone: time.UTC, Entries: x.es, Bank: x.bank})
		if p.Planned != x.put || p.Free != x.all {
			t.Errorf("%+v: %d out, %d in the bank", x, p.Planned, p.Free)
		}
	}
	// A server that doesn't know the kinds of entries can't take note of it.
	b.Children[0].Segments[0].WindowStart = time.Time{}
	if decide(b, Account{}, nil).UsesBank() {
		t.Error("an old server")
	}
}

// How time counts is tested in shared/screentime; here, that the agent finds the windows.
func TestAllUseCountsInTheWindow(t *testing.T) {
	h := func(n float64) time.Time {
		return time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC).Add(time.Duration(n * float64(time.Hour)))
	}
	a := func(from, to float64) Segment {
		return Segment{Start: h(from), End: h(to), WindowStart: h(8), WindowEnd: h(16), Mode: TimeLimited, LimitMinutes: 60, WindowRef: "a/0/2026-12-22"}
	}
	b := Segment{Start: h(11), End: h(13), WindowStart: h(11), WindowEnd: h(13), Mode: TimeLimited, LimitMinutes: 90, WindowRef: "b/0/2026-12-22"}
	used := func(ref string, until float64, minutes int64) Entry {
		return Entry{Kind: Used, Ref: ref, Seconds: minutes * 60, At: h(until)}
	}
	free := TempWindow{ID: "free", ChildID: "c", Mode: Unlimited, StartsAt: h(11), EndsAt: h(13)}
	for name, x := range map[string]struct {
		segments []Segment
		local    []TempWindow
		es       []Entry
		at       float64
		left     int64
	}{
		"your example":    {[]Segment{a(8, 11), b, a(13, 16)}, nil, []Entry{used("a/0/2026-12-22", 9, 40), used(b.WindowRef, 12, 10)}, 13, 10},
		"used up":         {[]Segment{a(8, 11), b, a(13, 16)}, nil, []Entry{used("a/0/2026-12-22", 9, 40), used(b.WindowRef, 12, 50)}, 13, 0},
		"without a limit": {[]Segment{a(8, 16)}, []TempWindow{free}, []Entry{used("a/0/2026-12-22", 9, 40), used("temp/free", 12, 10)}, 13, 10},
	} {
		c := Child{ID: "c", Segments: x.segments}
		in := Input{Bundle: &Bundle{Children: []Child{c}}, Child: &c, Now: h(x.at), Zone: time.UTC, Entries: x.es, Local: x.local}
		if p := Decide(in); *p.Remaining != x.left*60 {
			t.Errorf("%s: %d s left", name, *p.Remaining)
		}
		// Offline for four weeks: the plain week, with the edges worked out for a server that doesn't tell.
		c.Segments = nil
		for _, s := range x.segments {
			s.WindowStart, s.WindowEnd = time.Time{}, time.Time{}
			c.Week = append(c.Week, s)
		}
		for i := range in.Entries {
			in.Entries[i].At = in.Entries[i].At.AddDate(0, 0, 28)
			in.Entries[i].Ref = strings.Replace(in.Entries[i].Ref, "2026-12-22", "2027-01-19", 1)
		}
		if len(in.Local) > 0 {
			in.Local = []TempWindow{{ID: "free", ChildID: "c", Mode: Unlimited, StartsAt: h(11).AddDate(0, 0, 28), EndsAt: h(13).AddDate(0, 0, 28)}}
			if in.Now = h(12).AddDate(0, 0, 28); !Decide(in).Counts() {
				t.Error("time in a window without a limit has to be noted")
			}
		}
		in.Now = h(x.at).AddDate(0, 0, 28)
		if p := Decide(in); p.Remaining == nil || *p.Remaining != x.left*60 {
			t.Errorf("%s, four weeks offline: %v %+v", name, p.Remaining, p.Slot)
		}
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
		p := Decide(Input{Bundle: b, Child: &c, Now: now, Zone: time.UTC, WindowsOnly: x.windowsOnly, Entries: x.es})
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
		{TimeLimited, 30, 0, 0, "", 2400}, // the window's own time, then what is left of the granted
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
		p := Decide(Input{Bundle: &Bundle{Children: []Child{c}}, Child: &c, Now: at(x.after), Zone: time.UTC, Entries: es})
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
	b := child(nil, Segment{Mode: TimeLimited, LimitMinutes: 10, EarningAllowed: true, EarningID: "e"})
	es := []Entry{{Seq: 1, Kind: Earned, Seconds: 90, Ref: "s/w/2026-12-22", At: now()}}
	profile := func(bankable bool) *EarningProfile {
		e := EarningProfile{MaxMinutesPerWindow: 30, Bankable: bankable}
		b.Children[0].Earnings = map[string]EarningProfile{"e": e}
		return &e
	}
	kept := profile(true)
	p := Decide(Input{Bundle: b, Child: &b.Children[0], Now: now(), Zone: time.UTC, Entries: es, Bank: 40})
	if k, n := p.Revoke(90); k != Revoked || n != 40 {
		t.Errorf("more than the bank has: %s %d", k, n)
	}
	if n := Bank([]Entry{{Seq: 1, Kind: Revoked, Seconds: 90}}, 200, 0); n != 110 {
		t.Errorf("bank %d", n)
	}
	if n := Earnable(p.Slot, kept, append(es, Entry{Kind: Revoked, Ref: p.Slot.Ref})); n != 0 {
		t.Errorf("earning goes on: %d", n)
	}
	if n := Earnable(p.Slot, kept, append(es, Entry{Kind: Revoked, Ref: "other"})); n != 1710 {
		t.Errorf("another window's: %d", n)
	}
	profile(false)
	es = append(es, Entry{Seq: 2, Kind: BankSpent, Seconds: 90, Ref: p.Slot.Ref, At: now()})
	k, n := decide(b, Account{}, nil, es...).Revoke(200)
	if left := *decide(b, Account{}, nil, append(es, Entry{Kind: k, Seconds: n, Ref: p.Slot.Ref, At: now()})...).Remaining; k != RevokedWindow || n != 90 || left != 600 {
		t.Errorf("window: %s %d, %d left", k, n, left)
	}
}
