package games

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// What a game can ask for beyond a browser page. Camera, Microphone and Location open the matching
// web API; Internet lets the game reach the hosts it names; the rest are calls to the host.
const (
	Speak      = "speak"
	Listen     = "listen"
	Vibrate    = "vibrate"
	KeepAwake  = "keepAwake"
	Brightness = "brightness"
	Flashlight = "flashlight"
	Camera     = "camera"
	Microphone = "microphone"
	Location   = "location"
	Internet   = "internet"
)

// harmless permissions work as soon as a game asks; a parent can still turn them off. The others
// wait for a parent.
var harmless = []string{Speak, Vibrate, KeepAwake}

var known = append(slices.Clone(harmless), Listen, Brightness, Flashlight, Camera, Microphone, Location, Internet)

// Permission is one thing a game asks for.
type Permission struct {
	Name   string   `json:"name" enum:"speak,listen,vibrate,keepAwake,brightness,flashlight,camera,microphone,location,internet"`
	Reason string   `json:"reason,omitempty" required:"false" doc:"Why, in the author's words"`
	Hosts  []string `json:"hosts,omitempty" required:"false" doc:"internet: the only hosts the game can reach, by https and wss"`
}

// hostRe is a host name, or *. and a name of at least two labels. No ports, no addresses.
var hostRe = regexp.MustCompile(`^(\*\.)?([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$`)

// permissions reads the 3.0 list: names, or objects with a reason and hosts.
func (r raw) permissions() []Permission {
	out := []Permission{}
	for _, b := range optional(r, "permissions", []json.RawMessage{}) {
		var p Permission
		if json.Unmarshal(b, &p.Name) != nil && json.Unmarshal(b, &p) != nil {
			r.note("permissions: %s is neither a name nor an object", cut(string(b), 60))
			continue
		}
		if !slices.Contains(known, p.Name) {
			r.note("permissions: %q is not something this server knows", p.Name)
			continue
		}
		if slices.ContainsFunc(out, func(o Permission) bool { return o.Name == p.Name }) {
			continue
		}
		p.Reason = cut(strings.TrimSpace(p.Reason), 200)
		hosts := p.Hosts
		p.Hosts = nil
		if p.Name == Internet {
			for _, h := range hosts {
				h = strings.ToLower(strings.TrimSpace(h))
				if len(h) > 253 || !hostRe.MatchString(h) {
					r.note("permissions: %q is not a host name", h)
				} else if !slices.Contains(p.Hosts, h) && len(p.Hosts) < 20 {
					p.Hosts = append(p.Hosts, h)
				}
			}
			if len(p.Hosts) == 0 {
				r.note("permissions: internet needs the hosts the game talks to")
				continue
			}
		}
		out = append(out, p)
	}
	return out
}

// oldPermissions keeps what 1.x and 2.x games could always do: read aloud, unless they said no, and vibrate.
func oldPermissions(ttsPolicy string) []Permission {
	if ttsPolicy == "DISABLED" || ttsPolicy == "DISABLED_READING_TEST" {
		return []Permission{{Name: Vibrate}}
	}
	return []Permission{{Name: Speak}, {Name: Vibrate}}
}

// Allowed is what a parent decided for a game: a permission name, or "internet:" and a host.
// What isn't in it was never decided.
type Allowed map[string]bool

func (a Allowed) get(key, name string) (allowed, decided bool) {
	if v, ok := a[key]; ok {
		return v, true
	}
	return slices.Contains(harmless, name), slices.Contains(harmless, name)
}

// Granted lists the permissions in force and the hosts a game may reach.
func (m *Manifest) Granted(a Allowed) (names, hosts []string) {
	names, hosts = []string{}, []string{}
	for _, p := range m.Permissions {
		if p.Name != Internet {
			if ok, _ := a.get(p.Name, p.Name); ok {
				names = append(names, p.Name)
			}
			continue
		}
		for _, h := range p.Hosts {
			if ok, _ := a.get(Internet+":"+h, Internet); ok {
				hosts = append(hosts, h)
			}
		}
		if len(hosts) > 0 {
			names = append(names, Internet)
		}
	}
	return names, hosts
}

// Undecided lists what waits for a parent.
func (m *Manifest) Undecided(a Allowed) []string {
	out := []string{}
	for _, p := range m.Permissions {
		keys := []string{p.Name}
		if p.Name == Internet {
			keys = nil
			for _, h := range p.Hosts {
				keys = append(keys, Internet+":"+h)
			}
		}
		for _, k := range keys {
			if _, ok := a.get(k, p.Name); !ok {
				out = append(out, k)
			}
		}
	}
	return out
}
