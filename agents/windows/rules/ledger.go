package rules

import (
	"slices"
	"time"

	"github.com/Cerothen/themis/shared/screentime"
)

// Ledger kinds, see [screentime].
const (
	Used          = screentime.Used
	Earned        = screentime.Earned
	Banked        = screentime.Banked
	BankSpent     = screentime.BankSpent
	Granted       = screentime.Granted
	Expired       = screentime.Expired
	Taken         = screentime.Taken
	Withdrawn     = screentime.Withdrawn
	Returned      = screentime.Returned
	Revoked       = screentime.Revoked
	RevokedWindow = screentime.RevokedWindow

	ExtraRef = screentime.ExtraRef
)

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

func plain(es []Entry) []screentime.Entry {
	out := make([]screentime.Entry, len(es))
	for i, e := range es {
		out[i] = screentime.Entry{Kind: e.Kind, Ref: e.Ref, Seconds: e.Seconds, At: e.At}
	}
	return out
}

// Bank is the child's bank: the server's balance, which counts this device's entries up to
// uploaded, and this device's newer changes.
func Bank(own []Entry, server, uploaded int64) int64 {
	for _, e := range own {
		if e.Seq <= uploaded {
			continue
		}
		switch e.Kind {
		case Earned, Banked, Returned:
			server += e.Seconds
		case BankSpent, Withdrawn, Expired, Revoked:
			server -= e.Seconds
		}
	}
	return server
}

func daily0(d *int64) bool { return d != nil && *d == 0 }

// EarningRevoked reports whether earning ended early in a slot because the child clicked through.
func EarningRevoked(s *Slot, es []Entry) bool {
	return slices.ContainsFunc(es, func(e Entry) bool { return e.Ref == s.Ref && (e.Kind == Revoked || e.Kind == RevokedWindow) })
}

// Revoke is the ledger change that takes back seconds earned in the window that applies, never more
// than is left of them in the bank, or in the window for a profile whose time can't be kept.
func (p *Policy) Revoke(seconds int64) (kind string, n int64) {
	if e := p.Earning(); e != nil && e.Bankable {
		return Revoked, min(seconds, p.Free)
	}
	return RevokedWindow, min(seconds, p.account.Added[p.Slot.Ref])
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
