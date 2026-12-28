package core

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Cerothen/themis/agents/windows/api"
	"github.com/Cerothen/themis/agents/windows/rules"
)

// Marker holds the version ("wYY.MM.DDHHmm") in the form a server looks for in the program
// (server/internal/exestamp). MinServer is the oldest server it can use. Both are set at build time.
var (
	Marker    = "themis-agent-version:w0;"
	Version   string
	MinServer = ""
)

func init() { Version = strings.TrimSuffix(Marker[strings.Index(Marker, ":")+1:], ";") }

// waitFor is how long without a key, the mouse or a film means that the computer was left. Time isn't
// counted any more then, and what was counted since a quarter of the wait is given back. It is what a
// parent chose, or the computer's own time until the screen goes off, but at least 5 minutes.
func waitFor(screen time.Duration, c *rules.Child) time.Duration {
	const shortest, usual, longest = 5 * time.Minute, 10 * time.Minute, 30 * time.Minute
	if c != nil && c.Text(screenOff, "off") == "seconds" {
		return max(time.Duration(c.Int("time.untouched_seconds", 600))*time.Second, shortest)
	}
	if screen <= 0 || screen > longest { // it stays on for hours or forever, or isn't known
		return usual
	}
	return max(screen, shortest)
}

// screenOff is the setting that turns the screen off when the computer was left.
const screenOff = "time.screen_off_untouched"

// wait is waitFor the rules in force.
func (a *Agent) wait(p *rules.Policy) time.Duration {
	if p == nil {
		return waitFor(a.seat.ScreenTimeout, nil)
	}
	return waitFor(a.seat.ScreenTimeout, p.Rules)
}

// use is how sure it is that somebody is there.
type use int

const (
	sure   use = iota
	doubt      // time runs on, but is given back if the computer turns out to be left
	isLeft     // nothing counts
)

func useOf(idle, wait time.Duration) use {
	switch {
	case idle >= wait:
		return isLeft
	case idle >= wait/4:
		return doubt
	}
	return sure
}

// Agent keeps one computer's rules.
type Agent struct {
	Client *api.Client
	os     Platform
	dir    string
	log    *slog.Logger
	Logs   *LogBuffer
	Now    func() time.Time
	zones  map[string]*time.Location

	mu      sync.Mutex // guards what follows
	s       state
	dirty   bool
	saved   time.Time
	sending bool          // ledger entries are on their way
	rules   *rules.Bundle // in force: received, with the policies whose triggers are met
	seat    Seat
	facts   Facts
	// signed is who signed in to our pages, in which account, until the screen is locked.
	signed        struct{ account, child string }
	apps          map[string]App // installed ones by id
	meter         meter
	times         timeline
	remaining     *int64 // at the last tick, in the window lastRef
	lastRef       string
	cover         string
	filesUntil    time.Time     // a parent looks through files
	shut          time.Duration // since when, by uptime, the rules keep programs closed for the account shutFor
	shutFor       string        // empty while they don't
	grace         time.Time     // an allowed app was just opened: the full-screen page stays away
	front         string
	url           string
	now           api.Now
	nowAt         time.Time
	link          string // what keeps the server from answering: "", unreachable, untrusted, pending or rejected
	contact       time.Time
	symbols       map[string]string // credential hash to picture
	filter        *rules.DomainFilter
	filterFor     *rules.Child
	play          *round // the game on the screen
	playing       playState
	received      *rules.Bundle // as the server sent them
	triggers      triggers
	inForce       []string      // the policies with triggers in rules
	followed      *rules.Bundle // what rules was made of
	live, sharing bool          // a parent controls, or sees, the screen
	loud          bool          // and hears what the computer plays
	lifted        bool          // and paused the rules until control ends
	adding        bool          // something is being installed for a parent
	shells        int           // open terminals
	shares        int           // counts the live views, so that one that ends leaves a newer one alone
	pages         *pages
	quick         time.Time // last upload between check-ins
	nextCheckin   time.Time
	toldTime      time.Time
	ended         bool
	dnsErr        error
	downloadsLeft bool

	writing  sync.Mutex
	logging  sync.Mutex
	fetching sync.Mutex // one download of the rules at a time
	uploads  sync.Mutex
	running  sync.Map // commands by id
	done     sync.Map // their results, until the server has them
	wake     chan struct{}
	due      chan struct{} // check in now
	send     chan struct{} // something parents should hear about now
	look     chan struct{} // a trigger may be met or over
	sent     map[string]api.Event
}

// New makes an agent that keeps its files in dir.
func New(dir string, os Platform, logs *LogBuffer) *Agent {
	a := &Agent{os: os, dir: dir, Logs: logs, log: slog.New(logs), Now: time.Now, zones: map[string]*time.Location{},
		wake: make(chan struct{}, 1), due: make(chan struct{}, 1), send: make(chan struct{}, 1), look: make(chan struct{}, 1), symbols: map[string]string{}, sent: map[string]api.Event{}}
	a.load()
	a.pages = newPages(a)
	a.facts = os.Facts()
	a.Client = api.New(a.s.Link, a.info, func(l api.Link) {
		a.mu.Lock()
		a.s.Link, a.dirty = l, true
		a.mu.Unlock()
		a.save(true)
	}, a.contacted)
	return a
}

func poke(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

func (a *Agent) info() api.Info {
	a.mu.Lock()
	defer a.mu.Unlock()
	f := a.facts
	return api.Info{Name: f.Name, OS: a.system(), Model: f.Model, Manufacturer: f.Manufacturer, OSVersion: f.OSVersion, SDK: f.Build, AgentVersion: Version}
}

// system is the platform's name on the server.
func (a *Agent) system() string {
	if a.facts.OS == "" {
		return "windows"
	}
	return a.facts.OS
}

func (a *Agent) contacted(server time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.contact = time.Now()
	a.s.Clock.Contact(server.UnixMilli(), time.Now().UnixMilli(), a.os.Uptime().Milliseconds())
	a.s.Link.ContactAt, a.dirty = server.Unix(), true
}

// Enrolled reports whether this computer belongs to a server.
func (a *Agent) Enrolled() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.s.Link.Cert != ""
}

// Run works until ctx ends.
func (a *Agent) Run(ctx context.Context) {
	a.log.Info("started", "version", Version, "enrolled", a.Enrolled())
	var wg sync.WaitGroup
	for _, f := range a.jobs() {
		wg.Add(1)
		go func() { defer wg.Done(); f(ctx) }()
	}
	wg.Wait()
	a.save(true)
}

// jobs are what goes on all the time. An iPhone's DNS isn't ours to answer.
func (a *Agent) jobs() []func(context.Context) {
	if a.system() == "ios" {
		return []func(context.Context){a.ticks, a.syncs, a.socket, a.watchTriggers}
	}
	return []func(context.Context){a.ticks, a.syncs, a.socket, a.watchTriggers, a.filterDNS}
}

func (a *Agent) ticks(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		a.Tick()
		a.save(false)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-a.wake:
		}
	}
}

func (a *Agent) zone() *time.Location {
	name := a.facts.Zone
	if z := a.zones[name]; z != nil {
		return z
	}
	z, err := time.LoadLocation(name)
	if err != nil || name == "" {
		z = time.Local
	}
	a.zones[name] = z
	return z
}

// --- Who, and what they may do (a.mu held) ----------------------------------------------------

func (a *Agent) account() rules.Account {
	if a.rules == nil {
		return rules.Account{Key: a.seat.Account}
	}
	return a.rules.Account(a.seat.Account)
}

func (a *Agent) child() *rules.Child {
	acc := a.account()
	if a.rules == nil || a.seat.Account == "" || acc.Exempt {
		return nil
	}
	who := ""
	if a.signed.account == a.seat.Account {
		who = a.signed.child
	}
	return a.rules.Current(acc, who)
}

// asks reports whether children say who they are when they start, on this account.
func (a *Agent) asks() bool {
	acc := a.account()
	return a.rules != nil && len(a.rules.Children) > 0 && !acc.Exempt && a.rules.Current(acc, "") == nil
}

// policy is what applies now, or nil when no rules have arrived yet.
func (a *Agent) policy() *rules.Policy {
	if a.rules == nil {
		return nil
	}
	return rules.Decide(a.input())
}

// pausedAt reports whether the rules are paused by the PIN, by a command, or for as long as a
// parent controls the screen.
func (a *Agent) pausedAt(t time.Time) bool {
	return t.Before(a.s.Paused) || a.sharing && a.live && a.lifted
}

func (a *Agent) input() rules.Input {
	c, now := a.child(), a.Now()
	in := rules.Input{Bundle: a.rules, Account: a.account(), Child: c, Now: now, Zone: a.zone(), Paused: a.pausedAt(now), Local: a.s.Temp, Apps: a.ruleApps()}
	if c != nil {
		in.Entries, in.UsedToday = a.entries(c.ID), a.usedOn(c.ID, now.In(in.Zone).Format(time.DateOnly))
		in.Bank, in.Known = a.bank(c.ID), a.known(c.ID)
	}
	return in
}

func (a *Agent) ruleApps() map[string]rules.App {
	out := make(map[string]rules.App, len(a.apps))
	for id, x := range a.apps {
		out[id] = x.App
	}
	return out
}

// lockout is what a server that stayed away too long leads to: "", released or locked.
func (a *Agent) lockout() string {
	switch {
	case a.rules == nil || !a.s.Clock.Expired(a.rules.Device.Lockout):
		return ""
	case a.rules.Device.Lockout.WipeOnExpiry:
		// A parent who knows the PIN paused the rules or gave time here: that holds until it ends.
		if now := a.Now(); now.Before(a.s.Paused) || slices.ContainsFunc(a.s.Temp, func(w rules.TempWindow) bool {
			return w.Mode != rules.NoAccess && !now.Before(w.StartsAt) && now.Before(w.EndsAt)
		}) {
			return ""
		}
		return "locked"
	}
	return "released"
}

// pausedNow reports whether a parent paused the rules, which lifts what they blocked by hand too.
// An account without rules counts as paused in p, but isn't.
func (a *Agent) pausedNow(p *rules.Policy) bool { return p != nil && p.Paused && !p.Account.Exempt }

// blocks reports whether a program must not run at all now. Running out of time doesn't end
// programs, so nobody loses their work; the full-screen page keeps them out of reach.
func (a *Agent) blocks(p *rules.Policy, x rules.App) string {
	if x.Essential || x.ID() == Self {
		return ""
	}
	if !a.pausedNow(p) {
		for id := range a.s.Suspended {
			if x.Matches(id) {
				return rules.AlwaysBlocked
			}
		}
	}
	if p == nil {
		return ""
	}
	switch v := p.Verdict(x); v.Reason {
	case rules.AlwaysBlocked, rules.AppLimit, rules.NotInAccount:
		return v.Reason
	}
	return ""
}

// suspends works out Plan.Shut and Plan.Suspend: programs are suspended some time after the rules
// began to keep them closed, also while another one that is still allowed is in front.
func (a *Agent) suspends(p *rules.Policy) (shut func(rules.App) bool, now bool) {
	if p == nil || p.Paused || p.Reason == "" || a.lockout() != "" || !p.Rules.Flag("windows.suspend_covered", false) {
		a.shutFor = ""
		return nil, false
	}
	never := p.Rules.List("windows.suspend_never")
	shut = func(x rules.App) bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.blocks(p, x) == "" && x.ID() != Self && !slices.ContainsFunc(never, x.Matches) && p.Verdict(x).Reason != ""
	}
	// Locking the screen signs a child out who signed in on the page, which is no reason to stop what
	// they left running.
	if a.shutFor == "" || a.shutFor != a.seat.Account {
		if a.seat.Account == "" || p.Child == nil && !a.seat.Active() {
			return shut, false
		}
		a.shut, a.shutFor = a.os.Uptime(), a.seat.Account
	}
	return shut, a.os.Uptime()-a.shut >= time.Duration(p.Rules.Int("windows.suspend_after_seconds", 60))*time.Second
}

// coverFor is why the full-screen page has to be up, or "".
func (a *Agent) coverFor(p *rules.Policy) string {
	if !a.seat.Active() {
		return ""
	}
	switch a.lockout() {
	case "released":
		return ""
	case "locked":
		return "lockout"
	}
	if p == nil || p.Paused || p.Reason == "" {
		return ""
	}
	if p.Child == nil && a.rules.MustSignIn() {
		return p.Reason // whatever is open, even what is always allowed
	}
	// A game that earns time runs in our own window, and an app that is always allowed stays usable.
	if a.play != nil && !a.playing.free && p.Earning() != nil {
		return ""
	}
	if a.Now().Before(a.grace) {
		return ""
	}
	if f := a.seat.Front; f != nil && f.ID() != Self && !f.Essential && !f.System && p.Verdict(f.App).Reason == "" {
		return ""
	}
	return p.Reason
}

// --- Once a second -----------------------------------------------------------------------------

// Tick looks at the screen, counts time and puts the rules in force.
func (a *Agent) Tick() {
	seat := a.os.Seat()
	a.mu.Lock()
	if a.ended {
		a.mu.Unlock()
		return
	}
	var later []func()
	do := func(f func()) { later = append(later, f) }
	was := a.seat
	a.seat = seat
	if !seat.Active() || seat.Account != was.Account {
		// On a phone every other app sends ours to the background, so there a child stays signed in
		// for the day.
		if a.signed.child != "" && a.system() != "ios" {
			a.signed.child, a.signed.account = "", ""
		}
		a.quit()
	}
	if a.system() == "ios" {
		a.stayed()
	}
	if seat.Active() && !was.Active() {
		// The child may have used another device meanwhile.
		poke(a.due)
		poke(a.look)
		if a.asks() {
			do(func() { _ = a.os.Open(seat, "who") })
		}
	}
	a.s.Clock.Tick(time.Now().UnixMilli(), a.os.Uptime().Milliseconds())
	p := a.policy()
	front := ""
	if seat.Active() && seat.Front != nil {
		front = seat.Front.ID()
	}
	if a.play != nil {
		if front != Self {
			a.play.left = true // answers could be looked up elsewhere
		} else if a.playing.free {
			front = "arcade:" + a.play.game.Key
		}
	}
	cover := a.coverFor(p)
	last := a.last(p, front)
	a.count(p, front, cover)
	if p != nil {
		a.overuse(p)
		ref := ""
		if p.Slot != nil {
			ref = p.Slot.Ref
		}
		if ref == a.lastRef { // a new window starts its own countdown
			if n := rules.Crossed(a.remaining, p.Remaining); n > 0 && seat.Active() {
				do(func() { a.tell("min_left", "", n) })
			}
		}
		a.remaining, a.lastRef = p.Remaining, ref
		if c := p.Child; c != nil && p.Slot != nil && !p.Paused && seat.Active() && a.s.BankAsked != c.ID+"|"+ref && p.OffersBank() {
			a.s.BankAsked, a.dirty = c.ID+"|"+ref, true
			do(func() { _ = a.os.Open(seat, "bank") })
		}
	}
	if a.playing.free && a.play != nil && a.freeBlocked(p) != "" {
		a.quit()
	}
	a.visited(p, seat)
	plan := a.plan(p, cover)
	plan.Last = last
	if cover != a.cover || front != a.front {
		a.log.Debug("now", "app", front, "cover", cover, "child", childName(p))
	}
	if cover != "" && front != Self && (a.cover == "" || front != a.front) { // somebody opened what is locked
		a.tapped()
	}
	a.cover, a.front = cover, front
	report := a.report(p, front)
	expired := a.lockout()
	a.mu.Unlock()

	if expired == "released" {
		if err := a.os.Lift(); err != nil {
			a.log.Warn("could not lift the rules", "err", err)
		}
	} else if err := a.os.Apply(plan); err != nil {
		a.log.Warn("could not apply the rules", "err", err)
	}
	for _, f := range later {
		go f()
	}
	if report != nil && a.Enrolled() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := a.Client.PutNow(ctx, *report); err != nil {
				a.mu.Lock()
				a.nowAt = time.Time{}
				a.mu.Unlock()
			}
		}()
	}
	a.pages.changed()
}

// stayed keeps who signed in until the day ends, also when the app is started again.
func (a *Agent) stayed() {
	day := a.Now().In(a.zone()).Format(time.DateOnly)
	switch s := a.s.Signed; {
	case a.signed.child != "" && (s.Child != a.signed.child || s.Day == ""):
		a.s.Signed, a.dirty = signedIn{a.signed.child, day}, true
	case s.Child == "":
	case s.Day != day:
		a.s.Signed, a.dirty = signedIn{}, true
		a.signed.child, a.signed.account = "", ""
	case a.signed.child == "":
		a.signed.child, a.signed.account = s.Child, a.seat.Account
	}
}

func childName(p *rules.Policy) string {
	if p == nil || p.Child == nil {
		return "nobody"
	}
	return p.Child.Name
}

// watched is what a parent is doing on this device right now, or "".
func (a *Agent) watched() string {
	var out []string
	switch {
	case a.sharing && a.live:
		out = append(out, a.pages.text(a.seat.Lang, "live_control_text"))
	case a.sharing:
		out = append(out, a.pages.text(a.seat.Lang, "live_view_text"))
	}
	if a.sharing && a.loud {
		out = append(out, a.pages.text(a.seat.Lang, "live_sound_text"))
	}
	if time.Now().Before(a.filesUntil) {
		out = append(out, a.pages.text(a.seat.Lang, "files_text"))
	}
	if a.shells > 0 {
		out = append(out, a.pages.text(a.seat.Lang, "terminal_text"))
	}
	return strings.Join(out, " ")
}

func (a *Agent) plan(p *rules.Policy, cover string) Plan {
	plan := Plan{Seat: a.seat, Cover: cover, Note: a.watched(), Block: func(rules.App) bool { return false }}
	if a.lockout() == "locked" {
		plan.Block = func(x rules.App) bool { return !x.Essential && !x.System && x.ID() != Self }
	}
	if p == nil {
		return plan
	}
	if cover == "" || cover != "lockout" {
		plan.Block = func(x rules.App) bool {
			a.mu.Lock()
			defer a.mu.Unlock()
			return a.blocks(p, x) != ""
		}
	}
	plan.Installing = a.adding
	plan.Shut, plan.Suspend = a.suspends(p)
	if p.Paused {
		return plan
	}
	plan.Playing = cover == "" && a.play != nil && !a.playing.free && p.Reason != "" && a.lockout() == ""
	plan.Rules, plan.Volume, plan.Radios = p.Rules, p.Rules.Volume(), p.Rules.Radios()
	plan.ScreenOff = p.Rules.Text(screenOff, "off") != "off" && !a.sharing && useOf(a.seat.Idle, a.wait(p)) == isLeft
	switch p.Rules.Text("web.network_mode", "off") {
	case "dns_filter":
		plan.Filter = true
	case "wireguard":
		plan.WireGuard = a.rules.Device.WireGuard
	}
	if w := a.s.Install; w != nil && a.Now().Before(w.Until) && p.Child != nil && p.Child.ID == w.Child {
		plan.Installing = true
	}
	return plan
}

// last is what the bar with the last minutes shows. Our own pages say how much is left themselves,
// so it keeps out of their way.
func (a *Agent) last(p *rules.Policy, front string) *Last {
	if p == nil || p.Child == nil || p.Slot == nil || !a.seat.Active() || front == Self || a.lockout() != "" {
		return nil
	}
	look := p.Rules.Countdown()
	if look == nil {
		return nil
	}
	e := rules.Ends(a.input(), int64(look.Full/time.Second))
	if e == nil {
		return nil
	}
	if e.Clock {
		return &Last{*look, e.Seconds, true}
	}
	// What was used and isn't in the ledger yet comes off.
	return &Last{*look, max(e.Seconds-a.meter.unsaved(), 0), a.meter.last.counted}
}

// count adds the time since the last tick to the window and the app that were in front then.
func (a *Agent) count(p *rules.Policy, front, cover string) {
	ref, child, counted := "", "", false
	shown := rules.App{Keys: []string{front}} // what is in front: a free-time game, or a program
	if a.seat.Front != nil && a.seat.Front.ID() == front {
		shown = a.seat.Front.App
		shown.Part = a.part(shown)
	}
	if p != nil && p.Child != nil && front != "" && cover == "" {
		child = p.Child.ID
		if p.Slot != nil {
			ref = p.Slot.Ref
		}
		switch {
		case a.playing.free && a.play != nil:
			counted = p.Counts() && p.Reason == ""
		case front != Self && a.seat.Front != nil:
			v := p.Verdict(shown)
			counted = v.Reason == "" && v.Counted
		}
	}
	app := ""
	if child != "" && front != Self && (!shown.Essential || p.UsesTime(shown)) {
		app = front
		if shown.Part {
			a.s.Parts[front] = true
		} else {
			delete(a.s.Parts, front)
		}
		if f := a.seat.Front; f != nil && f.ID() == front && f.Label != "" {
			a.s.Labels[front] = f.Label
		}
	}
	up, now := a.os.Uptime(), a.Now()
	if a.s.Open != nil && a.times.open() == nil { // from before a restart
		a.endTime(*a.s.Open)
	}
	u := useOf(a.seat.Idle, a.wait(p))
	counted = counted && u != isLeft
	for _, e := range a.times.observe(up, now, now.In(a.zone()).Format(time.DateOnly), child, app, counted, u) {
		a.endTime(e)
	}
	a.s.Open = a.times.open()
	seen := observed{child, ref, app, counted}
	if u == isLeft {
		seen = observed{}
	}
	for k, s := range a.meter.observe(up, seen, u) {
		if k.counted && k.ref != "" {
			a.record(k.child, rules.Used, s, k.ref)
		}
		if k.app != "" {
			a.s.Usage[a.Now().In(a.zone()).Format(time.DateOnly)+"|"+k.child+"|"+k.app] += s
			a.dirty = true
		}
	}
}

// settingsApp is the family of Windows' own settings.
const settingsApp = "windows.immersivecontrolpanel_cw5n1h2txyewy"

// part reports whether a program is a part of Windows and not something a child chose to use: the
// desktop, the settings, and what has no place in the Start menu. The server's reports go by the
// same (devices.PartOfSystem).
func (a *Agent) part(x rules.App) bool {
	if x.Essential || x.ID() == settingsApp {
		return true
	}
	// Until the list of apps is there nobody knows.
	return x.System && len(a.apps) > 0 && !a.apps[x.ID()].Launchable
}

// observed is what was on the screen between two ticks.
type observed struct {
	child, ref, app string
	counted         bool
}

// meter turns looks at the screen into whole seconds, with a clock nobody can change.
type meter struct {
	at      time.Duration
	last    observed
	pending map[observed]time.Duration
	// held is what was used while nobody touched the computer: it counts, but is noted only when
	// somebody turns out to be there.
	held  map[observed]time.Duration
	doubt bool
}

// unsaved is what was used of the child's time and isn't in the ledger yet. Seconds in an app that
// doesn't use time never get there.
func (m *meter) unsaved() int64 {
	if !m.last.counted {
		return 0
	}
	return int64(m.pending[m.last] / time.Second)
}

func (m *meter) observe(up time.Duration, o observed, u use) map[observed]int64 {
	if m.pending == nil {
		m.pending, m.held = map[observed]time.Duration{}, map[observed]time.Duration{}
	}
	if step := up - m.at; m.at > 0 && step > 0 && step < longGap && m.last.child != "" {
		if m.doubt {
			m.held[m.last] += step
		} else {
			m.pending[m.last] += step
		}
	}
	if u == sure {
		for k, d := range m.held {
			m.pending[k] += d
		}
	}
	if m.doubt = u == doubt; !m.doubt {
		clear(m.held)
	}
	m.at, m.last = up, o
	out := map[observed]int64{}
	for k, d := range m.pending {
		if s := int64(d / time.Second); s >= 5 || k != o && s > 0 {
			out[k] = s
			m.pending[k] -= time.Duration(s) * time.Second
		}
		if k != o {
			delete(m.pending, k)
		}
	}
	return out
}

// timeline turns looks at the screen into the exact times programs were in front. A stretch ends
// when another program comes to the front, when time starts or stops being counted, at midnight,
// and after a gap. Counted time in doubt isn't shown until it is sure: when the computer turns out to
// be left, the stretch stopped counting where the doubt began.
type timeline struct {
	start    time.Time
	from, at time.Duration
	last     stretch
	since    time.Time // when the doubt began, or zero
	doubtAt  time.Duration
}

type stretch struct {
	day, child, app string
	counted         bool
}

// open is what is in front now, with its time up to the last look.
func (l *timeline) open() *api.Event {
	if !l.since.IsZero() {
		return l.event(l.doubtAt)
	}
	return l.event(l.at)
}

func (l *timeline) event(until time.Duration) *api.Event {
	s := int64((until - l.from) / time.Second)
	if l.last.app == "" || s < 1 {
		return nil
	}
	return &api.Event{Type: "app_time", ChildID: l.last.child, Package: l.last.app, At: l.start.UTC().Format(time.RFC3339), Seconds: s, Counted: l.last.counted}
}

// observe returns the stretches that ended with this look.
func (l *timeline) observe(up time.Duration, now time.Time, day, child, app string, counted bool, u use) []api.Event {
	var ended []api.Event
	end := func(until time.Duration) {
		if e := l.event(until); e != nil {
			ended = append(ended, *e)
		}
	}
	if u == isLeft && !l.since.IsZero() {
		end(l.doubtAt)
		l.start, l.from, l.last.counted = l.since, l.doubtAt, false
	}
	if u != doubt {
		l.since = time.Time{}
	}
	s := stretch{}
	if app != "" {
		s = stretch{day, child, app, counted}
	}
	gap := up-l.at >= longGap
	if s != l.last || gap {
		until := up
		if gap {
			until = l.at
		}
		end(until)
		*l = timeline{start: now, from: up, last: s}
	}
	l.at = up
	if u == doubt && s.counted && l.since.IsZero() {
		l.since, l.doubtAt = now, up
	}
	return ended
}

// endTime queues a stretch that ended for the server.
func (a *Agent) endTime(e api.Event) {
	a.s.Times = append(a.s.Times, e)
	if n := len(a.s.Times) - 20000; n > 0 {
		a.s.Times = a.s.Times[n:]
	}
	a.dirty = true
}

// longGap between two looks at the screen means that the computer slept.
const longGap = 30 * time.Second

// report is who uses the computer, when that changed since the last report.
func (a *Agent) report(p *rules.Policy, front string) *api.Now {
	n := api.Now{}
	if front != Self {
		n.Package = front
	}
	if p != nil && p.Child != nil {
		n.ChildID = p.Child.ID
	}
	switch {
	case a.lockout() == "released":
		n.State = "released"
	case !a.seat.Active():
		n = api.Now{State: "screen_off"}
	case p == nil:
		n.State = "no_rules"
	case p.Paused:
		n.State = "paused"
	case p.Child == nil && a.asks():
		n.State = "choose_child"
	case p.Reason != "":
		n.State = "locked"
	case p.Remaining != nil:
		n.State = "limited"
		left := max(*p.Remaining, 0)
		n.Remaining = &left
		if a.Client.Handshake().BankedNow { // an older server refuses the whole report
			n.Banked = p.Planned
		}
		if a.Client.Handshake().UsedNow {
			n.Used = &p.UsedOfTotal
		}
	default:
		n.State = "unlimited"
	}
	if _, ok := a.os.(Player); ok && a.seat.Active() && a.Client.Handshake().VolumeNow {
		most := 100
		if p != nil && !p.Paused && n.State != "released" {
			if v := p.Rules.Volume(); v != nil {
				n.Headphones, most = a.seat.Headphones, v.For(a.seat.Headphones)
			}
		}
		n.VolumeMax = &most
	}
	if a.Client.Handshake().TriggersNow && a.seat.Active() {
		n.Active = a.triggers.clock.Active
		if a.Client.Handshake().TriggersMet {
			for _, id := range n.Active {
				for _, t := range a.triggers.by[id] {
					n.Met = append(n.Met, api.MetTrigger{PolicyID: id, Kind: t.Kind, Name: t.Name})
				}
			}
		}
	}
	since := time.Since(a.nowAt)
	same := slices.Equal(n.Active, a.now.Active) && slices.Equal(n.Met, a.now.Met) && n.State == a.now.State && n.ChildID == a.now.ChildID && n.Package == a.now.Package && n.Headphones == a.now.Headphones &&
		(n.VolumeMax == nil || a.now.VolumeMax != nil && *n.VolumeMax == *a.now.VolumeMax)
	minute := n.Remaining != nil && a.now.Remaining != nil && *n.Remaining/60 != *a.now.Remaining/60 && since > 55*time.Second
	if same && !minute && since < 10*time.Minute {
		return nil
	}
	a.now, a.nowAt = n, time.Now()
	return &n
}

// visited keeps the web history from the address bar of the browser in front.
func (a *Agent) visited(p *rules.Policy, seat Seat) {
	u := rules.CleanURL(seat.URL)
	if u == a.url {
		return
	}
	a.url = u
	if u != "" && p != nil && p.Child != nil && p.Rules.Flag("web.history", true) {
		a.event(api.Event{Type: "web", ChildID: p.Child.ID, URL: "https://" + u, Browser: seat.Browser})
	}
}

// --- The server --------------------------------------------------------------------------------

func (a *Agent) syncs(ctx context.Context) {
	for {
		wait := a.sync(ctx)
		a.mu.Lock()
		a.nextCheckin = time.Now().Add(wait)
		a.mu.Unlock()
		t := time.NewTicker(15 * time.Second)
	loop:
		for {
			select {
			case <-ctx.Done():
				t.Stop()
				return
			case <-a.due:
				break loop
			case <-a.send:
				a.quickUpload(ctx, true)
			case <-t.C:
				// A computer that slept is overdue by the wall clock.
				if a.mu.Lock(); time.Now().Round(0).After(a.nextCheckin.Round(0)) {
					a.mu.Unlock()
					break loop
				}
				a.mu.Unlock()
				a.quickUpload(ctx, false)
			}
		}
		t.Stop()
	}
}

func (a *Agent) minutes() int {
	if a.rules == nil {
		return 1
	}
	r := a.child()
	if r == nil {
		r = &a.rules.NoChild
	}
	if a.seat.Active() {
		return min(max(r.Int("device.checkin_screen_on_minutes", 5), 1), 1440)
	}
	return min(max(r.Int("device.checkin_minutes", 20), 1), 1440)
}

// sync is one check-in: status, commands, rules and everything waiting to go up. It returns how
// long to wait for the next.
func (a *Agent) sync(ctx context.Context) time.Duration {
	a.mu.Lock()
	ticket, enrolled, wait := a.s.Ticket, a.s.Link.Cert != "", a.minutes()
	a.mu.Unlock()
	facts := a.os.Facts()
	a.mu.Lock()
	a.facts = facts
	a.mu.Unlock()
	err := func() error {
		if !enrolled {
			if ticket == "" {
				return nil
			}
			if err := a.Client.Enroll(ctx, ticket); err != nil {
				return err
			}
			a.mu.Lock()
			a.s.Ticket, a.dirty = "", true
			a.mu.Unlock()
			a.log.Info("enrolled")
		}
		return a.checkin(ctx, facts, wait)
	}()
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case err == nil:
		a.link = ""
	case errors.Is(err, api.ErrRevoked):
		a.log.Warn("removed by the server")
		go a.end(false)
	case errors.Is(err, api.ErrPending):
		a.link = "pending"
	case errors.Is(err, api.ErrRejected), !enrolled && api.IsCode(err, 401):
		a.link = "rejected"
	case errors.Is(err, api.ErrUntrusted):
		a.link, a.s.Untrusted, a.dirty = "untrusted", true, true
		if time.Since(a.s.Told) > time.Hour {
			a.s.Told = time.Now()
			go a.tell("untrusted_title", "untrusted_text")
		}
	default:
		a.link = "unreachable"
	}
	if err != nil {
		a.log.Warn("check-in failed", "err", err)
		return time.Duration(min(wait, 5)) * time.Minute
	}
	return time.Duration(wait) * time.Minute
}

func (a *Agent) checkin(ctx context.Context, f Facts, wait int) error {
	st := api.Status{ControlTier: f.Tier, Timezone: f.Zone, Battery: f.Battery, AgentVersion: Version, OSVersion: f.OSVersion, SDK: f.Build, Debug: Debug, Logs: true,
		SignedBy: f.SignedBy, WebEngine: f.WebEngine, Capabilities: f.Capabilities, Users: a.os.Users(), NextCheckin: wait, MinServer: MinServer}
	r, err := a.Client.Checkin(ctx, st)
	if err != nil {
		return err
	}
	a.mu.Lock()
	if a.s.Untrusted {
		a.s.Untrusted = false
		a.event(api.Event{Type: "server_untrusted"})
	}
	have, old := int64(-1), true
	if a.rules != nil {
		have = a.rules.Revision
		made, _ := time.Parse(time.RFC3339, a.rules.GeneratedAt)
		// They cover a week. An older version of this program didn't fetch what it didn't know.
		old = time.Since(made) > 12*time.Hour || a.s.RulesBy != Version
	}
	left := a.downloadsLeft
	a.mu.Unlock()
	a.log.Debug("checked in", "revision", r.Revision, "have", have, "commands", r.Pending)
	var errs []error
	try := func(what string, f func(context.Context) error) {
		if err := f(ctx); err != nil {
			a.log.Warn(what+" failed", "err", err)
			errs = append(errs, err)
		}
	}
	if r.Pending > 0 {
		try("commands", a.fetchCommands)
	}
	if r.Handshake.UpdateAgent && a.system() != "windows" {
		return errors.New("this app is too old for the server; install a newer one")
	}
	if r.Handshake.UpdateAgent {
		// This program is too old for the server's rules: the last ones stay until it is updated.
		try("update", func(ctx context.Context) error { _, err := a.update(ctx, false); return err })
		return nil
	}
	if r.Revision != have || old {
		try("rules", a.syncRules)
	} else if left {
		try("downloads", a.downloads)
	}
	try("upload", a.upload)
	try("shared time", a.syncShared)
	try("games", a.uploadGames)
	try("apps", a.reportApps)
	a.mu.Lock()
	auto := a.system() == "windows" && (a.rules == nil || a.rules.NoChild.Flag("device.auto_update", true))
	a.mu.Unlock()
	if auto {
		try("update", func(ctx context.Context) error { _, err := a.update(ctx, false); return err })
	}
	for _, err := range errs {
		if errors.Is(err, api.ErrRevoked) || errors.Is(err, api.ErrUntrusted) {
			return err
		}
	}
	return nil
}

func (a *Agent) syncRules(ctx context.Context) error {
	a.fetching.Lock()
	defer a.fetching.Unlock()
	b, err := a.Client.Bundle(ctx)
	if err != nil {
		return err
	}
	var r rules.Bundle
	if err := json.Unmarshal(b, &r); err != nil {
		return err
	}
	if err := writeFile(a.path("rules.json"), b); err != nil {
		return err
	}
	a.mu.Lock()
	a.received, a.s.RulesBy = &r, Version
	a.follow()
	keep := a.s.Temp[:0]
	for _, w := range a.s.Temp {
		if !w.Uploaded { // the rules carry the others now
			keep = append(keep, w)
		}
	}
	a.s.Temp, a.dirty = keep, true
	a.mu.Unlock()
	poke(a.look)
	a.log.Info("new rules", "revision", r.Revision, "children", len(r.Children))
	poke(a.wake)
	return a.downloads(ctx)
}

// downloads fetches the lists, pictures and games the rules name.
func (a *Agent) downloads(ctx context.Context) error {
	a.mu.Lock()
	r := a.received
	a.mu.Unlock()
	if r == nil {
		return nil
	}
	err := errors.Join(a.syncLists(ctx, r), a.syncAvatars(ctx, r), a.syncGames(ctx, r))
	// Finding the picture behind a hash is slow, so it is done ahead of the sign-in page.
	for _, c := range r.Children {
		if c.Credential == nil || c.Credential.Kind != "symbol" {
			continue
		}
		a.mu.Lock()
		_, known := a.symbols[c.Credential.Hash]
		a.mu.Unlock()
		if !known {
			s := rules.FindSymbol(c.Credential.Hash)
			a.mu.Lock()
			a.symbols[c.Credential.Hash] = s
			a.mu.Unlock()
		}
	}
	a.mu.Lock()
	a.downloadsLeft = err != nil
	a.mu.Unlock()
	a.pages.changed()
	return err
}

// syncShared fetches the children's time from their other devices, and what parents gave or took.
func (a *Agent) syncShared(ctx context.Context) error {
	next, err := a.Client.Shared(ctx)
	if err != nil {
		return err
	}
	a.mu.Lock()
	before := a.s.Shared
	a.s.Shared, a.dirty = next, true
	c := a.child()
	quiet := time.Since(a.toldTime) < time.Minute
	a.mu.Unlock()
	poke(a.wake)
	if c == nil || quiet || before.Devices == nil {
		return nil
	}
	sum := func(s *api.Shared, kind string) (n int64) {
		for _, l := range s.Child(c.ID).Ledger {
			if l.Kind == kind {
				n += l.Seconds
			}
		}
		return n
	}
	if n := sum(&next, rules.Granted) - sum(&before, rules.Granted); n >= 60 {
		a.tell("time_more", "", n/60)
	}
	if n := sum(&next, rules.Taken) - sum(&before, rules.Taken); n >= 60 {
		a.tell("time_less", "", n/60)
	}
	return nil
}

// quickUpload sends a child's time every minute while limits apply, so their other devices see it,
// and anything parents should hear about now.
func (a *Agent) quickUpload(ctx context.Context, news bool) {
	a.mu.Lock()
	p := a.policy()
	limited := p != nil && p.Child != nil && a.seat.Active() && time.Since(a.quick) > time.Minute && p.Remaining != nil
	ok := a.s.Link.Cert != "" && (news || limited)
	a.mu.Unlock()
	if !ok {
		return
	}
	if err := a.upload(ctx); err != nil {
		a.log.Warn("upload failed", "err", err)
		if news {
			a.mu.Lock()
			if soon := time.Now().Add(5 * time.Minute); a.nextCheckin.After(soon) {
				a.nextCheckin = soon
			}
			a.mu.Unlock()
		}
		return
	}
	if news { // the page shows a request as waiting once the server has it
		if err := a.syncShared(ctx); err != nil {
			a.log.Warn("shared time failed", "err", err)
		}
	}
}

func (a *Agent) upload(ctx context.Context) error {
	a.uploads.Lock()
	defer a.uploads.Unlock()
	a.mu.Lock()
	a.quick = time.Now()
	temp := append([]rules.TempWindow{}, a.s.Temp...)
	a.mu.Unlock()
	// Windows first: the time used in them needs them on the server.
	for _, w := range temp {
		if w.Uploaded {
			continue
		}
		w.Stopped = false // its end says that
		if err := a.Client.PutTemp(ctx, w); err != nil {
			return err
		}
		a.mu.Lock()
		for i := range a.s.Temp {
			if a.s.Temp[i].ID == w.ID {
				a.s.Temp[i].Uploaded, a.dirty = true, true
			}
		}
		a.mu.Unlock()
	}
	for {
		a.mu.Lock()
		var part []rules.Entry
		for _, e := range a.s.Ledger {
			if e.Seq > a.s.Uploaded && len(part) < 1000 {
				part = append(part, e)
			}
		}
		a.sending = len(part) > 0
		a.mu.Unlock()
		if len(part) == 0 {
			break
		}
		err := a.Client.PutLedger(ctx, part)
		a.mu.Lock()
		a.sending = false
		if err == nil {
			a.s.Uploaded, a.dirty = part[len(part)-1].Seq, true
		}
		a.mu.Unlock()
		if err != nil {
			return err
		}
	}
	if err := a.uploadTotals(ctx); err != nil {
		return err
	}
	if err := a.uploadTimes(ctx); err != nil {
		return err
	}
	for {
		a.mu.Lock()
		part := append([]api.Event{}, a.s.Events[:min(len(a.s.Events), 1000)]...)
		a.mu.Unlock()
		if len(part) == 0 {
			return nil
		}
		no, err := a.Client.PutEvents(ctx, part)
		if err != nil {
			return err
		}
		if no > 0 {
			a.log.Warn("events not accepted", "count", no)
		}
		a.mu.Lock()
		a.s.Events, a.dirty = append([]api.Event{}, a.s.Events[min(len(part), len(a.s.Events)):]...), true
		a.mu.Unlock()
	}
}

// uploadTimes sends when programs were in front. The one that goes on is sent again as it grows.
func (a *Agent) uploadTimes(ctx context.Context) error {
	if !a.Client.Handshake().AppTimes { // an older server refuses the whole upload
		return nil
	}
	for {
		a.mu.Lock()
		n := min(len(a.s.Times), 1000)
		part := append([]api.Event{}, a.s.Times[:n]...)
		if a.s.Open != nil && n < 1000 {
			part = append(part, *a.s.Open)
		}
		part = slices.DeleteFunc(part, func(e api.Event) bool {
			c := a.rules.Child(e.ChildID)
			return c == nil || !c.Flag("software.report_usage", true)
		})
		a.mu.Unlock()
		if len(part) > 0 {
			if _, err := a.Client.PutEvents(ctx, part); err != nil {
				return err
			}
		}
		if n == 0 {
			return nil
		}
		a.mu.Lock()
		a.s.Times, a.dirty = append([]api.Event{}, a.s.Times[min(n, len(a.s.Times)):]...), true
		a.mu.Unlock()
	}
}

// uploadTotals sends the last days' running totals that changed; the server keeps the highest.
func (a *Agent) uploadTotals(ctx context.Context) error {
	a.mu.Lock()
	a.tidy(a.Now().In(a.zone()))
	flag := func(child, key string) bool {
		c := a.rules.Child(child)
		return c != nil && c.Flag(key, true)
	}
	var fresh []api.Event
	add := func(key string, e api.Event) {
		if a.sent[key] != e && len(fresh) < 5000 {
			fresh = append(fresh, e)
		}
	}
	if a.rules != nil {
		for k, s := range a.s.Usage {
			day, child, app := split3(k)
			if flag(child, "software.report_usage") {
				add("u"+k, api.Event{Type: "usage", ChildID: child, Day: day, Package: app, Seconds: s, Label: a.s.Labels[app]})
			}
		}
		for k, n := range a.s.DNS {
			day, child, name := split3(k)
			if flag(child, "web.history") {
				add("d"+k, api.Event{Type: "dns", ChildID: child, Day: day, Domain: name, Queries: n.Queries, Blocked: n.Blocked})
			}
		}
	}
	a.mu.Unlock()
	for len(fresh) > 0 {
		part := fresh[:min(len(fresh), 1000)]
		fresh = fresh[len(part):]
		if _, err := a.Client.PutEvents(ctx, part); err != nil {
			return err
		}
		for _, e := range part {
			if e.Type == "usage" {
				a.sent["u"+e.Day+"|"+e.ChildID+"|"+e.Package] = e
			} else {
				a.sent["d"+e.Day+"|"+e.ChildID+"|"+e.Domain] = e
			}
		}
	}
	return nil
}

func (a *Agent) socket(ctx context.Context) {
	wait := 5 * time.Second
	for {
		if !a.Enrolled() {
			wait = time.Second
		} else {
			began := time.Now()
			err := a.Client.Socket(ctx, func(kind string, data json.RawMessage) { a.heard(ctx, kind, data) })
			if ctx.Err() == nil {
				a.log.Debug("live connection closed", "err", err)
			}
			if time.Since(began) > time.Minute {
				wait = 5 * time.Second
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
			wait = min(wait*2, 5*time.Minute)
		}
	}
}

// heard: a message only says that something changed; what it announces is fetched with a signed answer.
func (a *Agent) heard(ctx context.Context, kind string, data json.RawMessage) {
	try := func(f func(context.Context) error) {
		go func() {
			if err := f(ctx); err != nil {
				a.log.Warn("after "+kind, "err", err)
			}
		}()
	}
	switch kind {
	case "command":
		try(a.fetchCommands)
	case "rules.changed":
		try(a.syncRules)
	case "time.changed":
		try(func(ctx context.Context) error { return errors.Join(a.syncShared(ctx), a.syncRules(ctx)) })
	case "open", "app.updated": // whatever was said before this connection is caught up on
		poke(a.due)
	case "live_input":
		a.mu.Lock()
		on, seat := a.live, a.seat
		a.mu.Unlock()
		if on {
			_ = a.os.Input(seat, data)
		}
	}
}

// end lets go of the computer: every rule is lifted and this program removes itself.
func (a *Agent) end(wipe bool) {
	a.mu.Lock()
	if a.ended {
		a.mu.Unlock()
		return
	}
	a.ended = true
	a.mu.Unlock()
	if wipe {
		if err := a.os.Wipe(); err != nil {
			a.log.Error("could not erase the computer", "err", err)
			a.mu.Lock()
			a.ended = false
			a.mu.Unlock()
		}
		return
	}
	if err := a.os.Lift(); err != nil {
		a.log.Error("could not lift the rules", "err", err)
	}
	for _, n := range []string{"state.json", "rules.json", "lists", "games", "avatars"} {
		_ = os.RemoveAll(a.path(n))
	}
	if err := a.os.Remove(); err != nil {
		a.log.Error("could not remove the program", "err", err)
	}
}
