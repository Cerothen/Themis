package rules

import (
	"path"
	"slices"
	"strings"
	"time"

	"github.com/Cerothen/themis/shared/screentime"
)

// Why something is blocked.
const (
	NoChild        = "no_child"        // nobody has signed in
	OutsideWindows = "outside_windows" // no window applies right now
	NoAccessNow    = "no_access"       // the window in force is No access
	TimeUp         = "time_up"
	DailyLimit     = "daily_limit"
	AlwaysBlocked  = "always_blocked" // a parent turned this app off
	AppLimit       = "app_limit"      // the daily limit of the app's group is used up
	NotInAccount   = "not_in_account" // not in the list of apps for this user account
)

// App is a running program. A parent names it in a software group by any of its keys.
type App struct {
	// Keys are the names it answers to, lower case: a Store app's package family name, or a
	// program's file name and its original file name, so renaming it doesn't help.
	Keys []string
	// Path is where it is, lower case with forward slashes.
	Path string
	// Publisher is who signed it, lower case.
	Publisher string
	// System belongs to Windows, and is never blocked for being unlisted.
	System bool
	// Essential is never blocked at all.
	Essential bool
	// Part is a part of the system and not something a child chose to use, such as the settings.
	Part bool
}

// Shell is Windows' desktop and file manager, what a launcher is on a tablet.
const Shell = "explorer.exe"

// ID is the app's name in reports.
func (a App) ID() string {
	if len(a.Keys) == 0 {
		return ""
	}
	return a.Keys[0]
}

func norm(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), `\`, "/")
}

// Matches reports whether an entry of a software group names the app: a key, "publisher:<name>",
// or a path in which * stands for anything within a folder and a trailing * for all below it.
func (a App) Matches(entry string) bool {
	e := norm(entry)
	if e == "" {
		return false
	}
	if p, ok := strings.CutPrefix(e, "publisher:"); ok {
		return a.Publisher != "" && a.Publisher == strings.TrimSpace(p)
	}
	if strings.Contains(e, "/") {
		if dir, ok := strings.CutSuffix(e, "/*"); ok && strings.HasPrefix(a.Path, dir+"/") {
			return true
		}
		ok, _ := path.Match(e, a.Path)
		return ok
	}
	for _, k := range a.Keys {
		if k == e {
			return true
		}
	}
	return false
}

func (a App) in(entries []string) bool {
	for _, e := range entries {
		if a.Matches(e) {
			return true
		}
	}
	return false
}

// Verdict says whether an app may run. Counted says whether its time uses the child's limits.
type Verdict struct {
	Reason  string // empty when allowed
	Counted bool
	Source  *Source
}

// Blocked reports a refusal.
func (v Verdict) Blocked() bool { return v.Reason != "" }

// Policy is the enforcement decision at one moment.
type Policy struct {
	Bundle  *Bundle
	Child   *Child // nil when nobody is signed in
	Rules   *Child // the child's, or the device's own while nobody is signed in
	Account Account
	Now     time.Time
	Zone    *time.Location
	Today   string
	Slot    *Slot
	Paused  bool

	// Remaining is the tighter of the first two: what every page, notice and bar shows as time left.
	WindowRemaining, DailyRemaining, Remaining *int64

	// Planned is what is left of the banked time that the child withdrew, on any device; it can be put
	// back. Free is what is in the bank. Added is all they withdrew, and Banked how much of Remaining
	// comes from the bank; it is used last.
	Planned, Free, Added, Banked int64

	// UsedOfTotal is what the child used so far of the time that Remaining is the rest of.
	UsedOfTotal int64

	// Reason is why apps that follow the schedule are blocked right now; empty when they may run.
	Reason string

	used    map[string]int64
	apps    map[string]App
	windows []screentime.Window
	account *screentime.Account
}

// Input is what a decision needs.
type Input struct {
	Bundle  *Bundle
	Account Account
	Child   *Child
	Now     time.Time
	Zone    *time.Location
	Entries []Entry
	Paused  bool // by the override PIN or a command
	// UsedToday is the child's seconds per app today on all their devices, and Apps what is known
	// about those on this one: a group's apps count together.
	UsedToday map[string]int64
	Apps      map[string]App
	Local     []TempWindow
	// Known are the windows that the server tells besides those of the bundle.
	Known []screentime.Window
	// Bank is the balance of the child's bank, as [Bank] tells it.
	Bank int64
	// WindowsOnly leaves out granted time that outlasts its window.
	WindowsOnly bool
}

func ptr(n int64) *int64 { return &n }

// Decide works out the policy.
func Decide(in Input) *Policy {
	p := &Policy{Bundle: in.Bundle, Child: in.Child, Rules: in.Child, Account: in.Account, Now: in.Now, Zone: in.Zone,
		Today: in.Now.In(in.Zone).Format(time.DateOnly), used: in.UsedToday, apps: in.Apps}
	if p.Rules == nil {
		p.Rules = &in.Bundle.NoChild
	}
	p.Slot = At(p.Rules, in.Now, in.Zone, in.Local)
	p.windows = windows(p.Rules, in.Now, in.Zone, in.Local, in.Known)
	es := plain(in.Entries)
	if p.Child == nil {
		es = nil
	}
	p.account = screentime.Replay(p.windows, es, in.Now)
	p.Paused = in.Paused || in.Account.Exempt || (p.Slot != nil && p.Slot.Mode == Pause)
	if p.Child != nil {
		// Granted time goes on after its window wherever the child has no access otherwise, but not
		// over a temporary window.
		if g, ok := p.account.Extra(); ok && !in.WindowsOnly && p.Slot != nil && p.Slot.Mode == NoAccess && !strings.HasPrefix(p.Slot.Ref, "temp/") {
			ref := ExtraRef + g.Ref
			p.Slot = &Slot{Ref: ref, Extra: true, Segment: Segment{Start: p.Slot.Start, End: g.Ends, Mode: TimeLimited, WindowRef: ref}}
		}
		if p.Slot != nil && p.Slot.Mode == TimeLimited {
			p.WindowRemaining = ptr(p.account.Left(p.Slot.Ref))
		}
		if n := p.Rules.Int("time.daily_limit_minutes", 0); n > 0 {
			left, _ := p.account.Day(n, p.Today, in.Zone, es)
			p.DailyRemaining = &left
		}
		p.Planned, p.Added, p.Free = p.account.Pool, p.account.Withdrawn, max(in.Bank+p.account.Unsettled(es), 0)
	}
	switch w, d := p.WindowRemaining, p.DailyRemaining; {
	case w != nil && (d == nil || *w <= *d):
		p.Remaining, p.UsedOfTotal = w, p.account.Used[strings.TrimPrefix(p.Slot.Ref, ExtraRef)]
	case d != nil:
		p.Remaining = d
		_, p.UsedOfTotal = p.account.Day(0, p.Today, in.Zone, es)
	}
	if p.WindowRemaining != nil && !p.Slot.Extra {
		p.Banked = min(p.Planned, *p.Remaining)
	}
	switch {
	case p.Paused:
	case p.SignInOnly():
		p.Reason = NoChild
	case p.Slot == nil || (p.Slot.Mode == NoAccess && p.Slot.Outside()):
		if p.Child != nil {
			p.Reason = OutsideWindows
		}
	case p.Slot.Mode == NoAccess:
		p.Reason = NoAccessNow
	case daily0(p.WindowRemaining):
		p.Reason = TimeUp
	case daily0(p.DailyRemaining):
		p.Reason = DailyLimit
	}
	return p
}

// Counts reports whether the child's time has to be noted, also where nothing limits it now.
func (p *Policy) Counts() bool {
	return p.Child != nil && !p.Paused && (p.Remaining != nil || p.account.Counts())
}

// Pots are what time is paid from, in this order: what is left of the window's own, granted time,
// and withdrawn banked time. All use counts in every window that covers it.
type Pots struct {
	Windows     []Pot     `json:"windows"`
	Granted     int64     `json:"granted"`
	GrantedEnds time.Time `json:"grantedEnds"` // without use until then
	Banked      int64     `json:"banked"`
	BankedEnds  time.Time `json:"bankedEnds"`
}

// Pot is the time of one limited window.
type Pot struct {
	Ref   string    `json:"ref"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	Left  int64     `json:"left"`
}

// Pots tells them for the windows that have not ended.
func (p *Policy) Pots() Pots {
	out := Pots{Windows: []Pot{}, Banked: p.account.Pool, BankedEnds: p.account.PoolEnds}
	for _, w := range p.windows {
		if !w.Limited || !w.End.After(p.Now) {
			continue
		}
		left, ok := p.account.Own[w.Ref]
		if !ok { // it hasn't begun
			left = w.Limit
		}
		out.Windows = append(out.Windows, Pot{w.Ref, w.Start, w.End, left + p.account.Added[w.Ref]})
	}
	for _, g := range p.account.Grants {
		if g.Left > 0 {
			out.Granted, out.GrantedEnds = out.Granted+g.Left, g.Ends
		}
	}
	return out
}

// OverBy is the seconds used past the limit of the window that applies: devices that were offline
// could not see each other's time.
func (p *Policy) OverBy() int64 { return p.account.Over[p.Slot.Ref] }

// Edge reports whether a window begins or ends after one moment and not after another. Time used
// before and after it has to stay apart.
func (p *Policy) Edge(after, until time.Time) bool {
	in := func(t time.Time) bool { return t.After(after) && !t.After(until) }
	return slices.ContainsFunc(p.windows, func(w screentime.Window) bool { return in(w.Start) || in(w.End) })
}

// UsesBank reports whether the child may withdraw banked time now. A server that doesn't tell
// whole windows can't take note of it either.
func (p *Policy) UsesBank() bool {
	return p.Child != nil && !p.Paused && p.Slot != nil && p.Slot.Mode == TimeLimited && p.Slot.AllowBank &&
		!slices.ContainsFunc(p.Child.Segments, func(s Segment) bool { return s.WindowStart.IsZero() })
}

// OffersBank reports whether to ask the child how much banked time to use.
func (p *Policy) OffersBank() bool {
	return p.UsesBank() && !daily0(p.DailyRemaining) && *p.WindowRemaining <= 120 && p.Planned == 0 && p.Free > 0
}

// SignInOnly reports that nobody is signed in and the device only offers sign-in.
func (p *Policy) SignInOnly() bool {
	return p.Child == nil && !p.Account.Exempt && p.Rules.Text("device.no_child_access", "sign_in_only") != "unrestricted"
}

func (p *Policy) rule(a App) *Rule {
	for i := range p.Rules.Software {
		if a.in(p.Rules.Software[i].Entries) {
			return &p.Rules.Software[i]
		}
	}
	return nil
}

// AppSecondsLeft is what is left today under the limit of the app's group, or nil without one.
func (p *Policy) AppSecondsLeft(a App) *int64 {
	r := p.rule(a)
	if r == nil || r.Action != "limit" || r.LimitMinutes <= 0 {
		return nil
	}
	n := int64(r.LimitMinutes) * 60
	for key, s := range p.used {
		other, ok := p.apps[key]
		if !ok {
			other = App{Keys: []string{key}}
		}
		if p.rule(other) == r {
			n -= s
		}
	}
	return ptr(max(n, 0))
}

// UsesTime reports whether time in an app uses the child's time while something limits it. Only
// the system's own programs may not.
func (p *Policy) UsesTime(a App) bool {
	system := p.Rules.Flag("time.count_system_apps", false)
	if a.Essential {
		return system && a.ID() == Shell
	}
	if !a.Part {
		return true
	}
	if r := p.rule(a); r != nil { // under the schedule or a limit, a parent wants it counted
		return r.Action != "allow" && r.Action != "deny"
	}
	return system
}

// Shows reports whether the child sees time in an app: not for parts of the system that don't
// use their time.
func (p *Policy) Shows(a App) bool { return !a.Part && !a.Essential || p.UsesTime(a) }

// Verdict decides about one app.
func (p *Policy) Verdict(a App) Verdict {
	if p.Paused {
		return Verdict{}
	}
	if a.Essential {
		return Verdict{Counted: p.Counts() && p.Reason == "" && p.UsesTime(a)}
	}
	if p.SignInOnly() {
		return Verdict{Reason: NoChild}
	}
	only := p.Account.OnlyApps
	if only == nil {
		only = p.Bundle.Device.OnlyApps
	}
	if only != nil && !a.System && !a.in(only.Packages) {
		return Verdict{Reason: NotInAccount}
	}
	r := p.rule(a)
	switch {
	case r == nil:
		if !a.System && p.Rules.Text("software.unmatched", "allow") == "deny" {
			return Verdict{Reason: AlwaysBlocked}
		}
	case r.Action == "deny":
		return Verdict{Reason: AlwaysBlocked, Source: &r.Source}
	case r.Action == "allow":
		return Verdict{}
	}
	if n := p.AppSecondsLeft(a); daily0(n) {
		return Verdict{Reason: AppLimit, Source: &r.Source}
	}
	if p.Reason == "" {
		return Verdict{Counted: p.Counts() && p.UsesTime(a)}
	}
	if p.Reason == NoAccessNow && a.in(p.Rules.WindowGroups[p.Slot.SoftwareGroup]) {
		return Verdict{}
	}
	v := Verdict{Reason: p.Reason}
	if p.Slot != nil && p.Reason != DailyLimit {
		v.Source = p.Slot.Source
	}
	return v
}

// Earning is the profile of the current window, when answers earn time now.
func (p *Policy) Earning() *EarningProfile {
	if p.Child == nil || p.Paused || p.Slot == nil || !p.Slot.EarningAllowed {
		return nil
	}
	if e, ok := p.Child.Earnings[p.Slot.EarningID]; ok {
		return &e
	}
	// A temporary window names no profile; the child's own is used then, the same one every time.
	best := ""
	for id := range p.Child.Earnings {
		if best == "" || id < best {
			best = id
		}
	}
	if e, ok := p.Child.Earnings[best]; ok {
		return &e
	}
	return nil
}

// WarnAt are the minutes left at which the child is warned.
var WarnAt = []int64{10, 5, 1}

// Crossed is the warning mark passed going from before to after seconds left, or 0.
func Crossed(before, after *int64) int64 {
	if before == nil || after == nil {
		return 0
	}
	var hit int64
	for _, m := range WarnAt {
		if *before > m*60 && *after <= m*60 {
			hit = m
		}
	}
	return hit
}
