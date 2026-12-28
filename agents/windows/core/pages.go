package core

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Cerothen/themis/agents/windows/api"
	"github.com/Cerothen/themis/agents/windows/rules"
)

// Built from ../ui: the pages, their texts and the host script for games.
//
//go:embed all:web
var webFiles embed.FS

// pages serves what a child sees: only on this computer, and only to the window this agent opened,
// which knows a key of its own.
type pages struct {
	a     *Agent
	texts map[string]map[string]string

	mu    sync.Mutex
	keys  map[string]uint32 // to the Windows session
	news  chan struct{}
	port  int
	note  *message
	block *blocked
	admin struct {
		until time.Time
		key   string
	}
}

type message struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

// blocked is the program that was closed last, and why.
type blocked struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Reason string `json:"reason"`
	Rule   string `json:"rule"`
	asked  bool
}

func newPages(a *Agent) *pages {
	p := &pages{a: a, keys: map[string]uint32{}, news: make(chan struct{}), texts: map[string]map[string]string{}}
	if b, err := webFiles.ReadFile("web/texts.json"); err == nil {
		_ = json.Unmarshal(b, &p.texts)
	}
	return p
}

var argRe = regexp.MustCompile(`%(\d)\$[ds]`)

// text is one text in a language the pages have, with its numbers filled in.
func (p *pages) text(lang, key string, args ...int64) string {
	short, _, _ := strings.Cut(strings.ToLower(lang), "-")
	t := ""
	// A text can be worded differently for a phone.
	for _, k := range []string{key + "_" + p.a.system(), key} {
		for _, l := range []string{short, "en"} {
			if t == "" {
				t = p.texts[l][k]
			}
		}
	}
	return argRe.ReplaceAllStringFunc(t, func(m string) string {
		if n := int(m[1] - '1'); n < len(args) {
			return strconv.FormatInt(args[n], 10)
		}
		return ""
	})
}

func (p *pages) changed() {
	p.mu.Lock()
	close(p.news)
	p.news = make(chan struct{})
	p.mu.Unlock()
}

func (p *pages) message(title, body string) {
	p.mu.Lock()
	p.note = &message{title, body}
	p.mu.Unlock()
	p.changed()
}

// Blocked is called by the platform when it closed a program.
func (a *Agent) Blocked(x App) {
	a.mu.Lock()
	p := a.policy()
	reason, rule := a.blocks(p, x.App), ""
	if reason == "" {
		a.mu.Unlock()
		return
	}
	if p != nil && p.Rules.Flag("device.show_block_reason", true) {
		rule = p.Verdict(x.App).Source.Label()
	}
	a.tapped()
	seat := a.seat
	a.mu.Unlock()
	label := x.Label
	if label == "" {
		label = x.ID()
	}
	a.log.Info("closed a blocked program", "app", x.ID(), "reason", reason)
	a.pages.mu.Lock()
	a.pages.block = &blocked{ID: x.ID(), Label: label, Reason: reason, Rule: rule}
	a.pages.mu.Unlock()
	a.pages.changed()
	_ = a.os.Open(seat, "blocked")
}

// Pages starts serving and returns once the address is known.
func (a *Agent) Pages(ctx context.Context) error {
	a.mu.Lock()
	port := a.s.Port
	a.mu.Unlock()
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil && port != 0 {
		l, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		return err
	}
	a.pages.port = l.Addr().(*net.TCPAddr).Port
	a.mu.Lock()
	a.s.Port, a.dirty = a.pages.port, true
	a.mu.Unlock()
	s := &http.Server{Handler: a.pages, ReadHeaderTimeout: 10 * time.Second}
	context.AfterFunc(ctx, func() { _ = s.Close() })
	go func() { _ = s.Serve(l) }()
	return nil
}

// URL is a page's address for the window in one Windows session.
func (a *Agent) URL(session uint32, page string) string {
	p := a.pages
	p.mu.Lock()
	defer p.mu.Unlock()
	key := ""
	for k, s := range p.keys {
		if s == session {
			key = k
		}
	}
	if key == "" {
		key = uuid.NewString()
		p.keys[key] = session
	}
	return fmt.Sprintf("%s/#k=%s&page=%s", p.site().Page, key, page)
}

// Web is where the pages and games are. An iPhone closes every connection of an app in the
// background, so there the app itself answers for addresses of its own (agents/ios/bridge).
type Web struct {
	Page   string // the pages' address, without a slash at the end
	Game   string // a game's, with %s for its origin
	Frames string // what the pages may show in a frame
}

// Site replaces the local web server when it is set, before the agent starts.
var Site Web

func (p *pages) site() Web {
	if Site.Page != "" {
		return Site
	}
	return Web{fmt.Sprintf("http://127.0.0.1:%d", p.port), fmt.Sprintf("http://%%s.localhost:%d", p.port), "http://*.localhost:*"}
}

// Handler answers for the pages and the games. Requests name 127.0.0.1 or a game's <origin>.localhost.
func (a *Agent) Handler() http.Handler { return a.pages }

const pageCSP = "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; frame-src %s; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

func (p *pages) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil || port != strconv.Itoa(p.port) {
		http.Error(w, "not here", http.StatusMisdirectedRequest)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if game, ok := strings.CutSuffix(host, ".localhost"); ok {
		p.game(w, r, game)
		return
	}
	// Any other name here is a web page trying to reach this computer from outside.
	if host != "127.0.0.1" {
		http.Error(w, "not here", http.StatusMisdirectedRequest)
		return
	}
	w.Header().Set("Content-Security-Policy", fmt.Sprintf(pageCSP, p.site().Frames))
	name, isAPI := strings.CutPrefix(r.URL.Path, "/api/")
	if !isAPI {
		if name = strings.TrimPrefix(r.URL.Path, "/"); name == "" {
			name = "index.html"
		}
		sub, _ := fs.Sub(webFiles, "web")
		http.ServeFileFS(w, r, sub, name)
		return
	}
	key := r.Header.Get("X-Key")
	if r.Method == http.MethodGet && key == "" {
		key = r.URL.Query().Get("k")
	}
	p.mu.Lock()
	session, ok := p.keys[key]
	p.mu.Unlock()
	if !ok || key == "" {
		http.Error(w, "not yours", http.StatusForbidden)
		return
	}
	switch {
	case r.Method == http.MethodGet && name == "state":
		p.state(w, r, session, key)
	case r.Method == http.MethodGet && strings.HasPrefix(name, "avatar/"):
		if h := name[7:]; hex64(h) {
			http.ServeFile(w, r, p.a.path("avatars", h)) // PNG, or JPEG for a background: it finds out
		}
	case r.Method == http.MethodGet && strings.HasPrefix(name, "icon/"):
		b := p.a.os.Icon(name[5:])
		if len(b) == 0 {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "max-age=3600")
		_, _ = w.Write(b)
	case r.Method == http.MethodPost:
		var in action
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
			http.Error(w, "unreadable", http.StatusBadRequest)
			return
		}
		p.a.mu.Lock()
		here := p.a.seat.Session == session && p.a.seat.Active()
		p.a.mu.Unlock()
		out := map[string]any{}
		if !here {
			out["error"] = "away"
		} else if err := p.do(r.Context(), name, key, in, out); err != nil {
			out["error"] = err.Error()
		}
		poke(p.a.wake)
		p.changed()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	default:
		http.NotFound(w, r)
	}
}

var headRe = regexp.MustCompile(`(?i)<head[^>]*>`)

// game serves the files of the game on the screen, at an address of its own.
func (p *pages) game(w http.ResponseWriter, r *http.Request, host string) {
	a := p.a
	a.mu.Lock()
	cur := a.play
	a.mu.Unlock()
	if cur == nil || origin(cur.child, cur.game.ID) != host || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Security-Policy", csp(cur.game)+"; frame-ancestors "+p.site().Page)
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "__themis_host.js" {
		b, _ := webFiles.ReadFile("web/host.js")
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(b)
		return
	}
	if name == "" || name == "index.html" {
		b, err := os.ReadFile(filepath.Join(a.gameDir(cur.game), "index.html"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		at := 0
		if m := headRe.FindIndex(b); m != nil {
			at = m[1]
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(slices.Concat(b[:at], []byte(`<script src="/__themis_host.js"></script>`), b[at:]))
		return
	}
	root, err := os.OpenRoot(a.gameDir(cur.game))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	if strings.HasPrefix(filepath.Base(name), ".") {
		http.NotFound(w, r)
		return
	}
	http.ServeFileFS(w, r, root.FS(), name)
}

// --- What the pages show ----------------------------------------------------------------------------

type kid struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Color   string   `json:"color"`
	Symbol  string   `json:"symbol"`
	Avatar  string   `json:"avatar"`
	Kind    string   `json:"kind"` // of sign-in
	Choices []string `json:"choices,omitempty"`
}

type named struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Seconds int64  `json:"seconds"`
}

type view struct {
	Version  string          `json:"version"`
	OS       string          `json:"os"`
	Debug    bool            `json:"debug"`
	Lang     string          `json:"lang"`
	Account  string          `json:"account"`
	Brand    *rules.Branding `json:"brand"` // the server's own look
	Away     bool            `json:"away"`
	Enrolled bool            `json:"enrolled"`
	Link     string          `json:"link"`
	Rules    bool            `json:"rules"`
	Cover    string          `json:"cover"`
	Exempt   bool            `json:"exempt"`
	Lockout  string          `json:"lockout"`
	Children []kid           `json:"children"`
	Asks     bool            `json:"asks"`
	Child    *kid            `json:"child"`
	Change   bool            `json:"canChangeSignIn"`
	Day      *day            `json:"day"`
	Ask      *asking         `json:"ask"`
	Chores   []chore         `json:"chores"`
	Games    []arcade        `json:"games"`
	Earn     bool            `json:"earn"`
	Bank     *banking        `json:"bank"`
	Open     []named         `json:"open"` // what may be used although time is up
	Play     *playing        `json:"play"`
	Message  *message        `json:"message"`
	Blocked  *blocked        `json:"blocked"`
	AskApps  bool            `json:"askApps"`
	Sharing  string          `json:"sharing"`
	Privacy  *privacy        `json:"privacy"`
	Admin    *admin          `json:"admin"`
}

type day struct {
	Remaining *int64     `json:"remaining"`
	Paused    bool       `json:"paused"`
	Reason    string     `json:"reason"`
	Rule      string     `json:"rule"`
	Until     *time.Time `json:"until"`
	Used      int64      `json:"used"`
	Devices   []named    `json:"devices"`
	Apps      []named    `json:"apps"`
	Earned    int64      `json:"earned"`
	Bonus     int64      `json:"bonus"`
}

type asking struct {
	Max     int `json:"max"`
	Step    int `json:"step"`
	Pending int `json:"pending"`
}

type chore struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Reward int64  `json:"reward"`
	Status string `json:"status"`
}

type arcade struct {
	Key  string   `json:"key"`
	Name string   `json:"name"`
	At   []string `json:"grades"`
	Own  string   `json:"own"`
	// Picture is a file of /api/avatar/, or empty.
	Picture string `json:"picture"`
}

type banking struct {
	Seconds int64 `json:"seconds"`
	Usable  bool  `json:"usable"`
	Planned int64 `json:"planned"` // set aside for this window; can be put back
	Added   int64 `json:"added"`   // all that was added to this window
	Left    int64 `json:"left"`    // of it, part of the time left
	// The most that can be earned in this window, 0 when nothing can, and how much of it is open.
	EarnCap  int64 `json:"earnCap"`
	Earnable int64 `json:"earnable"`
}

type playing struct {
	Free      bool           `json:"free"`
	Closed    string         `json:"closed"`
	Earnable  int64          `json:"earnable"`
	Cap       int64          `json:"cap"`
	SkipsLeft int            `json:"skipsLeft"`
	FreeSkip  bool           `json:"freeSkip"`
	ID        string         `json:"id"`
	URL       string         `json:"url"`
	Config    map[string]any `json:"config"`
	Name      string         `json:"name"`
	Marker    string         `json:"marker"`
	ShowSkip  bool           `json:"showSkip"`
	ShowMute  bool           `json:"showMute"`
	ShowPause bool           `json:"showPause"`
	Allowed   []string       `json:"allowed"`
	Trouble   string         `json:"trouble"`
	Failed    string         `json:"failed"`
	Retries   int            `json:"retries"`
	Feedback  *feedback      `json:"feedback"`
}

type privacy struct {
	Collects  map[string]bool `json:"collects"`
	Retention map[string]int  `json:"retention"`
}

type admin struct {
	Server   string           `json:"server"`
	Contact  *time.Time       `json:"contact"`
	DeviceID string           `json:"deviceId"`
	Tier     string           `json:"tier"`
	Paused   *time.Time       `json:"paused"`
	Waiting  int              `json:"waiting"`
	Window   string           `json:"window"`
	Problems []api.Capability `json:"problems"`
	Filter   string           `json:"filter"`
}

func (p *pages) kid(c *rules.Child) kid {
	k := kid{ID: c.ID, Name: c.Name, Color: c.Color, Symbol: c.AvatarSymbol, Avatar: c.Avatar, Kind: "none"}
	if c.Credential != nil && c.Credential.Kind != "" {
		k.Kind = c.Credential.Kind
	}
	if _, err := os.Stat(p.a.path("avatars", c.Avatar)); c.Avatar == "" || err != nil {
		k.Avatar = ""
	}
	return k
}

func (p *pages) view(session uint32, key string) *view {
	a := p.a
	a.mu.Lock()
	defer a.mu.Unlock()
	v := &view{Version: Version, OS: a.system(), Debug: Debug, Lang: a.seat.Lang, Account: a.seat.Name, Enrolled: a.s.Link.Cert != "", Link: a.link, Rules: a.rules != nil, Cover: a.cover, Lockout: a.lockout()}
	if a.rules != nil && a.rules.Device.Branding != nil {
		b := *a.rules.Device.Branding
		for _, hash := range []*string{&b.Logo, &b.Wordmark, &b.Picture} { // those that are here
			if _, err := os.Stat(a.path("avatars", *hash)); *hash == "" || err != nil {
				*hash = ""
			}
		}
		v.Brand = &b
	}
	if a.seat.Session != session || !a.seat.Active() {
		v.Away = true
		return v
	}
	if a.sharing {
		v.Sharing = "view"
		if a.live {
			v.Sharing = "control"
		}
	}
	p.mu.Lock()
	v.Message, v.Blocked = p.note, p.block
	isAdmin := p.admin.key == key && time.Now().Before(p.admin.until)
	p.mu.Unlock()
	if isAdmin {
		v.Admin = &admin{Server: a.s.Link.URL, DeviceID: a.s.Link.DeviceID, Tier: a.facts.Tier, Waiting: len(a.s.Events) + int(a.s.Seq-a.s.Uploaded)}
		if !a.contact.IsZero() {
			v.Admin.Contact = &a.contact
		}
		if a.Now().Before(a.s.Paused) {
			v.Admin.Paused = &a.s.Paused
		}
		for _, c := range a.facts.Capabilities {
			if !c.Available {
				v.Admin.Problems = append(v.Admin.Problems, c)
			}
		}
		if a.dnsErr != nil {
			v.Admin.Filter = a.dnsErr.Error()
		}
	}
	d := a.policy()
	if d == nil {
		return v
	}
	v.Exempt, v.Asks = d.Account.Exempt, a.asks()
	for i := range a.rules.Children {
		v.Children = append(v.Children, p.kid(&a.rules.Children[i]))
	}
	v.AskApps = d.Child != nil && d.Rules.Flag("software.install_requests", false)
	r := d.Rules
	v.Privacy = &privacy{Retention: a.rules.Device.Retention, Collects: map[string]bool{
		"usage": r.Flag("software.report_usage", true), "web": r.Flag("web.history", true), "dns": r.Flag("web.history", true) && r.Text("web.network_mode", "off") == "dns_filter",
		"games": true, "screenshots": a.system() == "windows", "files": a.system() == "windows"}}
	if a.system() == "ios" { // the system shows neither to an app
		v.Privacy.Collects["web"], v.Privacy.Collects["dns"] = false, false
	}
	c := d.Child
	if c == nil {
		return v
	}
	if v.Admin != nil && d.Slot != nil {
		v.Admin.Window = d.Slot.Source.Label()
	}
	me := p.kid(c)
	v.Child, v.Change = &me, r.Flag("login.child_can_change", true)
	entries := a.entries(c.ID)
	shared := a.s.Shared.Child(c.ID)
	used := a.usedOn(c.ID, d.Today)
	t := &day{Paused: d.Paused, Reason: d.Reason, Remaining: d.Remaining}
	v.Day = t
	if d.Slot != nil {
		if !d.Slot.Extra {
			t.Until = &d.Slot.End
		}
		if d.Reason != "" && r.Flag("device.show_block_reason", true) {
			t.Rule = d.Slot.Source.Label()
		}
	}
	parts := maps.Clone(a.s.Parts)
	for _, u := range shared.Usage {
		if _, here := a.apps[u.Package]; !here && u.System {
			parts[u.Package] = true
		}
	}
	shows := func(id string) bool {
		x, ok := a.apps[id]
		if !ok {
			x.Keys = []string{id}
		}
		x.Part = parts[id]
		return d.Shows(x.App)
	}
	others := map[string]int64{}
	for _, u := range shared.Usage {
		if u.Day == d.Today && shows(u.Package) {
			others[u.DeviceID] += u.Seconds
		}
	}
	for id, s := range used {
		if !shows(id) {
			continue
		}
		t.Used += s
		if s >= 60 {
			t.Apps = append(t.Apps, named{id, a.label(id), s})
		}
	}
	slices.SortFunc(t.Apps, func(a, b named) int { return int(b.Seconds - a.Seconds) })
	t.Apps = t.Apps[:min(len(t.Apps), 5)]
	mine := t.Used
	for id, s := range others {
		mine -= s
		t.Devices = append(t.Devices, named{id, a.s.Shared.Devices[id], s})
	}
	t.Devices = append([]named{{"", "", max(mine, 0)}}, t.Devices...)
	for _, e := range entries {
		if e.At.In(d.Zone).Format(time.DateOnly) != d.Today {
			continue
		}
		switch e.Kind {
		case rules.Earned:
			t.Earned += e.Seconds
		case rules.Revoked, rules.RevokedWindow:
			t.Earned -= e.Seconds
		case rules.Granted:
			t.Bonus += e.Seconds
		case rules.Taken:
			t.Bonus -= e.Seconds
		}
	}
	t.Earned = max(t.Earned, 0)
	v.Earn = d.Earning() != nil
	v.Bank = &banking{Seconds: d.Free, Usable: d.UsesBank(), Planned: d.Planned, Added: d.Added, Left: d.Banked}
	if e := d.Earning(); e != nil {
		v.Bank.EarnCap, v.Bank.Earnable = e.MaxMinutesPerWindow*60, rules.Earnable(d.Slot, e, entries)
	}
	if r.Flag("time.allow_requests", true) {
		v.Ask = &asking{Max: r.Int("time.request_max_minutes", 60), Step: max(r.Int("time.request_step_minutes", 1), 1)}
		if q := shared.Request; q != nil && q.Status == "pending" {
			v.Ask.Pending = q.Minutes
		}
		for _, e := range a.s.Events {
			if e.Type == "time_request" && e.ChildID == c.ID {
				v.Ask.Pending = e.Minutes
			}
		}
	}
	if r.Flag("time.chores", true) {
		for _, x := range c.Chores {
			if !x.DueOn(d.Now.In(d.Zone)) {
				continue
			}
			st := ""
			for _, s := range shared.Chores {
				if s.ChoreID == x.ID && s.Day == d.Today {
					st = s.Status
				}
			}
			for _, e := range a.s.Events {
				if e.Type == "chore_done" && e.ChoreID == x.ID && e.Day == d.Today {
					st = "pending"
				}
			}
			v.Chores = append(v.Chores, chore{x.ID, x.Name, x.RewardSeconds, st})
		}
	}
	for _, g := range a.freeGames(c) {
		pkg := a.rules.Game(g.Key)
		if pkg == nil || !a.ready(pkg) {
			continue
		}
		x := arcade{Key: g.Key, Name: g.Name}
		if x.Name == "" {
			x.Name = pkg.Name
		}
		for _, grade := range rules.Grades {
			if n := rules.GradeNumber(grade); n >= g.GradeMin && n <= g.GradeMax && slices.Contains(pkg.SupportedGrades, rules.PackageGrade(grade)) {
				x.At = append(x.At, grade)
			}
		}
		if len(x.At) == 0 {
			continue
		}
		if _, err := os.Stat(a.path("avatars", pkg.Preview)); hex64(pkg.Preview) && err == nil {
			x.Picture = pkg.Preview
		}
		x.Own = x.At[0]
		for _, grade := range x.At {
			if rules.GradeNumber(grade) <= rules.GradeNumber(c.Grade) {
				x.Own = grade
			}
		}
		v.Games = append(v.Games, x)
	}
	if a.cover != "" {
		for id, x := range a.apps {
			if x.Launchable && !x.System && !x.Essential && d.Verdict(x.App).Reason == "" && len(v.Open) < 60 {
				v.Open = append(v.Open, named{ID: id, Label: x.Label})
			}
		}
		slices.SortFunc(v.Open, func(a, b named) int { return strings.Compare(strings.ToLower(a.Label), strings.ToLower(b.Label)) })
	}
	if a.playing.on {
		v.Play = a.showPlay(d)
	}
	return v
}

func (a *Agent) label(id string) string {
	if x, ok := a.apps[id]; ok && x.Label != "" {
		return x.Label
	}
	if g, ok := strings.CutPrefix(id, "arcade:"); ok {
		if x := a.rules.Game(g); x != nil {
			return x.Name
		}
	}
	if s := a.s.Labels[id]; s != "" {
		return s
	}
	return id
}

func (a *Agent) showPlay(d *rules.Policy) *playing {
	v := &playing{Free: a.playing.free, Closed: a.playing.closed}
	if e := d.Earning(); e != nil && !v.Free {
		v.Cap, v.Earnable = e.MaxMinutesPerWindow*60, rules.Earnable(d.Slot, e, a.entries(d.Child.ID))
		v.SkipsLeft = a.skipsLeft(d.Child.ID, e)
		if rules.EarningRevoked(d.Slot, a.entries(d.Child.ID)) {
			v.Cap = 0
		}
	}
	r := a.play
	if r == nil {
		return v
	}
	if r.loading && r.trouble == "" && time.Since(r.started) > startLimit {
		a.broke("Not ready after 15 seconds")
	}
	g := r.game
	v.ID, v.URL, v.Config, v.Name = r.id, fmt.Sprintf(a.pages.site().Game+"/?r=%s", origin(r.child, g.ID), r.id), r.config, g.Name
	v.Marker = fmt.Sprintf("%s %s · %s · seed %s", g.Name, g.Version, r.grade, r.seed)
	v.ShowSkip, v.ShowMute, v.ShowPause, v.FreeSkip = g.ShowSkip, g.ShowMute, g.ShowPause, a.freeSkip(r)
	v.Allowed, v.Trouble, v.Failed, v.Retries, v.Feedback = g.Permissions, r.trouble, r.failed, r.retries, r.feedback
	return v
}

// state answers when something changed since the version the page has, or after 25 seconds.
func (p *pages) state(w http.ResponseWriter, r *http.Request, session uint32, key string) {
	since, end := r.URL.Query().Get("since"), time.After(25*time.Second)
	for {
		p.mu.Lock()
		news := p.news
		p.mu.Unlock()
		b, err := json.Marshal(p.view(session, key))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		tag := api.SHA256(b)[:16]
		if tag != since {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"tag":%q,"view":%s}`, tag, b)
			return
		}
		select {
		case <-news:
		case <-end:
			w.WriteHeader(http.StatusNoContent)
			return
		case <-r.Context().Done():
			return
		}
	}
}

// --- What the pages can ask for -------------------------------------------------------------------------

type action struct {
	Child   string      `json:"child"`
	Kind    string      `json:"kind"`
	Secret  string      `json:"secret"`
	New     string      `json:"new"`
	Minutes int         `json:"minutes"`
	Limit   int         `json:"limit"`
	Seconds int64       `json:"seconds"`
	Reason  string      `json:"reason"`
	ID      string      `json:"id"`
	Key     string      `json:"key"`
	Grade   string      `json:"grade"`
	Mode    string      `json:"mode"`
	Earn    bool        `json:"earn"`
	Bank    bool        `json:"bank"`
	URL     string      `json:"url"`
	Width   int         `json:"width"`
	Height  int         `json:"height"`
	Game    gameMessage `json:"game"`
	Setup   Settings    `json:"setup"`
}

var errNo = errors.New("no")

// check tries a secret of a child, or the device PIN for nobody. One that isn't right here may have
// been changed a moment ago, so the server is asked before anybody is told it is wrong.
func (a *Agent) check(ctx context.Context, child, secret string, here func() bool, out map[string]any) bool {
	wait := func() bool {
		w := a.s.Tries.Wait()
		if w > 0 {
			out["wait"] = int(w/time.Second) + 1
		}
		return w > 0
	}
	a.mu.Lock()
	if wait() {
		a.mu.Unlock()
		return false
	}
	a.s.Tries.Take()
	a.mu.Unlock()
	ok := here()
	if !ok && secret != "" {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		var err error
		if ok, err = a.Client.CheckSecret(ctx, child, secret); err != nil {
			a.log.Info("server not asked about a sign-in", "err", err)
		}
		if ok {
			poke(a.due) // the rules here are old
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.dirty = true
	if ok {
		a.s.Tries.Right()
	} else {
		wait()
	}
	return ok
}

func (p *pages) do(ctx context.Context, name, key string, in action, out map[string]any) error {
	a := p.a
	a.mu.Lock()
	seat := a.seat
	d := a.policy()
	var target *rules.Child
	if a.rules != nil {
		target = a.rules.Child(in.Child)
	}
	a.mu.Unlock()
	var child *rules.Child
	if d != nil {
		child = d.Child
	}
	if sub, ok := strings.CutPrefix(name, "admin/"); ok {
		return p.doAdmin(ctx, sub, key, in, child, out)
	}
	switch name {
	case "setup": // whoever installed it says where the server is
		if a.Enrolled() {
			return errNo
		}
		if a.Use(in.Setup) != nil {
			return errors.New("setup_failed")
		}
	case "choices": // the pictures to choose from
		if target == nil || target.Credential == nil {
			return errNo
		}
		a.mu.Lock()
		own := a.symbols[target.Credential.Hash]
		a.mu.Unlock()
		if own == "" {
			return errNo
		}
		out["choices"] = rules.SymbolChoices(own)
	case "signin":
		if target == nil {
			return errNo
		}
		if c := target.Credential; c != nil && c.Kind != "none" && c.Kind != "" && !a.check(ctx, target.ID, in.Secret, func() bool { return rules.CheckSecret(c.Hash, in.Secret) }, out) {
			out["wrong"] = true
			return nil
		}
		a.mu.Lock()
		a.quit()
		a.signed.account, a.signed.child = seat.Account, target.ID
		a.mu.Unlock()
		a.log.Info("signed in", "child", target.Name)
		poke(a.due)
	case "leave":
		a.mu.Lock()
		a.quit()
		a.signed.account, a.signed.child, a.s.Signed = "", "", signedIn{}
		a.mu.Unlock()
	case "change": // the child's own sign-in
		if child == nil || !child.Flag("login.child_can_change", true) || in.Kind != "" && !rules.Acceptable(in.Kind, in.New) {
			return errNo
		}
		if c := child.Credential; c != nil && c.Kind != "none" && c.Kind != "" && !a.check(ctx, child.ID, in.Secret, func() bool { return rules.CheckSecret(c.Hash, in.Secret) }, out) {
			out["wrong"] = true
			return nil
		}
		if in.Kind == "" {
			return nil // only asking whether the old one is right
		}
		hash := ""
		if in.Kind != "none" {
			hash = rules.HashSecret(in.New)
		}
		if err := a.Client.PutCredential(ctx, child.ID, in.Kind, hash); err != nil {
			a.log.Warn("sign-in not changed", "err", err)
			return errors.New("needs_server")
		}
		return a.syncRules(ctx)
	case "ask":
		if child == nil || !child.Flag("time.allow_requests", true) {
			return errNo
		}
		n := min(max(in.Minutes, 1), child.Int("time.request_max_minutes", 60))
		a.mu.Lock()
		a.event(api.Event{Type: "time_request", ChildID: child.ID, Minutes: n, Reason: cut(strings.TrimSpace(in.Reason), 500)})
		a.mu.Unlock()
		poke(a.send)
	case "chore":
		if child == nil || !slices.ContainsFunc(child.Chores, func(c rules.Chore) bool { return c.ID == in.ID }) {
			return errNo
		}
		a.mu.Lock()
		if !slices.ContainsFunc(a.s.Events, func(e api.Event) bool { return e.Type == "chore_done" && e.ChoreID == in.ID && e.Day == d.Today }) {
			a.event(api.Event{Type: "chore_done", ChildID: child.ID, ChoreID: in.ID, Day: d.Today})
		}
		a.mu.Unlock()
		poke(a.send)
	case "bank":
		if child == nil {
			return errNo
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		// Less than nothing puts back what isn't used yet, which is possible at any time.
		if d = a.policy(); d == nil || d.Child == nil || d.Child.ID != child.ID || d.Slot == nil || in.Seconds > 0 && !d.UsesBank() {
			return errNo
		}
		if in.Seconds > 0 {
			a.record(child.ID, rules.Withdrawn, min(in.Seconds, d.Free), d.Slot.Ref)
		} else {
			a.record(child.ID, rules.Returned, min(-in.Seconds, d.Planned), d.Slot.Ref)
		}
		a.s.BankAsked, a.dirty = child.ID+"|"+d.Slot.Ref, true
		poke(a.send)
	case "askapp":
		p.mu.Lock()
		b := p.block
		if b != nil {
			b.asked = true
		}
		p.mu.Unlock()
		if b == nil || child == nil || !child.Flag("software.install_requests", false) {
			return errNo
		}
		a.mu.Lock()
		a.event(api.Event{Type: "app_request", ChildID: child.ID, Package: b.ID, Label: cut(b.Label, 200)})
		a.mu.Unlock()
		poke(a.send)
	case "dismiss":
		p.mu.Lock()
		p.note, p.block = nil, nil
		p.mu.Unlock()
	case "launch":
		a.mu.Lock()
		x, ok := a.apps[in.ID]
		ok = ok && x.Launchable && d != nil && d.Verdict(x.App).Reason == ""
		if ok {
			a.grace = a.Now().Add(15 * time.Second)
		}
		a.mu.Unlock()
		if !ok {
			return errNo
		}
		return a.os.Launch(seat, in.ID)
	case "lock":
		return a.os.Lock(seat)
	case "signout":
		return a.os.SignOut(seat)
	case "play":
		a.mu.Lock()
		if child == nil {
			a.mu.Unlock()
			return errNo
		}
		a.playing = playState{on: true, free: in.Key != "", key: in.Key, grade: in.Grade, width: in.Width, height: in.Height, lang: seat.Lang}
		if in.Key != "" && !slices.Contains(rules.Grades, in.Grade) {
			a.playing.grade = child.Grade
		}
		a.next()
		a.mu.Unlock()
		a.mu.Lock()
		var games []string
		for _, g := range a.rules.CustomGames {
			if a.play != nil && a.play.game.ID == g.ID {
				games = append(games, g.ID)
			}
		}
		a.mu.Unlock()
		go a.fetchSaves(context.WithoutCancel(ctx), child.ID, games)
	case "game":
		a.mu.Lock()
		if a.play != nil && a.play.id == in.ID {
			a.gameSaid(in.Game)
		}
		a.mu.Unlock()
	case "next", "retry", "skip", "quit":
		a.mu.Lock()
		defer a.mu.Unlock()
		if name == "quit" {
			a.quit()
			return nil
		}
		if !a.playing.on || a.play != nil && a.play.id != in.ID {
			return nil // pressed twice
		}
		switch {
		case name == "retry":
			a.retry()
		case name == "skip":
			a.skip()
		case a.play == nil || a.play.done:
			a.next()
		}
	default:
		return errNo
	}
	return nil
}

func (p *pages) doAdmin(ctx context.Context, name, key string, in action, child *rules.Child, out map[string]any) error {
	a := p.a
	if name == "open" {
		a.mu.Lock()
		hash := ""
		if a.rules != nil {
			hash = a.rules.Device.OverridePinHash
		}
		a.mu.Unlock()
		if hash == "" && extraPIN == "" {
			return errors.New("no_pin_yet")
		}
		if !a.check(ctx, "", in.Secret, func() bool {
			return extraPIN != "" && in.Secret == extraPIN || hash != "" && rules.CheckSecret(hash, in.Secret)
		}, out) {
			out["wrong"] = true
			return nil
		}
		p.mu.Lock()
		p.admin.key, p.admin.until = key, time.Now().Add(10*time.Minute)
		p.mu.Unlock()
		return nil
	}
	p.mu.Lock()
	ok := p.admin.key == key && time.Now().Before(p.admin.until)
	if ok {
		p.admin.until = time.Now().Add(10 * time.Minute)
	}
	p.mu.Unlock()
	// A computer that lost its server offers these to everybody.
	a.mu.Lock()
	lost := a.lockout()
	a.mu.Unlock()
	if !ok && !(name == "address" && lost != "") && !(name == "remove" && lost == "released") && !(name == "erase" && lost == "locked") {
		return errNo
	}
	set := func(f func()) error {
		a.mu.Lock()
		f()
		a.dirty = true
		a.mu.Unlock()
		a.save(true)
		return nil
	}
	switch name {
	case "close":
		p.mu.Lock()
		p.admin.until = time.Time{}
		p.mu.Unlock()
	case "pause":
		until := a.Now().Add(time.Duration(min(max(in.Minutes, 1), 1440)) * time.Minute)
		if in.Minutes == 0 {
			a.mu.Lock()
			n := a.Now().In(a.zone())
			a.mu.Unlock()
			until = time.Date(n.Year(), n.Month(), n.Day()+1, 0, 0, 0, 0, n.Location())
		}
		a.log.Info("rules paused with the PIN", "until", until)
		return set(func() { a.s.Paused = until })
	case "resume":
		return set(func() { a.s.Paused, a.lifted = time.Time{}, false })
	case "window":
		if child == nil || !slices.Contains([]string{rules.Unlimited, rules.TimeLimited, rules.NoAccess}, in.Mode) || in.Minutes < 1 || in.Minutes > 1440 {
			return errNo
		}
		now := a.Now().UTC().Truncate(time.Second)
		err := set(func() {
			// It takes the place of the child's others. Time used in one that began still counts.
			a.s.Temp = slices.DeleteFunc(a.s.Temp, func(w rules.TempWindow) bool { return w.ChildID == child.ID && !w.StartsAt.Before(now) })
			for i := range a.s.Temp {
				if w := &a.s.Temp[i]; w.ChildID == child.ID && w.EndsAt.After(now) {
					w.EndsAt, w.Stopped = now, true
				}
			}
			a.s.Temp = append(a.s.Temp, rules.TempWindow{ID: uuid.NewString(), ChildID: child.ID, Mode: in.Mode, LimitMinutes: min(max(in.Limit, 0), 1440), EarningAllowed: in.Earn, AllowBank: in.Bank,
				StartsAt: now, EndsAt: now.Add(time.Duration(in.Minutes) * time.Minute)})
		})
		poke(a.send)
		return err
	case "sync":
		poke(a.due)
	case "address":
		if !strings.HasPrefix(in.URL, "http://") && !strings.HasPrefix(in.URL, "https://") {
			return errors.New("setup_failed")
		}
		err := a.Client.Try(ctx, strings.TrimRight(in.URL, "/"))
		if errors.Is(err, api.ErrUntrusted) {
			return errors.New("reconnect_other")
		}
		poke(a.due)
		if err != nil && !errors.Is(err, api.ErrPending) && !errors.Is(err, api.ErrRejected) {
			return errors.New("needs_server")
		}
	case "remove":
		a.log.Warn("removed on the computer itself")
		go a.end(false)
	case "erase":
		go a.end(true)
	default:
		return errNo
	}
	return nil
}
