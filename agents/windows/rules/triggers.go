package rules

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"
)

// Policies that apply only while something is met, such as being connected to the home network. The
// server sends the rules for every mix of them (Variant); the device finds out which mix holds. How
// it works: docs/spec/rules-and-time.md, "Triggers". shared/fixtures/triggers.json tests all agents.

// The kinds of triggers.
const (
	BluetoothConnected = "bluetooth_connected"
	BluetoothSeen      = "bluetooth_seen"
	OnWifi             = "wifi"
	WifiSeen           = "wifi_seen"
	Charging           = "charging"
	NoInternet         = "no_internet"
)

// Kinds are all of them.
var Kinds = []string{BluetoothConnected, BluetoothSeen, OnWifi, WifiSeen, Charging, NoInternet}

// Trigger is a block (Op all or any of Items) or one thing to notice (Kind, and which by Name and
// Address).
type Trigger struct {
	Op      string    `json:"op,omitempty"`
	Items   []Trigger `json:"items,omitempty"`
	Kind    string    `json:"kind,omitempty"`
	Name    string    `json:"name,omitempty"`
	Address string    `json:"address,omitempty"`
}

// Nearby is a Bluetooth device or a Wi-Fi network with its router; empty is what the system doesn't tell.
type Nearby struct {
	Name      string `json:"name"`
	Address   string `json:"address"`
	Paired    bool   `json:"paired"`
	Connected bool   `json:"connected"`
}

// Surroundings are what the device notices at one moment.
type Surroundings struct {
	Connected []Nearby `json:"connected"`
	Seen      []Nearby `json:"seen"`
	Wifi      *Nearby  `json:"wifi"`
	Networks  []Nearby `json:"networks"` // the Wi-Fi networks in range, one entry for each router
	Charging  bool     `json:"charging"`
	Offline   bool     `json:"offline"`

	allSeen, allNetworks bool // stand for searches that would find everything
}

// Met reports whether what was noticed is enough. What isn't known isn't met.
func (t *Trigger) Met(s Surroundings) bool {
	met := func(x Trigger) bool { return x.Met(s) }
	switch {
	case t.Op == "all":
		return len(t.Items) > 0 && !slices.ContainsFunc(t.Items, func(x Trigger) bool { return !x.Met(s) })
	case t.Op != "":
		return slices.ContainsFunc(t.Items, met)
	}
	switch t.Kind {
	case BluetoothConnected:
		return slices.ContainsFunc(s.Connected, t.Fits)
	case BluetoothSeen:
		return s.allSeen || slices.ContainsFunc(s.Seen, t.Fits) || slices.ContainsFunc(s.Connected, t.Fits)
	case OnWifi:
		return s.Wifi != nil && t.isNetwork(*s.Wifi)
	case WifiSeen:
		return s.allNetworks || slices.ContainsFunc(s.Networks, t.isNetwork) || s.Wifi != nil && t.isNetwork(*s.Wifi)
	case Charging:
		return s.Charging
	case NoInternet:
		return s.Offline
	}
	return false
}

// isNetwork reports whether it means this Wi-Fi. The name has to fit, and the router too where both
// sides have one.
func (t *Trigger) isNetwork(n Nearby) bool {
	return n.Name == t.Name && (t.Address == "" || n.Address == "" || strings.EqualFold(n.Address, t.Address))
}

// NeedsSearch reports whether searches of these kinds (BluetoothSeen, WifiSeen) could change the answer.
func (t *Trigger) NeedsSearch(s Surroundings, kinds ...string) bool {
	all := s
	all.allSeen, all.allNetworks = slices.Contains(kinds, BluetoothSeen), slices.Contains(kinds, WifiSeen)
	return !t.Met(s) && t.Met(all)
}

// Leaves are the single triggers of a kind in it.
func (t *Trigger) Leaves(kind string) (out []Trigger) {
	if t.Op == "" && t.Kind == kind {
		return []Trigger{*t}
	}
	for i := range t.Items {
		out = append(out, t.Items[i].Leaves(kind)...)
	}
	return out
}

// MetLeaves are the single triggers in it that are met.
func (t *Trigger) MetLeaves(s Surroundings) (out []Trigger) {
	if t.Op == "" && t.Met(s) {
		return []Trigger{*t}
	}
	for i := range t.Items {
		out = append(out, t.Items[i].MetLeaves(s)...)
	}
	return out
}

// Fits reports whether it means this device. The address decides where both sides have one,
// because a name can be copied.
func (t *Trigger) Fits(d Nearby) bool {
	if t.Address != "" && d.Address != "" {
		return strings.EqualFold(t.Address, d.Address)
	}
	name := strings.TrimSpace(t.Name)
	return name != "" && strings.EqualFold(name, strings.TrimSpace(d.Name))
}

// PolicyTrigger is a policy that applies only at times.
type PolicyTrigger struct {
	PolicyID string  `json:"policyId"`
	Name     string  `json:"name"`
	When     Trigger `json:"when"`
}

// Variant holds the fields of a Child that are different while exactly these policies apply.
type Variant struct {
	Active []string                   `json:"active"` // sorted
	Set    map[string]json.RawMessage `json:"set"`
}

// Triggered are the policies with triggers that matter for these rules, sorted.
func (c *Child) Triggered() (out []string) {
	for _, v := range c.Variants {
		out = append(out, v.Active...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// During are these rules while the policies active apply.
func (c Child) During(active []string) Child {
	own, now := c.Triggered(), []string{}
	for _, id := range active {
		if slices.Contains(own, id) {
			now = append(now, id)
		}
	}
	slices.Sort(now)
	i := slices.IndexFunc(c.Variants, func(v Variant) bool { return slices.Equal(v.Active, now) })
	if i < 0 {
		return c
	}
	fields := map[string]json.RawMessage{}
	plain, err := json.Marshal(c)
	if err == nil {
		err = json.Unmarshal(plain, &fields)
	}
	maps.Copy(fields, c.Variants[i].Set)
	var out Child
	if err == nil {
		plain, err = json.Marshal(fields)
	}
	if err != nil || json.Unmarshal(plain, &out) != nil {
		return c
	}
	return out
}

// During is the bundle while the policies active apply; itself without any.
func (b *Bundle) During(active []string) *Bundle {
	if len(active) == 0 || len(b.Triggers) == 0 {
		return b
	}
	out := *b
	out.NoChild = b.NoChild.During(active)
	out.Children = make([]Child, len(b.Children))
	for i, c := range b.Children {
		out.Children[i] = c.During(active)
	}
	return &out
}

// How often to look. No internet counts only once it lasts: every device is without it for a moment
// when it wakes up.
const (
	LookEvery    = 3 * time.Minute
	OfflineAfter = 15 * time.Second

	misses     = 7
	slowMisses = 2
	slowRetry  = 30 * time.Second
	fastRetry  = 15 * time.Second
	early      = time.Second
)

type miss struct {
	n    int
	next time.Duration
}

// TriggerClock says when to look, and which policies apply. One applies from the first hit on. It
// ends after 7 misses in a row, which come faster than the usual checks. Times are those of a clock
// that never jumps. The zero value has not looked yet.
type TriggerClock struct {
	Active []string // sorted
	missed map[string]miss
	at     time.Duration
	looked bool
}

// Next is when to look again; 0 before the first time.
func (c TriggerClock) Next() time.Duration {
	if !c.looked {
		return 0
	}
	next := c.at + LookEvery
	for _, m := range c.missed {
		next = min(next, m.next)
	}
	return next
}

// Looked is the clock after a look at the policies known, of which met are met. Those no longer
// known are forgotten.
func (c TriggerClock) Looked(now time.Duration, known, met []string) TriggerClock {
	out := TriggerClock{Active: []string{}, missed: map[string]miss{}, at: now, looked: true}
	for _, id := range known {
		switch {
		case slices.Contains(met, id):
		case !slices.Contains(c.Active, id):
			continue
		default:
			m, before := c.missed[id]
			// A look in between, such as for a blocked app, doesn't bring the end closer.
			if !before || now >= m.next-early {
				m.n++
				if m.next = now + fastRetry; m.n <= slowMisses {
					m.next = now + slowRetry
				}
			}
			if m.n >= misses {
				continue
			}
			out.missed[id] = m
		}
		out.Active = append(out.Active, id)
	}
	slices.Sort(out.Active)
	return out
}
