package core

import (
	"strings"
	"time"

	"github.com/Cerothen/themis/agents/windows/api"
	"github.com/Cerothen/themis/agents/windows/rules"
	"github.com/Cerothen/themis/shared/screentime"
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
		if l := &keep[n-1]; l.Seq > a.s.Uploaded && !a.sending && !a.edge(l.At, now) && l.Kind == kind && l.ChildID == child && l.Ref == ref && l.Seconds < 300 && now.Sub(l.At) < 5*time.Minute && now.After(l.At) {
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

func (a *Agent) edge(after, until time.Time) bool {
	p := a.policy()
	return p != nil && p.Edge(after, until)
}

// entries is a child's time: this computer's, and the totals from their other devices and parents.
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
	return out
}

// known are the windows that the server tells besides those of the rules.
func (a *Agent) known(child string) []screentime.Window {
	var out []screentime.Window
	for _, w := range a.s.Shared.Child(child).Windows {
		out = append(out, screentime.Window{Ref: w.Ref, Start: w.Start, End: w.End, Limited: w.Mode == rules.TimeLimited, Unlimited: w.Mode == rules.Unlimited,
			Limit: int64(w.LimitMinutes) * 60, Stopped: w.Stopped})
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

// overuse tells parents once per window that a child went past a limit because devices that were
// offline could not see each other's time. Balances stay at 0.
func (a *Agent) overuse(p *rules.Policy) {
	if p.Child == nil || p.Slot == nil || a.s.Overuse == p.Child.ID+"|"+p.Slot.Ref {
		return
	}
	if over := p.OverBy(); over >= 60 {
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
