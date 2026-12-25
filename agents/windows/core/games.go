package core

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	crand "crypto/rand"

	"github.com/google/uuid"

	"github.com/Cerothen/themis/agents/windows/api"
	"github.com/Cerothen/themis/agents/windows/rules"
)

// --- Packages (docs/spec/game-packages.md) ----------------------------------------------------------

const (
	maxUnpacked = 15 << 20
	maxFiles    = 1000
)

var (
	gameID      = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	gameVersion = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+-]{0,31}$`)
)

func (a *Agent) gameDir(g *rules.Game) string { return a.path("games", g.ID+"@"+g.Version) }

func safeGame(g *rules.Game) bool {
	return len(g.ID) <= 64 && gameID.MatchString(g.ID) && gameVersion.MatchString(g.Version)
}

// ready reports whether the package is unpacked and the one the rules name.
func (a *Agent) ready(g *rules.Game) bool {
	if !safeGame(g) {
		return false
	}
	b, err := os.ReadFile(filepath.Join(a.gameDir(g), ".package_hash"))
	return err == nil && string(b) == g.PackageHash
}

func (a *Agent) syncGames(ctx context.Context, r *rules.Bundle) error {
	keep := map[string]bool{}
	var errs []error
	for i := range r.CustomGames {
		g := &r.CustomGames[i]
		if !safeGame(g) {
			a.log.Warn("game with an unsafe id or version", "id", g.ID)
			continue
		}
		keep[g.ID+"@"+g.Version] = true
		if a.ready(g) {
			continue
		}
		if err := a.fetchGame(ctx, g); err != nil {
			errs = append(errs, fmt.Errorf("%s %s: %w", g.ID, g.Version, err))
		}
	}
	a.sweep("games", keep)
	return errors.Join(errs...)
}

func (a *Agent) fetchGame(ctx context.Context, g *rules.Game) error {
	b, err := a.Client.Game(ctx, g.ID, g.Version)
	if err != nil {
		return err
	}
	if api.SHA256(b) != g.PackageHash {
		return errors.New("the download is damaged")
	}
	files, err := unpack(b)
	if err != nil {
		return err
	}
	tmp := a.path("games", ".staging")
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	files[".package_hash"] = []byte(g.PackageHash)
	for name, data := range files {
		if err := writeFile(filepath.Join(tmp, filepath.FromSlash(name)), data); err != nil {
			return err
		}
	}
	dest := a.gameDir(g)
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}

// unpack reads a package with the same checks as the server.
func unpack(b []byte) (map[string][]byte, error) {
	files, total := map[string][]byte{}, 0
	for r := tar.NewReader(bytes.NewReader(b)); ; {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag == tar.TypeDir || h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		if h.Typeflag != tar.TypeReg {
			return nil, fmt.Errorf("%s: only plain files and folders are allowed", h.Name)
		}
		name := path.Clean(h.Name)
		if strings.ContainsAny(h.Name, "\\\x00:") || path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") || !filepath.IsLocal(filepath.FromSlash(name)) {
			return nil, fmt.Errorf("unsafe path %q", h.Name)
		}
		if base := path.Base(name); base == ".DS_Store" || strings.HasPrefix(base, "._") {
			continue
		}
		if total += int(h.Size); h.Size > maxUnpacked || total > maxUnpacked || len(files) >= maxFiles {
			return nil, errors.New("the package is too large")
		}
		data, err := io.ReadAll(r)
		if err != nil {
			return nil, err
		}
		files[name] = data
	}
	// A package made from a folder has everything in one folder.
	if _, ok := files["manifest.json"]; !ok {
		top := ""
		for name := range files {
			dir, _, ok := strings.Cut(name, "/")
			if !ok || top != "" && dir != top {
				return nil, errors.New("manifest.json is missing")
			}
			top = dir
		}
		inner := map[string][]byte{}
		for name, data := range files {
			inner[strings.TrimPrefix(name, top+"/")] = data
		}
		files = inner
	}
	if files["index.html"] == nil {
		return nil, errors.New("index.html is missing")
	}
	return files, nil
}

// origin is the host a game runs at: one per game and child, so their storage stays apart.
func origin(child, game string) string { return api.SHA256([]byte(child + "|" + game))[:24] }

// csp is what a game's page may load, as in the server's viewer (internal/games/replay.go).
func csp(g *rules.Game) string {
	from := "'self' data: blob:"
	for _, h := range g.Hosts {
		from += " https://" + h + " wss://" + h
	}
	return "default-src " + from + "; script-src 'self' blob: 'unsafe-inline' 'unsafe-eval' 'wasm-unsafe-eval'; style-src " + from + " 'unsafe-inline'; worker-src 'self' blob:; " +
		"connect-src " + from + "; frame-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'"
}

func runsOn(g *rules.Game, chrome int) bool { return chrome == 0 || chrome >= g.MinChrome }

// --- Playing ----------------------------------------------------------------------------------------

// playState is what goes on over several rounds.
type playState struct {
	on     bool
	free   bool   // a free-time game: uses screen time, never earns
	key    string // which one
	grade  string
	last   string
	broken map[string]bool // games that broke down since this was opened
	closed string          // why there is nothing to play: a text's key
	width  int
	height int
	lang   string
}

// round is one puzzle.
type round struct {
	id       string
	game     *rules.Game
	child    string
	grade    string
	seed     string
	config   map[string]any
	shown    time.Time
	started  time.Time
	loading  bool
	done     bool
	left     bool // the child went to another program meanwhile
	retries  int
	trouble  string // it broke down, so skipping is free
	failed   string // it can't go on
	feedback *feedback
}

type feedback struct {
	Passed bool     `json:"passed"`
	Text   string   `json:"text"` // a text's key
	Earned int64    `json:"earned"`
	Answer string   `json:"answer,omitempty"`
	Score  *float64 `json:"score,omitempty"`
	Max    *float64 `json:"maxScore,omitempty"`
	Stars  *int     `json:"stars,omitempty"`
}

// Everything below expects a.mu to be held, unless it says otherwise.

func (a *Agent) quit() {
	a.play, a.playing = nil, playState{}
}

// freeGames are the free-time games a child can play here.
func (a *Agent) freeGames(c *rules.Child) []rules.ArcadeGame {
	if c == nil || !c.Flag("games.arcade", false) || len(c.Arcade) == 0 {
		return nil
	}
	var out []rules.ArcadeGame
	for _, g := range c.Arcade {
		if p := a.rules.Game(g.Key); p != nil && runsOn(p, a.facts.WebEngine) {
			out = append(out, g)
		}
	}
	if out == nil {
		out = []rules.ArcadeGame{{Key: rules.BasicGame, GradeMin: -1, GradeMax: 8}}
	}
	return out
}

// freeBlocked is why a free-time game can't be played now (a text's key), or "".
func (a *Agent) freeBlocked(p *rules.Policy) string {
	switch {
	case p == nil:
		return "waiting_for_rules"
	case p.Child == nil:
		return "nobody_signed_in"
	case !slices.ContainsFunc(a.freeGames(p.Child), func(g rules.ArcadeGame) bool { return g.Key == a.playing.key }):
		return "games_off"
	case p.Reason != "":
		return "locked_now"
	}
	return ""
}

func (a *Agent) skipsLeft(child string, e *rules.EarningProfile) int {
	var at []time.Time
	for _, s := range a.s.Skips[child] {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			at = append(at, t)
		}
	}
	return e.SkipsLeft(at, a.Now())
}

// playable reports whether a game can be played here at a grade; soon also counts one that is
// still to be downloaded.
func (a *Agent) playable(key, grade string, e *rules.EarningProfile, soon bool) bool {
	g := a.rules.Game(key)
	return g != nil && (!g.Arcade || e.ArcadeToLearning) && runsOn(g, a.facts.WebEngine) &&
		slices.Contains(g.SupportedGrades, rules.PackageGrade(grade)) && (soon || a.ready(g))
}

// next starts a round, or says why there is none.
func (a *Agent) next() {
	st, p := &a.playing, a.policy()
	a.play, st.closed = nil, ""
	key, grade := st.key, st.grade
	if st.free {
		if st.closed = a.freeBlocked(p); st.closed != "" {
			return
		}
	} else {
		if p == nil || p.Child == nil {
			st.closed = "nobody_signed_in"
			return
		}
		e := p.Earning()
		if e == nil {
			st.closed = "earn_closed"
			return
		}
		if rules.EarningRevoked(p.Slot, a.entries(p.Child.ID)) {
			st.closed = "earn_revoked"
			return
		}
		if rules.Earnable(p.Slot, e, a.entries(p.Child.ID)) <= 0 {
			st.closed = "earn_full"
			return
		}
		own := p.Child.Grade
		if own == "" {
			own = "1"
		}
		level := func(g rules.WeightedGame) string { return rules.Grade(rules.GradeNumber(own) + g.GradeOffset) }
		var can []rules.WeightedGame
		soon := false
		for _, g := range e.Games {
			if g.Weight > 0 && a.playable(g.Key, level(g), e, false) {
				can = append(can, g)
			} else if g.Weight > 0 && a.playable(g.Key, level(g), e, true) {
				soon = true
			}
		}
		basic := a.rules.Game(rules.BasicGame)
		g := rules.Pick(e.Varied(rules.Offer(can, st.broken, basic != nil && a.ready(basic)), a.playedIn(p)), st.last)
		if g == nil {
			st.closed = "earn_no_games"
			if soon || basic != nil {
				st.closed = "games_loading"
				poke(a.due)
			}
			return
		}
		key, grade = g.Key, level(*g)
	}
	g := a.rules.Game(key)
	if g == nil || !a.ready(g) {
		st.closed = "game_not_ready"
		if g != nil {
			poke(a.due)
		}
		return
	}
	st.last = key
	if !st.free {
		a.notePlayed(p, key)
	}
	a.begin(p, g, rules.PackageGrade(grade), strconv.FormatUint(a.nextSeed(p, g), 10))
}

// playedIn are the games that came up in the child's current earning window, oldest first.
func (a *Agent) playedIn(p *rules.Policy) []string {
	for _, x := range a.s.Played {
		if x.ChildID == p.Child.ID && x.Ref == p.Slot.Ref {
			return x.Games
		}
	}
	return nil
}

// notePlayed adds a game to those; a new window starts afresh.
func (a *Agent) notePlayed(p *rules.Policy, key string) {
	games := append(slices.Clone(a.playedIn(p)), key)
	games = games[max(len(games)-1000, 0):]
	a.s.Played = append(slices.DeleteFunc(a.s.Played, func(x rules.Played) bool { return x.ChildID == p.Child.ID }), rules.Played{ChildID: p.Child.ID, Ref: p.Slot.Ref, Games: games})
	a.dirty = true
}

// nextSeed is the seed of a child's next round of a game. It starts anywhere and then counts up: games
// deal their words and questions by it, so that none comes back before its list was used.
func (a *Agent) nextSeed(p *rules.Policy, g *rules.Game) uint64 {
	key := "|" + g.ID
	if p != nil && p.Child != nil {
		key = p.Child.ID + key
	}
	seed, known := a.s.Seeds[key]
	if !known {
		var b [8]byte
		_, _ = crand.Read(b[:])
		seed = binary.LittleEndian.Uint64(b[:])
	}
	if a.s.Seeds == nil {
		a.s.Seeds = map[string]uint64{}
	}
	a.s.Seeds[key], a.dirty = seed+1, true
	return seed + 1
}

func (a *Agent) begin(p *rules.Policy, g *rules.Game, grade, seed string) {
	child := p.Child.ID
	saved := json.RawMessage("{}")
	if s := a.s.Saves[child+"|"+g.ID]; s != nil && json.Valid([]byte(s.State)) {
		saved = json.RawMessage(s.State)
	}
	access := p.Child.Accessibility
	if len(access) == 0 {
		access = json.RawMessage(`{"reducedMotion":false,"colorblindMode":false,"highContrast":false}`)
	}
	settings := g.Settings
	if settings == nil {
		settings = map[string]any{}
	}
	a.play = &round{id: uuid.NewString(), game: g, child: child, grade: grade, seed: seed, loading: true, started: time.Now(), config: map[string]any{
		"seed": seed, "grade": grade, "locale": locale(a.playing.lang, g.Locales), "levelIndex": 0, "settings": settings, "contentPayload": []any{},
		"permissions": a.permissions(p, g), "savedState": saved, "accessibilityPrefs": access,
		"safeAreaInsets": map[string]int{"top": 0, "bottom": 0, "left": 0, "right": 0}, "replayMode": false, "replayState": nil,
		"viewport": map[string]int{"width": a.playing.width, "height": a.playing.height},
	}}
}

// permissions are those a parent allowed that a computer can honour.
func (a *Agent) permissions(p *rules.Policy, g *rules.Game) []string {
	aloud := false
	switch p.Rules.Text("games.read_aloud", "auto") {
	case "on":
		aloud = true
	case "auto":
		aloud = rules.GradeNumber(p.Child.Grade) <= 2
	}
	out := []string{}
	for _, x := range g.Permissions {
		switch x {
		case "speak":
			if aloud || g.RequiresAudio {
				out = append(out, x)
			}
		case "keepAwake", "camera", "microphone", "location":
			out = append(out, x)
		}
	}
	return out
}

// locale is the language tag for a game: the account's when the game has that language.
func locale(tag string, supported []string) string {
	short := func(s string) string { s, _, _ = strings.Cut(strings.ToLower(s), "-"); return s }
	for _, s := range supported {
		if strings.EqualFold(s, tag) || short(s) == short(tag) {
			return tag
		}
	}
	if len(supported) > 0 {
		return supported[0]
	}
	return "en"
}

func (a *Agent) freeSkip(r *round) bool { return a.playing.free || r.game.FreeSkips || r.trouble != "" }

// broke notes that a game broke down in a way that shows: the round costs no skip, and other
// games go first.
func (a *Agent) broke(why string) {
	r := a.play
	if r == nil || r.done || r.trouble != "" {
		return
	}
	a.log.Warn("a game broke down", "game", r.game.Key, "why", why)
	r.trouble = cut(why, 500)
	if a.playing.broken == nil {
		a.playing.broken = map[string]bool{}
	}
	a.playing.broken[r.game.Key] = true
}

// startLimit: a game that shows nothing for this long can be skipped for free.
const startLimit = 15 * time.Second

type gameMessage struct {
	Type    string `json:"type"`
	Passed  bool   `json:"passed"`
	Result  string `json:"result"`
	State   string `json:"state"`
	Message string `json:"message"`
	Fatal   bool   `json:"fatal"`
	Crash   bool   `json:"crash"`
}

// gameSaid handles one message of the running game.
func (a *Agent) gameSaid(m gameMessage) {
	r := a.play
	if r == nil || r.done {
		return
	}
	switch m.Type {
	case "ready":
		if r.loading {
			r.loading, r.shown = false, time.Now()
		}
	case "save":
		if len(m.State) <= 65536 && json.Valid([]byte(m.State)) {
			a.s.Saves[r.child+"|"+r.game.ID] = &gameSave{GameState: api.GameState{State: m.State, UpdatedAt: a.Now().UTC().Format(time.RFC3339Nano)}}
			a.dirty = true
			poke(a.send)
		}
	case "error":
		a.log.Info("game error", "game", r.game.Key, "message", cut(m.Message, 300), "fatal", m.Fatal)
		if m.Fatal || m.Crash {
			a.broke(m.Message)
		}
		if m.Fatal {
			r.failed = cut(m.Message, 500)
		}
	case "submit":
		a.submit(r, m.Passed, m.Result)
	case "skip":
		a.skip()
	}
}

type graded struct {
	Score      *float64        `json:"score"`
	MaxScore   *float64        `json:"maxScore"`
	Stars      *float64        `json:"stars"`
	DurationMs *float64        `json:"durationMs"`
	Telemetry  json.RawMessage `json:"telemetry"`
	Answer     any             `json:"answer"`
}

// submit: the game only says "passed"; what that earns follows the child's rules.
func (a *Agent) submit(r *round, passed bool, result string) {
	r.done = true
	var g graded
	if json.Unmarshal([]byte(result), &g) != nil {
		g, result = graded{}, "{}"
	}
	fb := &feedback{Passed: passed, Text: "not_this_time", Score: g.Score, Max: g.MaxScore}
	if s, ok := g.Answer.(string); ok && !passed {
		if s = cut(strings.TrimSpace(s), 200); s != "" {
			fb.Text, fb.Answer = "wrong_answer", s
		}
	}
	if g.Stars != nil && *g.Stars >= 0 && *g.Stars <= 5 {
		n := int(*g.Stars)
		fb.Stars = &n
	}
	open := time.Duration(0)
	if !r.shown.IsZero() {
		open = time.Since(r.shown)
	}
	if passed && a.playing.free {
		fb.Text = "solved"
	} else if passed {
		fb.Earned = a.pay(r, open)
		switch {
		case r.left:
			fb.Text = "solved_left"
		case fb.Earned == 0 && r.retries >= 2:
			fb.Text = "solved_retried"
		case fb.Earned == 0:
			fb.Text = "solved_fast"
		default:
			fb.Text = "solved"
		}
	}
	r.feedback = fb
	s := a.session(r, cut(result, 60000), passed, fb.Earned)
	s.Score, s.MaxScore, s.Stars = g.Score, g.MaxScore, fb.Stars
	if g.DurationMs != nil && *g.DurationMs >= 0 {
		n := int64(*g.DurationMs)
		s.DurationMs = &n
	}
	if len(g.Telemetry) > 0 && len(g.Telemetry) <= 16384 && g.Telemetry[0] == '{' {
		s.Telemetry = g.Telemetry
	}
	a.logSession(s)
	if !a.playing.free && !r.shown.IsZero() && r.trouble == "" && a.clickedThrough(r.child, rules.Answer{ID: s.ID, Passed: passed, Ms: open.Milliseconds(), Earned: fb.Earned}) {
		r.feedback = &feedback{Text: "earn_revoked"}
	}
}

// clickedThrough notes an answer. When the child has only been clicking through, it takes the time
// that brought back, ends earning for this window and tells parents.
func (a *Agent) clickedThrough(child string, last rules.Answer) bool {
	p := a.policy()
	if p == nil || p.Child == nil || p.Child.ID != child || p.Earning() == nil {
		return false
	}
	last.ChildID, last.Ref = child, p.Slot.Ref
	a.s.Answers = append(slices.DeleteFunc(a.s.Answers, func(x rules.Answer) bool { return x.ChildID == child && x.Ref != last.Ref }), last)
	a.dirty = true
	var mine []rules.Answer
	for _, x := range a.s.Answers {
		if x.ChildID == child {
			mine = append(mine, x)
		}
	}
	bad := rules.ClickedThrough(mine)
	if bad == nil {
		return false
	}
	gained := int64(0)
	for _, x := range bad {
		gained += x.Earned
		a.s.Revoked = append(a.s.Revoked, x.ID)
	}
	kind, n := rules.Revoke(p.Slot, p.Earning(), gained, a.bank(child), a.entries(child))
	a.record(child, kind, n, p.Slot.Ref)
	a.event(api.Event{Type: "earning_revoked", ChildID: child, Seconds: n, Questions: len(bad)})
	a.log.Info("clicked through games", "answers", len(bad), "revoked", n)
	a.s.Answers = slices.DeleteFunc(a.s.Answers, func(x rules.Answer) bool { return x.ChildID == child })
	poke(a.due) // the rounds go up with a check-in
	return true
}

// pay records what a right answer earns now.
func (a *Agent) pay(r *round, open time.Duration) int64 {
	p := a.policy()
	if p == nil || p.Child == nil || p.Child.ID != r.child || r.left {
		return 0
	}
	e := p.Earning()
	if e == nil || open < time.Duration(max(e.MinSeconds, r.game.MinSeconds))*time.Second {
		return 0
	}
	n := min(e.Credit(r.game.Key), rules.Earnable(p.Slot, e, a.entries(r.child)))
	switch r.retries {
	case 0:
	case 1:
		n /= 2
	default:
		n = 0
	}
	if n <= 0 {
		return 0
	}
	for _, kind := range rules.EarnedKinds(p.Slot, e, n) {
		a.record(r.child, kind, n, p.Slot.Ref)
	}
	return n
}

func (a *Agent) session(r *round, state string, passed bool, earned int64) api.Session {
	settings := r.game.Settings
	if settings == nil {
		settings = map[string]any{}
	}
	return api.Session{ID: uuid.NewString(), ChildID: r.child, GameID: r.game.ID, Version: r.game.Version, PackageHash: r.game.PackageHash, Grade: r.grade, Seed: r.seed,
		Settings: settings, ReplayState: state, Passed: passed, Awarded: earned, PlayedAt: a.Now().UTC().Format(time.RFC3339), Arcade: a.playing.free}
}

func (a *Agent) logSession(s api.Session) {
	a.s.Sessions = append(a.s.Sessions, s)
	if n := len(a.s.Sessions) - 5000; n > 0 {
		a.s.Sessions = a.s.Sessions[n:]
	}
	a.dirty = true
}

func (a *Agent) skip() {
	r := a.play
	if r == nil || r.done {
		return
	}
	if !a.freeSkip(r) {
		p := a.policy()
		if p == nil || p.Child == nil || p.Earning() == nil || a.skipsLeft(p.Child.ID, p.Earning()) <= 0 {
			return
		}
		old := a.s.Skips[p.Child.ID]
		a.s.Skips[p.Child.ID] = append(old[max(len(old)-100, 0):], a.Now().UTC().Format(time.RFC3339))
	}
	r.done = true
	s := a.session(r, "{}", false, 0)
	s.Skipped = true
	if r.trouble != "" { // the learning report shows what went wrong
		s.Telemetry, _ = json.Marshal(map[string]string{"crash": r.trouble})
	}
	a.logSession(s)
	a.next()
}

// retry plays the same puzzle again after a miss: half the time once, then none. What went wrong
// before still makes skipping it free.
func (a *Agent) retry() {
	r, p := a.play, a.policy()
	if r == nil || p == nil || p.Child == nil || p.Child.ID != r.child || r.feedback != nil && r.feedback.Text == "earn_revoked" || r.feedback != nil && r.feedback.Passed || r.feedback == nil && r.failed == "" {
		return
	}
	n := r.retries
	if r.feedback != nil {
		n++
	}
	a.begin(p, r.game, r.grade, r.seed)
	a.play.retries, a.play.trouble = n, r.trouble
}

// uploadGames sends played rounds and saved progress, and fetches newer saves. (a.mu not held)
func (a *Agent) uploadGames(ctx context.Context) error {
	for {
		a.mu.Lock()
		part := append([]api.Session{}, a.s.Sessions[:min(len(a.s.Sessions), 500)]...)
		var revoked []string
		if len(part) == len(a.s.Sessions) { // the server must have the rounds to mark them
			revoked = append(revoked, a.s.Revoked[:min(len(a.s.Revoked), 1000)]...)
		}
		a.mu.Unlock()
		if len(part) == 0 && len(revoked) == 0 {
			break
		}
		if err := a.Client.PutSessions(ctx, part, revoked); err != nil {
			return err
		}
		sent := map[string]bool{}
		for _, s := range part {
			sent[s.ID] = true
		}
		a.mu.Lock()
		a.s.Revoked = append([]string{}, a.s.Revoked[len(revoked):]...)
		a.s.Sessions = slices.DeleteFunc(append([]api.Session{}, a.s.Sessions...), func(s api.Session) bool { return sent[s.ID] })
		a.dirty = true
		a.mu.Unlock()
	}
	a.mu.Lock()
	waiting := map[string]*gameSave{}
	for k, s := range a.s.Saves {
		if !s.Sent {
			waiting[k] = s
		}
	}
	a.mu.Unlock()
	for k, s := range waiting {
		child, game, _ := strings.Cut(k, "|")
		err := a.Client.PutGameState(ctx, game, child, s.GameState)
		var no *api.Refused
		if err != nil && !errors.As(err, &no) {
			return err
		}
		a.mu.Lock()
		s.Sent, a.dirty = true, true
		a.mu.Unlock()
	}
	return nil
}

// fetchSaves gets a child's newer progress from their other devices before they play. (a.mu not held)
func (a *Agent) fetchSaves(ctx context.Context, child string, games []string) {
	saves, err := a.Client.GameStates(ctx, child)
	if err != nil {
		return
	}
	for _, s := range saves {
		g := s.GameID
		if !slices.Contains(games, g) {
			continue
		}
		a.mu.Lock()
		old := a.s.Saves[child+"|"+g]
		if old == nil || later(s.UpdatedAt, old.UpdatedAt) {
			a.s.Saves[child+"|"+g], a.dirty = &gameSave{s.GameState, true}, true
		}
		a.mu.Unlock()
	}
}

func later(a, b string) bool {
	x, err1 := time.Parse(time.RFC3339, a)
	y, err2 := time.Parse(time.RFC3339, b)
	return err1 == nil && (err2 != nil || x.After(y))
}
