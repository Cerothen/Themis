package core

import (
	"slices"
	"strings"
	"time"

	"github.com/Cerothen/themis/agents/windows/rules"
)

// Ahead is what the rules will say over the next days if nothing changes. An iPhone doesn't let the
// agent run while the child uses other apps, so a small part of it that the system starts at set
// moments works through this instead (agents/ios).
type Ahead struct {
	Made time.Time `json:"made"`
	// Released: the server stayed away too long, so nothing is restricted.
	Released bool   `json:"released"`
	Child    string `json:"child"` // id, empty when nobody is signed in
	Steps    []Step `json:"steps"` // in order; each lasts until the next
	Groups   []Lot  `json:"groups"`
	// Time is what use since then is paid from.
	Time rules.Pots `json:"time"`
	// Blocked are apps that never run now, and Sites web addresses that never open.
	Blocked     []string `json:"blocked"`
	Sites       []string `json:"sites"`
	KeepApps    bool     `json:"keepApps"`    // apps can't be deleted
	ReportUsage bool     `json:"reportUsage"` // parents see time per app group
}

// Step is a stretch of time with the same rules.
type Step struct {
	At time.Time `json:"at"`
	// All: every app is blocked except the groups in Open. Otherwise only those in Shut are.
	All    bool     `json:"all"`
	Reason string   `json:"reason"`
	Rule   string   `json:"rule"` // what parents call the rule, when the child may know
	Open   []string `json:"open"`
	Shut   []string `json:"shut"`
	Ref    string   `json:"ref"` // the window, for the ledger
	Day    string   `json:"day"`
	// Seconds of use left in the window and on this day; null without a limit.
	Left    *int64 `json:"left"`
	DayLeft *int64 `json:"dayLeft"`
	Counts  bool   `json:"counts"` // use has to be noted, also without a limit now
}

// Lot is a software group as the rules use it.
type Lot struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	Apps []string `json:"apps"`
	// Left is what remains of the group's own limit today, and Limit what a new day starts with.
	Left  *int64 `json:"left"`
	Limit *int64 `json:"limit"`
	// Always: it stays open when time is up.
	Always bool `json:"always"`
}

// Used is time the system measured while the agent didn't run.
type Used struct {
	Child   string    `json:"child"`
	Ref     string    `json:"ref"`
	Group   string    `json:"group"` // of its own limit; empty for the whole device
	Seconds int64     `json:"seconds"`
	Counted bool      `json:"counted"` // uses the child's time
	At      time.Time `json:"at"`
}

const (
	maxSteps    = 16
	aheadFor    = 4 * 24 * time.Hour
	wholeDevice = "all-apps"
)

// Ahead works out the next steps.
func (a *Agent) Ahead() Ahead {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.Now()
	out := Ahead{Made: now, Released: a.lockout() == "released", Steps: []Step{}, Groups: []Lot{}, Time: rules.Pots{Windows: []rules.Pot{}}, Blocked: []string{}, Sites: []string{}}
	first := a.policy()
	if first == nil || out.Released {
		return out
	}
	r := first.Rules
	software := r.Software
	if b, c := a.rulesAt(a.triggersUntil()); c != nil && b != a.rules { // the steps after that know other groups
		software = append(slices.Clone(software), c.Software...)
	}
	if first.Child != nil {
		out.Child = first.Child.ID
	}
	out.Time = first.Pots()
	out.KeepApps, out.ReportUsage = r.Flag("ios.block_app_removal", true), r.Flag("software.report_usage", true)
	add := func(l Lot) {
		if len(l.Apps) > 0 && !slices.ContainsFunc(out.Groups, func(x Lot) bool { return x.ID == l.ID }) {
			out.Groups = append(out.Groups, l)
		}
	}
	for i := range software {
		g := &software[i]
		l := Lot{ID: g.Source.BlockID, Name: g.Source.Label(), Apps: g.Entries, Always: g.Action == "allow"}
		if g.Action == "limit" && g.LimitMinutes > 0 && len(g.Entries) > 0 {
			n := int64(g.LimitMinutes) * 60
			l.Left, l.Limit = first.AppSecondsLeft(app(g.Entries[0])), &n
		}
		add(l)
	}
	if o := a.rules.Device.OnlyApps; o != nil {
		add(Lot{ID: o.ID, Name: o.Name, Apps: o.Packages})
	}
	for id, apps := range r.WindowGroups {
		add(Lot{ID: id, Apps: apps})
	}
	slices.SortFunc(out.Groups, func(x, y Lot) int { return strings.Compare(x.Name+x.ID, y.Name+y.ID) })
	if !first.Paused {
		for id := range a.s.Suspended {
			out.Blocked = append(out.Blocked, id)
		}
		slices.Sort(out.Blocked)
		for _, d := range r.Domains {
			if d.Action == "deny" {
				out.Sites = append(out.Sites, d.Entries...)
			}
		}
	}
	explain := r.Flag("device.show_block_reason", true)
	for t := now; t.Before(now.Add(aheadFor)) && len(out.Steps) < maxSteps; {
		p := a.decideAt(t)
		// Until its window ends the child may still use granted time up, which nothing here would see.
		// The steps are made again whenever the agent runs.
		if p.Slot != nil && p.Slot.Extra && p.Slot.Start.After(now) {
			p = a.decide(t, true)
		}
		s, end := step(p, out.Groups, explain), a.next15(p, t)
		if n := len(out.Steps); n == 0 || !same(out.Steps[n-1], s) {
			out.Steps = append(out.Steps, s)
		}
		t = end
	}
	return out
}

func app(entry string) rules.App { return rules.App{Keys: []string{strings.ToLower(entry)}} }

// decideAt is policy() at another moment, with the time used so far.
func (a *Agent) decideAt(t time.Time) *rules.Policy { return a.decide(t, false) }

func (a *Agent) decide(t time.Time, windowsOnly bool) *rules.Policy {
	b, c := a.rulesAt(t)
	in := rules.Input{Bundle: b, Account: a.account(), Child: c, Now: t, Zone: a.zone(), Paused: a.pausedAt(t), Local: a.s.Temp, WindowsOnly: windowsOnly}
	if c != nil {
		in.Entries, in.UsedToday = a.entries(c.ID), a.usedOn(c.ID, t.In(in.Zone).Format(time.DateOnly))
		in.Bank, in.Known = a.bank(c.ID), a.known(c.ID)
	}
	return rules.Decide(in)
}

// triggersHold is how long a policy with triggers goes on applying while this agent can't look
// again, as when an iPhone shows other apps.
const triggersHold = time.Hour

func (a *Agent) triggersUntil() time.Time { return a.triggers.at.Add(triggersHold) }

// rulesAt are the rules and the child at another moment.
func (a *Agent) rulesAt(t time.Time) (*rules.Bundle, *rules.Child) {
	c := a.child()
	if len(a.inForce) == 0 || t.Before(a.triggersUntil()) {
		return a.rules, c
	}
	if c != nil {
		c = a.received.Child(c.ID)
	}
	return a.received, c
}

// next15 is the next moment at which something may change: the end of the window, of the day or of
// a pause, or the start of a temporary window. Without any it looks again a quarter of an hour on.
func (a *Agent) next15(p *rules.Policy, t time.Time) time.Time {
	here := t.In(a.zone())
	next := time.Date(here.Year(), here.Month(), here.Day()+1, 0, 0, 0, 0, here.Location())
	if p.Slot == nil {
		next = earliest(next, t.Add(15*time.Minute), t)
	} else {
		end := p.Slot.End
		if p.Slot.Extra && p.WindowRemaining != nil { // it ends later when it is used, which nothing here sees
			end = end.Add(time.Duration(*p.WindowRemaining) * time.Second)
		}
		next = earliest(next, end, t)
	}
	next = earliest(next, a.s.Paused, t)
	if len(a.inForce) > 0 {
		next = earliest(next, a.triggersUntil(), t)
	}
	for _, w := range a.s.Temp {
		next = earliest(next, w.StartsAt, t)
	}
	return next
}

// earliest is the earlier of two moments, of which the second counts only when it is after t.
func earliest(a, b, t time.Time) time.Time {
	if b.After(t) && b.Before(a) {
		return b
	}
	return a
}

func step(p *rules.Policy, groups []Lot, explain bool) Step {
	s := Step{At: p.Now, Day: p.Today, Open: []string{}, Shut: []string{}}
	if p.Child != nil && !p.Paused {
		s.Left, s.DayLeft = p.WindowRemaining, p.DailyRemaining
		s.Counts = p.Counts()
	}
	if p.Slot != nil {
		s.Ref = p.Slot.Ref
	}
	// An app that no group names stands for all the others.
	rest := p.Verdict(rules.App{Keys: []string{"?"}})
	s.All, s.Reason = rest.Blocked(), rest.Reason
	if explain {
		s.Rule = rest.Source.Label()
	}
	for _, g := range groups {
		v := p.Verdict(app(g.Apps[0]))
		// A limit of its own starts anew each day, so what is left of it is looked at then.
		if v.Reason == rules.AppLimit {
			v.Reason = p.Reason
		}
		switch {
		case s.All && !v.Blocked():
			s.Open = append(s.Open, g.ID)
		case !s.All && v.Blocked():
			s.Shut = append(s.Shut, g.ID)
		}
	}
	return s
}

func same(a, b Step) bool {
	n := func(x *int64) int64 {
		if x == nil {
			return -1
		}
		return *x
	}
	return a.All == b.All && a.Reason == b.Reason && a.Rule == b.Rule && a.Ref == b.Ref && a.Day == b.Day && a.Counts == b.Counts && n(a.Left) == n(b.Left) && n(a.DayLeft) == n(b.DayLeft) &&
		slices.Equal(a.Open, b.Open) && slices.Equal(a.Shut, b.Shut)
}

// Count adds time that was used while the agent didn't run.
func (a *Agent) Count(list []Used) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, u := range list {
		if u.Seconds <= 0 || u.Child == "" {
			continue
		}
		if u.Counted && u.Ref != "" && u.Group == "" {
			a.s.Seq++
			a.s.Ledger = append(a.s.Ledger, rules.Entry{Seq: a.s.Seq, ChildID: u.Child, Kind: rules.Used, Seconds: u.Seconds, Ref: u.Ref, At: u.At.UTC().Truncate(time.Second)})
		}
		at := u.At.In(a.zone()).Format(time.DateOnly) + "|" + u.Child + "|"
		a.s.Labels[wholeDevice] = a.pages.text(a.seat.Lang, "other_apps")
		if u.Group == "" {
			a.s.Usage[at+wholeDevice] += u.Seconds
		} else if id := a.groupApp(u.Child, u.Group); id != "" {
			a.s.Usage[at+id] += u.Seconds
			// It is part of the whole device's time too, which stands for all the others.
			a.s.Usage[at+wholeDevice] = max(a.s.Usage[at+wholeDevice]-u.Seconds, 0)
		}
		a.dirty = true
	}
	poke(a.wake)
}

// groupApp is the app that a group's time is noted for: the system only tells about groups. Its
// name in reports is the group's.
func (a *Agent) groupApp(child, group string) string {
	if a.rules == nil {
		return ""
	}
	c := a.rules.Child(child)
	if c == nil {
		return ""
	}
	for i := range c.Software {
		if g := &c.Software[i]; g.Source.BlockID == group && len(g.Entries) > 0 {
			id := strings.ToLower(g.Entries[0])
			a.s.Labels[id] = g.Source.Label()
			return id
		}
	}
	return ""
}

// Sync checks in now and reports how that went. For a system that wakes the agent only shortly.
func (a *Agent) Sync() { poke(a.due) }
