package policy

import "strings"

// Match is the answer to "what would happen to this app, domain, number or network?".
type Match struct {
	Allowed      bool    `json:"allowed"`
	Action       string  `json:"action"`
	LimitMinutes int     `json:"limitMinutes,omitempty"`
	Source       *Source `json:"source,omitempty"` // nil: no group matched, the unmatched setting decided
	Reason       string  `json:"reason"`
}

func first(rules []Rule, eq func(entry string) bool) (Rule, bool) {
	for _, r := range rules {
		for _, x := range r.Entries {
			if eq(x) {
				return r, true
			}
		}
	}
	return Rule{}, false
}

func fromRule(r Rule) Match {
	src := r.Source
	return Match{Allowed: r.Action != "deny", Action: r.Action, LimitMinutes: r.LimitMinutes, Source: &src,
		Reason: "matched " + src.BlockName + " in " + src.PolicyName}
}

func unmatched(e Effective, key string) Match {
	v, _ := e.Settings[key].Value.(string)
	src := e.Settings[key].Source
	allowed := v != "deny" && v != "block"
	return Match{Allowed: allowed, Action: v, Reason: "in no group: " + key + " = " + v + " (from " + src.PolicyName + ")"}
}

// MatchApp walks the software groups; the first group containing the package decides.
func (e Effective) MatchApp(pkg string) Match {
	if r, ok := first(e.Software, func(x string) bool { return x == pkg }); ok {
		return fromRule(r)
	}
	m := unmatched(e, "software.unmatched")
	m.Allowed = m.Action != "deny"
	return m
}

// DomainMatches reports whether entry covers name (the domain or a subdomain of it).
func DomainMatches(entry, name string) bool {
	entry = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(entry)), ".")
	name = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".")
	entry = strings.TrimPrefix(entry, "*.")
	return entry != "" && (name == entry || strings.HasSuffix(name, "."+entry))
}

// MatchDomain walks the domain groups; the first group covering the name decides.
func (e Effective) MatchDomain(name string) Match {
	if r, ok := first(e.Domains, func(x string) bool { return DomainMatches(x, name) }); ok {
		return fromRule(r)
	}
	return unmatched(e, "web.unmatched")
}

// Emergency numbers are always allowed, whatever the rules say.
var Emergency = map[string]bool{"911": true, "112": true, "999": true, "000": true, "110": true, "118": true, "119": true,
	"100": true, "101": true, "102": true, "108": true, "997": true, "998": true, "08": true, "061": true, "150": true,
	"155": true, "190": true, "193": true, "194": true}

// NormalizeNumber keeps digits and a leading plus.
func NormalizeNumber(n string) string {
	var b strings.Builder
	for i, c := range strings.TrimSpace(n) {
		if (c >= '0' && c <= '9') || (c == '+' && i == 0) {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// SameNumber compares numbers written with or without the country code (last 10 digits; exact when short).
func SameNumber(a, b string) bool {
	x := strings.TrimPrefix(NormalizeNumber(a), "+")
	y := strings.TrimPrefix(NormalizeNumber(b), "+")
	if x == "" || y == "" {
		return false
	}
	if len(x) < 7 || len(y) < 7 {
		return x == y
	}
	return last10(x) == last10(y) && (strings.HasSuffix(x, y) || strings.HasSuffix(y, x))
}

func last10(s string) string {
	if len(s) > 10 {
		return s[len(s)-10:]
	}
	return s
}

// MatchNumber walks the phone groups; emergency numbers are always allowed.
func (e Effective) MatchNumber(n string) Match {
	if Emergency[strings.TrimPrefix(NormalizeNumber(n), "+")] {
		return Match{Allowed: true, Action: "allow", Reason: "emergency number"}
	}
	if r, ok := first(e.Phones, func(x string) bool { return SameNumber(x, n) }); ok {
		return fromRule(r)
	}
	// Known numbers in no group are blocked only by "block all calls"; the
	// device also applies calling.restrict_* and calling.unknown_calls, which
	// need the direction and the contacts.
	v, _ := e.Settings["calling.all_calls"].Value.(string)
	return Match{Allowed: v == "none" || v == "", Action: v, Reason: "in no group: calling.all_calls = " + v}
}

// MatchWifi returns the decision for an SSID.
func (e Effective) MatchWifi(ssid string) Match {
	for _, w := range e.Wifi {
		if w.SSID == ssid {
			src := w.Source
			return Match{Allowed: w.Action != "block", Action: w.Action, Source: &src, Reason: "matched " + src.BlockName + " in " + src.PolicyName}
		}
	}
	return unmatched(e, "wifi.unmatched")
}
