package rules

import (
	"slices"
	"strings"
	"time"
)

// Ledger kinds. Amounts are seconds and never negative.
const (
	Used      = "used"
	Earned    = "earned" // goes to the bank; the ref names the window it was earned in
	Banked    = "banked" // drawn time that was not used, or a gift
	BankSpent = "bank_spent"
	Granted   = "granted"
	Expired   = "expired"
	Taken     = "taken"

	// Time a child got by only clicking through games. An entry of either kind also ends earning in
	// its window, on every device, so one of 0 seconds has a meaning too.
	Revoked       = "revoked"        // back out of the bank
	RevokedWindow = "revoked_window" // back out of the window it was put straight into

	// Lapsed is granted time that ended because the child left it unused. It is worked out here
	// (Lapse), never sent or stored.
	Lapsed = "lapsed"

	// Replaced is granted time that gave way to the own time of a window that began later. It is
	// worked out like Lapsed.
	Replaced = "replaced"

	// ExtraRef comes before the ref of a window that has ended: its granted time, used after it.
	ExtraRef = "extra/"
)

// Idle is how long granted time may go unused before it ends.
const Idle = 30 * time.Minute

// Entry is one change to a child's time. Seq numbers this device's own entries, so the server can
// ignore repeats; entries from elsewhere have 0.
type Entry struct {
	Seq     int64     `json:"seq"`
	ChildID string    `json:"childId"`
	Kind    string    `json:"kind"`
	Seconds int64     `json:"seconds"`
	Ref     string    `json:"ref,omitempty"`
	At      time.Time `json:"at"`
}

func sum(es []Entry, kind, ref string) (n int64) {
	for _, e := range es {
		if e.Kind == kind && e.Ref == ref {
			n += e.Seconds
		}
	}
	return n
}

func left(s *Slot, es []Entry) int64 {
	if s.Extra {
		return GrantedLeft(s, es)
	}
	return int64(s.LimitMinutes)*60 + sum(es, Granted, s.Ref) + sum(es, BankSpent, s.Ref) - sum(es, Taken, s.Ref) - sum(es, RevokedWindow, s.Ref) - sum(es, Used, s.Ref) - sum(es, Lapsed, s.Ref) - sum(es, Replaced, s.Ref)
}

// GrantedLeft is what remains of the time a parent granted in a slot. The window's own time is used
// up first, then the granted time, and banked time last. What is used after the window has ExtraRef
// before its ref.
func GrantedLeft(s *Slot, es []Entry) int64 {
	ref := strings.TrimPrefix(s.Ref, ExtraRef)
	granted := sum(es, Granted, ref) - sum(es, Lapsed, ref) - sum(es, Replaced, ref)
	own := int64(s.LimitMinutes)*60 - sum(es, Taken, ref) - sum(es, RevokedWindow, ref) - sum(es, Used, ref)
	return max(min(granted, own+granted)-sum(es, Used, ExtraRef+ref), 0)
}

// idleEnd is when granted time in a window ends if it is not used from now on.
func idleEnd(ref string, es []Entry) (end time.Time) {
	for _, e := range es {
		if (e.Kind == Used || e.Kind == Granted && e.Ref == ref) && e.At.After(end) {
			end = e.At
		}
	}
	return end.Add(Idle)
}

// Lapse adds what became of granted time: a Lapsed entry when the device was left unused for Idle,
// and a Replaced one when a window with time of its own began. Every device works this out from the
// same entries, so nothing about it is stored.
func Lapse(c *Child, local []TempWindow, es []Entry, now time.Time, zone *time.Location) []Entry {
	seen := map[string]bool{}
	out := es[:len(es):len(es)]
	for _, e := range es {
		if e.Kind != Granted || seen[e.Ref] {
			continue
		}
		seen[e.Ref] = true
		limit, ok := limitMinutes(c, e.Ref, local)
		if !ok {
			continue
		}
		lapsed, replaced := gone(e.Ref, int64(limit)*60, later(c, e.Ref, now, zone, local), es, now)
		if lapsed > 0 {
			out = append(out, Entry{ChildID: e.ChildID, Kind: Lapsed, Seconds: lapsed, Ref: e.Ref, At: now})
		}
		if replaced > 0 {
			out = append(out, Entry{ChildID: e.ChildID, Kind: Replaced, Seconds: replaced, Ref: e.Ref, At: now})
		}
	}
	return out
}

// gone is what lapsed of the seconds granted in a window with a limit of own, and what gave way to
// the windows that began after it. Those are entries of the kind Replaced here.
func gone(ref string, own int64, windows, es []Entry, now time.Time) (lapsed, replaced int64) {
	var granted, after int64
	var last time.Time
	left := func() int64 { return max(min(granted, own+granted)-after, 0) }
	idle := func(t time.Time) {
		if !last.IsZero() && !t.Before(last.Add(Idle)) {
			n := left()
			lapsed += n
			granted -= n
		}
	}
	// At the same moment the windows come first: their time replaces what was left before it.
	all := slices.Concat(windows, es)
	slices.SortStableFunc(all, func(a, b Entry) int { return a.At.Compare(b.At) })
	for _, e := range all {
		mine := strings.TrimPrefix(e.Ref, ExtraRef) == ref
		switch {
		case e.Kind == Replaced:
			idle(e.At)
			n := min(left(), e.Seconds)
			replaced += n
			granted -= n
		case e.Kind == Used: // use in any window counts as use of the device
			idle(e.At.Add(-time.Duration(e.Seconds) * time.Second))
			if e.Ref == ref {
				own -= e.Seconds
			} else if mine {
				after += e.Seconds
			}
			last = e.At
		case e.Kind == Granted && mine:
			idle(e.At)
			granted += e.Seconds
			last = e.At
		case mine && (e.Kind == Taken || e.Kind == RevokedWindow):
			own -= e.Seconds
		}
	}
	idle(now)
	return lapsed, replaced
}

// Remaining is the seconds left in a slot, or nil when it has no limit.
func Remaining(s *Slot, es []Entry) *int64 {
	if s.Mode != TimeLimited {
		return nil
	}
	n := max(left(s, es), 0)
	return &n
}

// UsedIn is the seconds used in a slot.
func UsedIn(s *Slot, es []Entry) int64 {
	var n int64
	for _, e := range es {
		if e.Kind == Used && e.Ref == s.Ref {
			n += e.Seconds
		}
	}
	return n
}

// UsedOn is the seconds used on a day, as the whole-day limit counts them.
func UsedOn(day string, zone *time.Location, es []Entry) int64 {
	var n int64
	for _, e := range es {
		if e.Kind == Used && dayOf(e, zone) == day {
			n += e.Seconds
		}
	}
	return n
}

// dayOf is the day that an entry counts for.
func dayOf(e Entry, zone *time.Location) string {
	if d := refDay(e.Ref); d != "" {
		return d
	}
	return e.At.In(zone).Format(time.DateOnly)
}

// OverBy is the seconds past the limit: devices that were offline could not see each other's time.
func OverBy(s *Slot, es []Entry) int64 {
	if s.Mode != TimeLimited {
		return 0
	}
	return max(-left(s, es), 0)
}

// DailyRemaining is what is left of a whole day's limit. Only a parent's grants extend it.
func DailyRemaining(limitMinutes int, day string, zone *time.Location, es []Entry) int64 {
	n := int64(limitMinutes) * 60
	for _, e := range es {
		if dayOf(e, zone) != day {
			continue
		}
		switch e.Kind {
		case Used, Taken, Lapsed:
			n -= e.Seconds
		case Granted:
			n += e.Seconds
		}
	}
	return max(n, 0)
}

// Bank is the child's bank: the server's balance, which counts this device's entries up to
// uploaded, and this device's newer changes.
func Bank(own []Entry, server, uploaded int64) int64 {
	for _, e := range own {
		if e.Seq <= uploaded {
			continue
		}
		switch e.Kind {
		case Earned, Banked:
			server += e.Seconds
		case BankSpent, Expired, Revoked:
			server -= e.Seconds
		}
	}
	return max(server, 0)
}

// UsesBank reports whether a slot can be extended from the bank.
func UsesBank(s *Slot) bool { return s != nil && s.Mode == TimeLimited && s.AllowBank }

func daily0(d *int64) bool { return d != nil && *d == 0 }

// Drawn is banked time drawn into a slot. Earned time that can't be kept goes in the same way, but
// was never in the bank.
func Drawn(s *Slot, es []Entry, p *EarningProfile) int64 {
	n := sum(es, BankSpent, s.Ref)
	if p != nil && !p.Bankable {
		n -= sum(es, Earned, s.Ref)
	}
	return max(n, 0)
}

// PlannedBank is what is still to come of the allowance the child chose to use in a slot. It is set
// aside but still in the bank, so the child can put it back.
func PlannedBank(s *Slot, es []Entry, p *EarningProfile, allowance, bank int64) int64 {
	if !UsesBank(s) || allowance <= 0 {
		return 0
	}
	return max(min(allowance-Drawn(s, es, p), bank), 0)
}

// BankToSpend is what to draw from the bank now of what is planned: a minute at a time once the
// window's own time has run out. Where the system measured more use while the agent didn't run
// (iPhone), that is drawn at once.
func BankToSpend(s *Slot, es []Entry, planned int64, daily *int64) int64 {
	if !UsesBank(s) || daily0(daily) || *Remaining(s, es) > 0 {
		return 0
	}
	return min(60+OverBy(s, es), planned)
}

// ShouldOfferBank reports whether to ask the child how much banked time to use.
func ShouldOfferBank(s *Slot, es []Entry, bank int64, daily *int64) bool {
	return UsesBank(s) && !daily0(daily) && *Remaining(s, es) <= 120 && bank > 0
}

// UnusedDraw is banked time drawn into a slot but not used by its end, which goes back.
func UnusedDraw(s *Slot, es []Entry, p *EarningProfile) int64 {
	r := Remaining(s, es)
	if r == nil {
		return 0
	}
	return min(Drawn(s, es, p), *r)
}

// Settled reports whether a slot's unused time was already returned.
func Settled(s *Slot, es []Entry) bool {
	for _, e := range es {
		if e.Kind == Banked && e.Ref == s.Ref {
			return true
		}
	}
	return false
}

// EarningRevoked reports whether earning ended early in a slot because the child clicked through.
func EarningRevoked(s *Slot, es []Entry) bool {
	return slices.ContainsFunc(es, func(e Entry) bool { return e.Ref == s.Ref && (e.Kind == Revoked || e.Kind == RevokedWindow) })
}

// Revoke is the ledger change that takes back seconds earned in a slot, never more than is left
// of them in the bank, or in the window for a profile whose time can't be kept.
func Revoke(s *Slot, p *EarningProfile, seconds, bank int64, es []Entry) (kind string, n int64) {
	if p.Bankable {
		return Revoked, max(min(seconds, bank), 0)
	}
	r := Remaining(s, es)
	if r == nil {
		return RevokedWindow, 0
	}
	return RevokedWindow, max(min(seconds, *r), 0)
}

// Earnable is what the child can still earn in a slot before the profile's cap.
func Earnable(s *Slot, p *EarningProfile, es []Entry) int64 {
	if s == nil || p == nil || !s.EarningAllowed || EarningRevoked(s, es) {
		return 0
	}
	return max(p.MaxMinutesPerWindow*60-sum(es, Earned, s.Ref), 0)
}

// EarnedKinds are the ledger changes for time earned in a slot: into the bank, and for a profile
// whose time can't be kept straight on into a limited window.
func EarnedKinds(s *Slot, p *EarningProfile, seconds int64) []string {
	switch {
	case seconds <= 0:
		return nil
	case p.Bankable:
		return []string{Earned}
	case s.Mode == TimeLimited:
		return []string{Earned, BankSpent}
	}
	return nil
}

// Credit is what a right answer in a game is worth: the profile's time with the game's multiplier.
func (p *EarningProfile) Credit(game string) int64 {
	pct := int64(100)
	for _, g := range p.Games {
		if g.Key == game && g.TimeMultiplierPct > 0 {
			pct = g.TimeMultiplierPct
		}
	}
	return p.SecondsPerCorrect * pct / 100
}

// SkipsLeft counts the skips the child has left, given when earlier ones happened.
func (p *EarningProfile) SkipsLeft(skips []time.Time, now time.Time) int {
	n := p.Skips
	for _, t := range skips {
		if t.After(now.Add(-time.Duration(p.SkipWindowMinutes) * time.Minute)) {
			n--
		}
	}
	return max(n, 0)
}
