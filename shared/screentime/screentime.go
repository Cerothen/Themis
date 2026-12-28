// Package screentime works out from the ledger how much of a child's time is left. The server, the
// Windows app and the iPhone app use it. Android has the same in TimeAccount.kt; all are held to
// the examples in shared/fixtures/time. The rules: docs/spec/rules-and-time.md, "Time".
package screentime

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// Ledger kinds. Amounts are seconds and never negative.
const (
	Used      = "used"
	Earned    = "earned" // goes to the bank; the ref names the window it was earned in
	Banked    = "banked" // a gift, or what an older app drew and didn't use
	Granted   = "granted"
	Expired   = "expired"
	Taken     = "taken"
	Withdrawn = "withdrawn" // out of the bank, for every window
	Returned  = "returned"  // withdrawn and put back

	// BankSpent goes into one window: time earned with a profile that can't be saved, and what older
	// apps drew from the bank.
	BankSpent = "bank_spent"

	// Time a child got by only clicking through games. An entry of either kind also ends earning in
	// its window, on every device, so one of 0 seconds has a meaning too.
	Revoked       = "revoked"        // back out of the bank
	RevokedWindow = "revoked_window" // back out of the window it was put straight into
)

const (
	// ExtraRef comes before the ref of a window that has ended: its granted time, used after it.
	ExtraRef = "extra/"
	// AutoRef is the ref of time that the server returned to the bank because nobody used it.
	// Everybody works that out alone, so these entries only matter for the balance.
	AutoRef = "auto"

	// GrantIdle is how long granted time may go unused before it ends, and PoolIdle how long
	// withdrawn time may before it returns to the bank.
	GrantIdle = 30 * time.Minute
	PoolIdle  = 2 * time.Hour

	// Reach is how far back entries matter, and Settled how far back returns are certain: before
	// that, an entry they depend on may be out of reach.
	Reach   = 3 * 24 * time.Hour
	Settled = 2 * 24 * time.Hour
)

// Window is one window on one date with its full start and end, whatever lies over it.
type Window struct {
	Ref        string
	Start, End time.Time
	Limited    bool  // it has Limit seconds of its own
	Unlimited  bool  // time in it has no limit
	Limit      int64 // seconds
	// Begins is when it applied for the first time. What it has left then comes off time granted in
	// windows that ended before. Zero: it leaves that alone, as temporary windows do.
	Begins time.Time
	// Last is when it applied for the last time, after which granted time goes on without it. Zero:
	// its end.
	Last time.Time
	// Stopped: something replaced it for good, with the time granted in it.
	Stopped bool
}

func (w *Window) last() time.Time {
	if w.Last.IsZero() {
		return w.End
	}
	return w.Last
}

// Piece is a stretch of time in which one window applies, as the rules of a device list them.
type Piece struct {
	Window
	From, To  time.Time
	Temporary bool
}

// Windows are the windows of pieces, which are in order, and those known besides: of earlier days,
// and of the child's other devices. A window that was stopped stays that, whatever the pieces say.
func Windows(pieces []Piece, known []Window) []Window {
	var out []Window
	at := map[string]int{}
	for i, p := range pieces {
		if j, ok := at[p.Ref]; ok {
			out[j].Last = p.To
			continue
		}
		w := p.Window
		w.Last = p.To
		switch {
		case p.Temporary:
		case i == 0: // the list starts in the middle of it
			w.Begins = w.Start
		default:
			w.Begins = p.From
		}
		at[w.Ref] = len(out)
		out = append(out, w)
	}
	for _, w := range known {
		if j, ok := at[w.Ref]; !ok {
			at[w.Ref] = len(out)
			out = append(out, w)
		} else if w.Stopped {
			out[j] = w
		}
	}
	return out
}

// Entry is one change to a child's time. Used time ends at At.
type Entry struct {
	Kind, Ref string
	Seconds   int64
	At        time.Time
}

// Grant is what a parent gave in one window.
type Grant struct {
	Ref  string
	Left int64
	Ends time.Time // when it ends if the child doesn't use the device
	last time.Time
	over time.Time // when its window applied for the last time
}

// Return is withdrawn time that went back to the bank unused.
type Return struct {
	At      time.Time
	Seconds int64
}

// Account is a child's time at one moment.
type Account struct {
	Own    map[string]int64 // what is left of each window's own limit
	Added  map[string]int64 // what was put into one window and is left, see BankSpent
	Used   map[string]int64 // everything used between each window's start and end
	Over   map[string]int64 // used in a window with nothing left to pay it: devices that were offline
	Lapsed map[string]int64 // granted in each window and not used in time
	Grants []Grant
	// Pool is what is left of the withdrawn time, and Withdrawn what it was before use.
	Pool, Withdrawn int64
	PoolEnds        time.Time
	Returns         []Return

	now     time.Time
	covered bool
}

type event struct {
	Entry
	begins *Window
}

// rank orders events of the same moment: what is given counts before what was used until then.
func (e event) rank() int {
	switch {
	case e.begins != nil:
		return 0
	case e.Kind == Used:
		return 2
	}
	return 1
}

// Replay goes through the entries in order. Each second used is paid from the own time of the
// window it was used in, then from granted time, then from withdrawn time; and it counts in every
// window that covers it. Own time stops at 0, so what went over it earlier takes nothing from time
// that is given later.
func Replay(windows []Window, entries []Entry, now time.Time) *Account {
	a := &Account{Own: map[string]int64{}, Added: map[string]int64{}, Used: map[string]int64{}, Over: map[string]int64{}, Lapsed: map[string]int64{}, now: now}
	since := now.Add(-Reach)
	known := map[string]*Window{}
	var list []event
	for i := range windows {
		w := &windows[i]
		if known[w.Ref] != nil || !w.End.After(since) || w.Start.After(now) {
			continue
		}
		known[w.Ref] = w
		if w.Limited {
			a.Own[w.Ref] = w.Limit
			a.covered = a.covered || now.Before(w.End)
		}
		if !w.Begins.IsZero() && !w.Begins.After(now) && (w.Limited || w.Unlimited) {
			list = append(list, event{Entry{At: w.Begins}, w})
		}
	}
	for _, e := range entries {
		if e.At.After(since) {
			list = append(list, event{e, nil})
		}
	}
	slices.SortStableFunc(list, func(x, y event) int { return cmp.Or(x.At.Compare(y.At), cmp.Compare(x.rank(), y.rank())) })
	var last, filled time.Time // the last use, and the last time something went into the pool
	idle := func(t time.Time) {
		for i := range a.Grants {
			g := &a.Grants[i]
			if g.Ends = later(last, g.last).Add(GrantIdle); g.Left > 0 && !t.Before(g.Ends) {
				a.Lapsed[g.Ref] += g.Left
				g.Left = 0
			}
		}
		if a.PoolEnds = later(last, filled).Add(PoolIdle); a.Pool > 0 && !t.Before(a.PoolEnds) {
			a.Returns = append(a.Returns, Return{a.PoolEnds, a.Pool})
			a.Pool = 0
		}
		if a.Pool == 0 {
			a.PoolEnds = time.Time{}
		}
	}
	for _, e := range list {
		ref, extra := strings.CutPrefix(e.Ref, ExtraRef)
		w := known[ref]
		if e.Kind != Used {
			idle(e.At)
		}
		switch {
		case e.begins != nil:
			n := a.Own[e.begins.Ref]
			for i := range a.Grants {
				if g := &a.Grants[i]; g.Ref != e.begins.Ref && !g.over.After(e.At) {
					if e.begins.Unlimited {
						g.Left = 0
					}
					n -= take(&g.Left, n)
				}
			}
		case e.Kind == Used:
			from, to := e.At.Add(-time.Duration(e.Seconds)*time.Second), e.At
			if w != nil && !extra { // it was noted a moment later
				if to.After(w.End) {
					from, to = from.Add(w.End.Sub(to)), w.End
				}
				from = later(from, w.Start)
			}
			idle(from)
			a.use(w, extra, e.Seconds)
			for _, x := range known {
				n := e.Seconds
				if x != w || extra {
					n = int64(earlier(to, x.End).Sub(later(from, x.Start)) / time.Second)
				}
				if n <= 0 {
					continue
				}
				a.Used[x.Ref] += n
				if x != w || extra {
					sub(a.Own, x.Ref, n)
				}
			}
			last = later(last, e.At)
		case e.Kind == Granted:
			if w == nil || !w.Limited || w.Stopped { // it opened the device by the clock
				break
			}
			i := slices.IndexFunc(a.Grants, func(g Grant) bool { return g.Ref == ref })
			if i < 0 {
				i = len(a.Grants)
				a.Grants = append(a.Grants, Grant{Ref: ref, over: w.last()})
			}
			a.Grants[i].Left += e.Seconds
			a.Grants[i].last = e.At
		case e.Kind == Taken:
			n := e.Seconds
			if w != nil && e.At.Before(w.End) {
				n -= sub(a.Own, ref, n)
			}
			for i := range a.Grants {
				n -= take(&a.Grants[i].Left, n)
			}
		case e.Kind == BankSpent:
			a.Added[ref] += e.Seconds
		case e.Kind == Banked || e.Kind == RevokedWindow:
			sub(a.Added, ref, e.Seconds)
		case e.Kind == Withdrawn:
			if a.Pool == 0 {
				a.Withdrawn = 0
			}
			a.Pool += e.Seconds
			a.Withdrawn += e.Seconds
			filled = e.At
		case e.Kind == Returned && e.Ref != AutoRef:
			a.Withdrawn -= take(&a.Pool, e.Seconds)
		}
	}
	idle(now)
	if a.Pool == 0 && len(a.Returns) > 0 && !a.Returns[len(a.Returns)-1].At.Before(filled) {
		a.Withdrawn = 0
	}
	return a
}

// use pays for n seconds in w.
func (a *Account) use(w *Window, extra bool, n int64) {
	if w == nil || !w.Limited {
		return
	}
	if !extra {
		n -= sub(a.Own, w.Ref, n)
	}
	for i := range a.Grants {
		if g := &a.Grants[i]; !extra || g.Ref == w.Ref {
			n -= take(&g.Left, n)
		}
	}
	if extra {
		return
	}
	n -= sub(a.Added, w.Ref, n)
	n -= take(&a.Pool, n)
	if n > 0 {
		a.Over[w.Ref] += n
	}
}

func take(from *int64, n int64) int64 {
	n = max(min(*from, n), 0)
	*from -= n
	return n
}

func sub(m map[string]int64, ref string, n int64) int64 {
	left := m[ref]
	n = take(&left, n)
	if _, ok := m[ref]; ok {
		m[ref] = left
	}
	return n
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// Left is what the child can use now while the limited window ref applies. After it has ended (ref
// begins with ExtraRef) that is only what was granted in it.
func (a *Account) Left(ref string) int64 {
	w, extra := strings.CutPrefix(ref, ExtraRef)
	n := int64(0)
	for _, g := range a.Grants {
		if !extra || g.Ref == w {
			n += g.Left
		}
	}
	if !extra {
		n += a.Own[ref] + a.Added[ref] + a.Pool
	}
	return n
}

// Extra is granted time that goes on after its window, where the child has no access otherwise.
func (a *Account) Extra() (Grant, bool) {
	for _, g := range slices.Backward(a.Grants) {
		if g.Left > 0 && !g.over.After(a.now) {
			return g, true
		}
	}
	return Grant{}, false
}

// Counts reports whether use has to be noted now, also where nothing limits it: a limited window
// covers this moment, or some time ends unless the child uses the device.
func (a *Account) Counts() bool {
	return a.covered || a.Pool > 0 || slices.ContainsFunc(a.Grants, func(g Grant) bool { return g.Left > 0 })
}

// Unsettled is what returned to the bank that the balance of the server doesn't have yet, given
// the entries it was worked out from.
func (a *Account) Unsettled(entries []Entry) (n int64) {
	since := a.now.Add(-Settled)
	for _, r := range a.Returns {
		if r.At.After(since) {
			n += r.Seconds
		}
	}
	for _, e := range entries {
		if e.Kind == Returned && e.Ref == AutoRef && e.At.After(since) {
			n -= e.Seconds
		}
	}
	return n
}

// RefDay is the date a ref ends with; those of temporary windows have none.
func RefDay(ref string) string {
	d := ref[strings.LastIndexByte(ref, '/')+1:]
	if _, err := time.Parse(time.DateOnly, d); err != nil {
		return ""
	}
	return d
}

// Day is what is left of a limit for a whole day, and what was used. Only granted time adds to it.
func (a *Account) Day(minutes int, day string, zone *time.Location, entries []Entry) (left, used int64) {
	left = int64(minutes) * 60
	of := func(ref string, at time.Time) string { return cmp.Or(RefDay(ref), at.In(zone).Format(time.DateOnly)) }
	for _, e := range entries {
		if of(e.Ref, e.At) != day {
			continue
		}
		switch e.Kind {
		case Used:
			used += e.Seconds
			left -= e.Seconds
		case Taken:
			left -= e.Seconds
		case Granted:
			left += e.Seconds
		}
	}
	for ref, n := range a.Lapsed {
		if of(ref, a.now) == day {
			left -= n
		}
	}
	return max(left, 0), used
}
