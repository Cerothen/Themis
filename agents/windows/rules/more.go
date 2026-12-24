package rules

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	mrand "math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// --- Secrets ---------------------------------------------------------------------------------

// HashSecret stores a secret as pbkdf2-sha256$iterations$salt$hash, as every agent does.
func HashSecret(secret string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	const n = 120_000
	h, _ := pbkdf2.Key(sha256.New, secret, salt, n, 32)
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", n, base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(h))
}

// CheckSecret compares a secret with its hash.
func CheckSecret(hash, secret string) bool {
	p := strings.Split(hash, "$")
	if len(p) != 4 || p[0] != "pbkdf2-sha256" {
		return false
	}
	n, err := strconv.Atoi(p[1])
	salt, err1 := base64.RawStdEncoding.DecodeString(strings.TrimRight(p[2], "="))
	want, err2 := base64.RawStdEncoding.DecodeString(strings.TrimRight(p[3], "="))
	if err != nil || err1 != nil || err2 != nil || n < 1 || n > 10_000_000 {
		return false
	}
	h, err := pbkdf2.Key(sha256.New, secret, salt, n, len(want))
	return err == nil && len(want) >= 16 && subtle.ConstantTimeCompare(h, want) == 1
}

// Tries limits guessing: 5 wrong secrets a minute on the whole device, whoever they were for. A
// right one doesn't clear them, or a child could guess on after signing in as themselves.
type Tries struct {
	N  int         `json:"n"` // kept, so that a restart doesn't clear them
	at []time.Time // with monotonic readings, so setting the clock doesn't help
}

const mostTries = 5

// Wait is how long until the next try, 0 when it may be now.
func (t *Tries) Wait() time.Duration {
	for len(t.at) < min(t.N, mostTries) { // from before a restart
		t.at = append(t.at, time.Now())
	}
	t.at = slices.DeleteFunc(t.at, func(x time.Time) bool { return time.Since(x) >= time.Minute })
	t.N = len(t.at)
	if t.N < mostTries {
		return 0
	}
	return max(time.Minute-time.Since(t.at[0]), time.Millisecond)
}

// Take counts a try before it is looked at, so that several at once don't slip through.
func (t *Tries) Take() { t.at, t.N = append(t.at, time.Now()), t.N+1 }

// Right takes the last try back: only wrong ones count.
func (t *Tries) Right() {
	if n := len(t.at); n > 0 {
		t.at, t.N = t.at[:n-1], n-1
	}
}

// SymbolIDs are the pictures a child can pick from; ids are stored, the pictures only shown.
var SymbolIDs = strings.Fields("star sun moon rainbow cloud snowman fire flower tree cactus apple banana strawberry carrot pizza cookie cat dog rabbit bear lion frog monkey penguin owl fish octopus turtle butterfly bee dinosaur unicorn car train rocket boat ball guitar balloon robot")

// FindSymbol tells which symbol a hash was made from. Slow: keep the answer.
func FindSymbol(hash string) string {
	for _, s := range SymbolIDs {
		if CheckSecret(hash, s) {
			return s
		}
	}
	return ""
}

// SymbolChoices are four symbols in random order: the child's own and three others.
func SymbolChoices(own string) []string {
	out := []string{own}
	for _, i := range mrand.Perm(len(SymbolIDs)) {
		if s := SymbolIDs[i]; s != own && len(out) < 4 {
			out = append(out, s)
		}
	}
	mrand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

// Acceptable reports whether a new secret fits its kind.
func Acceptable(kind, s string) bool {
	switch kind {
	case "none":
		return s == ""
	case "pin":
		return len(s) >= 4 && len(s) <= 12 && strings.Trim(s, "0123456789") == ""
	case "password":
		return len(s) >= 4 && len(s) <= 64
	case "symbol":
		return slices.Contains(SymbolIDs, s)
	case "pattern":
		dots := strings.Split(s, "-")
		seen := map[string]bool{}
		for _, d := range dots {
			if len(d) != 1 || d < "1" || d > "9" || seen[d] {
				return false
			}
			seen[d] = true
		}
		return len(dots) >= 4
	}
	return false
}

// --- Domains ---------------------------------------------------------------------------------

// DomainFilter is the DNS filter's decision: the first group that lists the name or a parent
// domain decides, then the setting for unmatched names.
type DomainFilter struct {
	groups []domainGroup
	rest   bool
}

type domainGroup struct {
	block bool
	names map[string]bool
}

func domain(s string) string {
	return strings.TrimPrefix(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), "."), "*.")
}

// NewDomainFilter reads the rules; list loads a downloaded list by its hash.
func NewDomainFilter(c *Child, list func(hash string) []string) *DomainFilter {
	f := &DomainFilter{rest: c.Text("web.unmatched", "allow") == "deny"}
	for _, r := range c.Domains {
		g := domainGroup{r.Action == "deny", map[string]bool{}}
		for _, e := range r.Entries {
			g.names[domain(e)] = true
		}
		for _, h := range r.Lists {
			for _, e := range list(h) {
				g.names[domain(e)] = true
			}
		}
		f.groups = append(f.groups, g)
	}
	return f
}

// Blocks decides about one name.
func (f *DomainFilter) Blocks(name string) bool {
	name = domain(name)
	for _, g := range f.groups {
		for at := name; at != ""; {
			if g.names[at] {
				return g.block
			}
			_, at, _ = strings.Cut(at, ".")
		}
	}
	return f.rest
}

var googleRe = regexp.MustCompile(`^(www\.)?google\.(com|[a-z]{2}|com?\.[a-z]{2}|cat)$`)

// SafeName is the host whose address to give instead of name's, or "" to leave it alone. Search
// engines and YouTube publish these.
func SafeName(name string, safeSearch bool, youtube string) string {
	switch name = domain(name); {
	case safeSearch && googleRe.MatchString(name):
		return "forcesafesearch.google.com"
	case safeSearch && (name == "www.bing.com" || name == "bing.com"):
		return "strict.bing.com"
	case safeSearch && (name == "duckduckgo.com" || name == "www.duckduckgo.com"):
		return "safe.duckduckgo.com"
	}
	switch name {
	case "www.youtube.com", "m.youtube.com", "youtube.com", "youtubei.googleapis.com", "youtube.googleapis.com", "www.youtube-nocookie.com":
		switch youtube {
		case "strict":
			return "restrict.youtube.com"
		case "moderate":
			return "restrictmoderate.youtube.com"
		}
	}
	return ""
}

var hostRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+(:\d+)?$`)

// CleanURL is an address bar's text as a URL without scheme, or "" when it isn't a web address.
func CleanURL(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsAny(s, " \t") {
		return ""
	}
	if scheme, rest, ok := strings.Cut(s, "://"); ok {
		if l := strings.ToLower(scheme); l != "http" && l != "https" {
			return ""
		}
		s = rest
	}
	i := strings.IndexAny(s, "/?#")
	if i < 0 {
		i = len(s)
	}
	h := strings.ToLower(s[:i])
	if !hostRe.MatchString(h) {
		return ""
	}
	return strings.TrimRight((h + s[i:])[:min(len(h)+len(s)-i, 1900)], "/")
}

// --- Games -----------------------------------------------------------------------------------

// Grades from youngest to oldest; JK is number -1.
var Grades = []string{"JK", "SK", "1", "2", "3", "4", "5", "6", "7", "8"}

// GradeNumber is the number of a grade; an unknown one counts as grade 1.
func GradeNumber(g string) int {
	if i := slices.Index(Grades, g); i >= 0 {
		return i - 1
	}
	return 1
}

// Grade is the grade with a number, kept between JK and 8.
func Grade(n int) string { return Grades[min(max(n+1, 0), len(Grades)-1)] }

// PackageGrade is how game packages write a grade: JK, SK, G1 to G8.
func PackageGrade(g string) string {
	if g != "" && g[0] >= '0' && g[0] <= '9' {
		return "G" + g
	}
	return strings.ToUpper(g)
}

// BasicGame runs on every device and stands in when nothing else does.
const BasicGame = "arithmetic"

// Offer is what to play from the games that can be: not one that just broke down, unless nothing
// else is left, and BasicGame when a profile leaves this device with nothing at all.
func Offer(games []WeightedGame, broken map[string]bool, basicReady bool) []WeightedGame {
	well := func(in []WeightedGame) (out []WeightedGame) {
		for _, g := range in {
			if !broken[g.Key] {
				out = append(out, g)
			}
		}
		return out
	}
	var basic []WeightedGame
	if basicReady {
		basic = []WeightedGame{{Key: BasicGame, Weight: 1}}
	}
	for _, l := range [][]WeightedGame{well(games), well(basic), games} {
		if len(l) > 0 {
			return l
		}
	}
	return basic
}

// Played is what came up in a child's earning window, oldest first.
type Played struct {
	ChildID string   `json:"childId"`
	Ref     string   `json:"ref"` // the window
	Games   []string `json:"games"`
}

// Varied gives games that came up lately less weight: the profile's percentage off for each time,
// down to a tenth, until enough questions came without the game. Weights come back in hundredths.
func (p *EarningProfile) Varied(games []WeightedGame, played []string) []WeightedGame {
	out := slices.Clone(games)
	for i, g := range out {
		times, without := 0, 0
		for _, key := range slices.Backward(played) {
			if key == g.Key {
				times, without = times+1, 0
			} else if without++; without >= p.RepeatForgetAfter {
				break
			}
		}
		out[i].Weight *= max(100-p.RepeatPenaltyPct*times, 10)
	}
	return out
}

// Pick takes one game at random by weight, avoiding last when there is another.
func Pick(games []WeightedGame, last string) *WeightedGame {
	pool := slices.DeleteFunc(slices.Clone(games), func(g WeightedGame) bool { return g.Key == last })
	if len(pool) == 0 {
		pool = games
	}
	total := 0
	for _, g := range pool {
		total += max(g.Weight, 0)
	}
	if total == 0 {
		return nil
	}
	n := mrand.IntN(total)
	for i := range pool {
		if n -= max(pool[i].Weight, 0); n < 0 {
			return &pool[i]
		}
	}
	return nil
}

// Answer is one answered puzzle of an earning window.
type Answer struct {
	ID      string `json:"id"`
	ChildID string `json:"childId"`
	Ref     string `json:"ref"` // the window
	Passed  bool   `json:"passed"`
	Ms      int64  `json:"ms"`     // from when the game was ready
	Earned  int64  `json:"earned"` // seconds
}

// What counts as only clicking through, the same in every agent: this many answers in a row that
// took less than guessMs each on average, and at least this percentage of them wrong.
const (
	guessAnswers  = 10
	guessMs       = 5000
	guessWrongPct = 65
)

// ClickedThrough returns the last answers, oldest first, that a child only clicked through, or
// nil. Quick answers just before the ones that gave it away belong to them; slow ones don't.
func ClickedThrough(as []Answer) []Answer {
	guessed := func(as []Answer) bool {
		ms, wrong := int64(0), 0
		for _, a := range as {
			ms += a.Ms
			if !a.Passed {
				wrong++
			}
		}
		return ms < guessMs*int64(len(as)) && wrong*100 >= guessWrongPct*len(as)
	}
	from := len(as) - guessAnswers
	if from < 0 || !guessed(as[from:]) {
		return nil
	}
	for from > 0 && as[from-1].Ms < guessMs && guessed(as[from-1:]) {
		from--
	}
	for as[from].Ms >= guessMs {
		from++
	}
	return as[from:]
}

// --- Time without the server -------------------------------------------------------------------

// SilentClock counts how long the server has been out of reach so that changing the clock gains
// nothing. Persist it, tick it often, and reset it after every answer whose signature was checked.
type SilentClock struct {
	ContactAt int64 `json:"contactAt"` // server time of the last verified contact, epoch ms; 0 = never
	SilentMs  int64 `json:"silentMs"`
	LastWall  int64 `json:"lastWall"`
	LastUp    int64 `json:"lastUp"` // milliseconds since the computer started
}

const dayMs = 24 * 60 * 60 * 1000

// Contact starts the count again.
func (c *SilentClock) Contact(server, wall, up int64) { *c = SilentClock{server, 0, wall, up} }

// Tick adds the time since the last tick. Across a restart the wall clock is used, but a jump of
// more than a day is ignored.
func (c *SilentClock) Tick(wall, up int64) {
	if c.ContactAt != 0 {
		step := wall - c.LastWall
		if up >= c.LastUp && c.LastUp > 0 {
			step = up - c.LastUp
		} else if step < 0 || step > dayMs {
			step = 0
		}
		c.SilentMs += step
	}
	c.LastWall, c.LastUp = wall, up
}

// Expired reports that the server has been gone for longer than the parents allow.
func (c SilentClock) Expired(l Lockout) bool {
	return l.ExpireDays > 0 && c.ContactAt != 0 && c.SilentMs >= int64(l.ExpireDays)*dayMs
}
