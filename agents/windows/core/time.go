package core

import (
	"strings"
	"time"

	"github.com/Cerothen/themis/agents/windows/api"
	"github.com/Cerothen/themis/agents/windows/rules"
)

// Everything in this file expects a.mu to be held.

// record adds time to the ledger. Entries stay 10 days here; the server holds the history.
func (a *Agent) record(child, kind string, seconds int64, ref string) {
	if seconds <= 0 && kind != rules.Revoked && kind != rules.RevokedWindow {
		return
	}
	now := a.Now().UTC().Truncate(time.Second)
	a.s.Seq++
	keep := a.s.Ledger[:0]
	for _, e := range a.s.Ledger {
		if e.Seq > a.s.Uploaded || now.Sub(e.At) < 10*24*time.Hour {
			keep = append(keep, e)
		}
	}
	a.s.Ledger = keep
	// Seconds of the same window not sent yet go into one entry, which carries the time of the last.
	if n := len(keep); kind == rules.Used && n > 0 {
		if l := &keep[n-1]; l.Seq > a.s.Uploaded && !a.sending && l.Kind == kind && l.ChildID == child && l.Ref == ref && l.Seconds < 300 && now.Sub(l.At) < 5*time.Minute && now.After(l.At) {
			a.s.Seq--
			l.Seconds += seconds
			l.At = now
			a.dirty = true
			return
		}
	}
	a.s.Ledger = append(a.s.Ledger, rules.Entry{Seq: a.s.Seq, ChildID: child, Kind: kind, Seconds: seconds, Ref: ref, At: now})
	a.dirty = true
}

// entries is a child's time: this computer's, and the totals from their other devices and parents.
// Granted time left unused has lapsed, and gives way to a later window.
func (a *Agent) entries(child string) []rules.Entry {
	var out []rules.Entry
	for _, e := range a.s.Ledger {
		if e.ChildID == child {
			out = append(out, e)
		}
	}
	for k, d := range a.meter.held { // counts for now, and may be given back
		if s := int64(d / time.Second); k.child == child && k.counted && k.ref != "" && s > 0 {
			out = append(out, rules.Entry{ChildID: child, Kind: rules.Used, Seconds: s, Ref: k.ref, At: a.Now().UTC().Truncate(time.Second)})
		}
	}
	for _, l := range a.s.Shared.Child(child).Ledger {
		out = append(out, rules.Entry{ChildID: child, Kind: l.Kind, Seconds: max(l.Seconds, 0), Ref: l.Ref, At: l.At})
	}
	if a.rules != nil {
		if c := a.rules.Child(child); c != nil {
			return rules.Lapse(c, a.s.Temp, out, a.Now(), a.zone())
		}
	}
	return out
}

func (a *Agent) bank(child string) int64 {
	var own []rules.Entry
	for _, e := range a.s.Ledger {
		if e.ChildID == child {
			own = append(own, e)
		}
	}
	return rules.Bank(own, a.s.Shared.Child(child).BankSeconds, a.s.Shared.LedgerSeq)
}

// usedOn is a child's seconds per app on one day, on this computer and their other devices.
func (a *Agent) usedOn(child, day string) map[string]int64 {
	out := map[string]int64{}
	for k, s := range a.s.Usage {
		if app, ok := strings.CutPrefix(k, day+"|"+child+"|"); ok {
			out[app] += s
		}
	}
	for k, d := range a.meter.held {
		if k.child == child && k.app != "" && a.Now().In(a.zone()).Format(time.DateOnly) == day {
			out[k.app] += int64(d / time.Second)
		}
	}
	for _, u := range a.s.Shared.Child(child).Usage {
		if u.Day == day {
			out[u.Package] += u.Seconds
		}
	}
	return out
}

// bankStep gives back drawn time that wasn't used when a window ends, and draws more while a
// window runs on banked time. It reports whether the ledger changed.
func (a *Agent) bankStep(p *rules.Policy) bool {
	if p.Child == nil {
		return false
	}
	child, before := p.Child.ID, a.s.Seq
	if l := a.s.Last; l != nil && (p.Slot == nil || l.Child != child || l.Slot.Ref != p.Slot.Ref) {
		// Another of the child's devices may still be in this window; only its end settles it.
		if mine := a.entries(l.Child); (l.Child == child || !p.Now.Before(l.Slot.End)) && !rules.Settled(&l.Slot, mine) {
			var profile *rules.EarningProfile
			if c := a.rules.Child(l.Child); c != nil {
				if e, ok := c.Earnings[l.Slot.EarningID]; ok {
					profile = &e
				}
			}
			// Banked time that an iPhone let the child use while the agent didn't run.
			if owed := min(rules.OverBy(&l.Slot, mine), rules.PlannedBank(&l.Slot, mine, profile, a.allowance(l.Child, l.Slot.Ref), a.bank(l.Child))); owed > 0 {
				a.record(l.Child, rules.BankSpent, owed, l.Slot.Ref)
				mine = a.entries(l.Child)
			}
			a.record(l.Child, rules.Banked, rules.UnusedDraw(&l.Slot, mine, profile), l.Slot.Ref)
		}
	}
	a.s.Last = nil
	if p.Slot != nil && p.Slot.Mode == rules.TimeLimited {
		a.s.Last = &lastWindow{child, *p.Slot}
	}
	if p.Slot != nil {
		mine := a.entries(child)
		n := rules.BankToSpend(p.Slot, mine, rules.PlannedBank(p.Slot, mine, p.Earning(), a.allowance(child, p.Slot.Ref), a.bank(child)), p.DailyRemaining)
		a.record(child, rules.BankSpent, n, p.Slot.Ref)
	}
	return a.s.Seq != before
}

// allowance is the banked time the child chose to use in a window.
func (a *Agent) allowance(child, ref string) int64 {
	if a.s.BankRef == child+"|"+ref {
		return a.s.BankUse
	}
	return 0
}

// overuse tells parents once per window that a child went past a limit because devices that were
// offline could not see each other's time. Balances stay at 0.
func (a *Agent) overuse(p *rules.Policy) {
	if p.Child == nil || p.Slot == nil || a.s.Overuse == p.Child.ID+"|"+p.Slot.Ref {
		return
	}
	if over := rules.OverBy(p.Slot, a.entries(p.Child.ID)); over >= 60 {
		a.s.Overuse = p.Child.ID + "|" + p.Slot.Ref
		a.event(api.Event{Type: "overuse", ChildID: p.Child.ID, Seconds: over})
	}
}

// event queues something for the server; it carries the time now.
func (a *Agent) event(e api.Event) {
	e.At = a.Now().UTC().Format(time.RFC3339)
	if e.Type == "web" {
		a.s.EventSeq++
		e.Seq = a.s.EventSeq
	}
	a.s.Events = append(a.s.Events, e)
	if n := len(a.s.Events) - 20000; n > 0 { // months without a server
		a.s.Events = a.s.Events[n:]
	}
	a.dirty = true
}

// tidy forgets totals of days that everybody has.
func (a *Agent) tidy(today time.Time) {
	old := today.AddDate(0, 0, -2).Format(time.DateOnly)
	for k := range a.s.Usage {
		if k[:10] < old {
			delete(a.s.Usage, k)
		}
	}
	for k := range a.s.DNS {
		if k[:10] < old {
			delete(a.s.DNS, k)
		}
	}
}
