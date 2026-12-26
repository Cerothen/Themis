package policy

import (
	"fmt"
	"slices"
	"sort"

	"github.com/Cerothen/themis/server/internal/policyspec"
)

// Source names the policy (and building block) a value came from.
type Source struct {
	PolicyID   string `json:"policyId"`
	PolicyName string `json:"policyName"`
	BlockID    string `json:"blockId,omitempty"`
	BlockName  string `json:"blockName,omitempty"`
}

// Value is one resolved setting.
type Value struct {
	Value  any    `json:"value"`
	Source Source `json:"source"`
}

// Rule is one group in a first-match list, in chain order.
type Rule struct {
	Action       string   `json:"action"` // software: schedule, allow (at any time), deny or limit; others: allow or deny
	LimitMinutes int      `json:"limitMinutes,omitempty"`
	Entries      []string `json:"entries"`
	Lists        []string `json:"lists,omitempty"` // hashes of list files with more entries
	Source       Source   `json:"source"`
}

// HardwareDecision is the resolved state of one hardware feature.
type HardwareDecision struct {
	Action string  `json:"action"` // allow or block
	Source *Source `json:"source,omitempty"`
}

// WifiDecision is the resolved state of one network.
type WifiDecision struct {
	WifiNetwork
	Source Source `json:"source"`
}

// PlaceRule is a place alert in priority order.
type PlaceRule struct {
	Place  Place  `json:"place"`
	Action string `json:"action"`
	Source Source `json:"source"`
}

// Effective is the resolved policy of one child (or nobody) on one device.
type Effective struct {
	NoChild  bool                        `json:"noChild"`
	Chain    []Source                    `json:"chain"`
	Waiting  []Source                    `json:"waiting,omitempty"` // linked, but their triggers aren't met
	Settings map[string]Value            `json:"settings"`
	Software []Rule                      `json:"software"`
	Domains  []Rule                      `json:"domains"`
	Phones   []Rule                      `json:"phones"`
	Hardware map[string]HardwareDecision `json:"hardware"`
	Wifi     []WifiDecision              `json:"wifi"`
	Places   []PlaceRule                 `json:"places"`
	Segments []Segment                   `json:"segments"`
	Earnings map[string]EarningProfile   `json:"earnings"`
	Arcade   []ArcadeGame                `json:"arcade"`
}

// Resolve flattens the chain: the child's policies top to bottom, then the
// device's, then the device OS default. Without a child only the device
// policies and the default apply.
func Resolve(spec policyspec.Spec, in Input) (Effective, error) {
	os := in.Device.OS
	var chain []Policy
	var waiting []Source
	add := func(ids []string, kind string) error {
		for _, id := range ids {
			p, ok := in.Policies[id]
			if !ok {
				return fmt.Errorf("policy %s not found", id)
			}
			if p.Kind != kind || p.IsDefault || (kind == "device" && p.OS != os) {
				return fmt.Errorf("policy %s cannot be linked here", id)
			}
			if p.Triggers != nil && !in.Active[p.ID] {
				waiting = append(waiting, Source{PolicyID: p.ID, PolicyName: p.Name})
				continue
			}
			chain = append(chain, p)
		}
		return nil
	}
	if in.Child != nil {
		if err := add(in.Child.Policies, "child"); err != nil {
			return Effective{}, err
		}
	}
	if err := add(in.Device.Policies, "device"); err != nil {
		return Effective{}, err
	}
	def, ok := findDefault(in.Policies, os)
	if !ok {
		return Effective{}, fmt.Errorf("no default policy for %s", os)
	}
	chain = append(chain, def)

	e := Effective{NoChild: in.Child == nil, Waiting: waiting, Settings: map[string]Value{}, Hardware: map[string]HardwareDecision{}, Earnings: map[string]EarningProfile{}}
	for _, p := range chain {
		e.Chain = append(e.Chain, Source{PolicyID: p.ID, PolicyName: p.Name})
	}

	// Scalars: the first policy that sets a key wins; the default sets all.
	for _, s := range spec.Settings {
		if !slices.Contains(s.OS, os) {
			continue
		}
		for _, p := range chain {
			if v, ok := p.Settings[s.Key]; ok && s.In(p.Kind) {
				e.Settings[s.Key] = Value{Value: v, Source: Source{PolicyID: p.ID, PolicyName: p.Name}}
				break
			}
		}
		if _, ok := e.Settings[s.Key]; !ok {
			return Effective{}, fmt.Errorf("setting %s has no value for %s", s.Key, os)
		}
	}

	lib := in.Library
	var hwGroups []HardwareGroup
	var hwSources []Source
	type wifiFrom struct {
		g   WifiGroup
		src Source
	}
	var wifi []wifiFrom
	var schedules []layerSchedule
	for _, p := range chain {
		for _, it := range p.Items {
			src := Source{PolicyID: p.ID, PolicyName: p.Name, BlockID: it.Ref}
			switch it.Kind {
			case KindSoftware:
				g, ok := lib.Software[it.Ref]
				if !ok || g.OS != os {
					continue // other OS: child policies hold every OS
				}
				src.BlockName = g.Name
				e.Software = append(e.Software, Rule{Action: it.Action, LimitMinutes: it.LimitMinutes, Entries: g.Packages, Source: src})
			case KindDomain:
				if g, ok := lib.Domains[it.Ref]; ok {
					src.BlockName = g.Name
					e.Domains = append(e.Domains, Rule{Action: it.Action, Entries: g.Domains, Lists: g.Lists, Source: src})
				}
			case KindPhone:
				if g, ok := lib.Phones[it.Ref]; ok {
					src.BlockName = g.Name
					e.Phones = append(e.Phones, Rule{Action: it.Action, Entries: g.Numbers, Source: src})
				}
			case KindHardware:
				if g, ok := lib.Hardware[it.Ref]; ok && g.OS == os {
					src.BlockName = g.Name
					hwGroups, hwSources = append(hwGroups, g), append(hwSources, src)
				}
			case KindWifi:
				if g, ok := lib.Wifi[it.Ref]; ok {
					src.BlockName = g.Name
					wifi = append(wifi, wifiFrom{g, src})
				}
			case KindPlace:
				if pl, ok := lib.Places[it.Ref]; ok {
					src.BlockName = pl.Name
					e.Places = append(e.Places, PlaceRule{Place: pl, Action: it.Action, Source: src})
				}
			case KindSchedule:
				if s, ok := lib.Schedules[it.Ref]; ok {
					src.BlockName = s.Name
					schedules = append(schedules, layerSchedule{s, src})
				}
			}
		}
	}

	// Hardware: the first group naming a feature decides it.
	unmatchedHW, _ := e.Settings["hardware.unmatched"].Value.(string)
	for i, g := range hwGroups {
		for _, f := range g.Features {
			if _, done := e.Hardware[f.ID]; !done {
				src := hwSources[i]
				e.Hardware[f.ID] = HardwareDecision{Action: f.Action, Source: &src}
			}
		}
	}
	if unmatchedHW == "" {
		unmatchedHW = "allow"
	}
	e.Hardware["*"] = HardwareDecision{Action: unmatchedHW}

	// Wi-Fi: the first group naming an SSID decides it.
	seen := map[string]bool{}
	for _, w := range wifi {
		for _, n := range w.g.Networks {
			if !seen[n.SSID] {
				seen[n.SSID] = true
				if n.Action != "add" {
					n.Password = ""
				}
				e.Wifi = append(e.Wifi, WifiDecision{WifiNetwork: n, Source: w.src})
			}
		}
	}

	segs, earningIDs, err := buildSegments(in, e.Settings, schedules)
	if err != nil {
		return Effective{}, err
	}
	e.Segments = segs
	for _, id := range earningIDs {
		if p, ok := earningProfile(lib, id); ok {
			e.Earnings[id] = p
		}
	}
	if in.Child != nil {
		if on, _ := e.Settings["games.arcade"].Value.(bool); on {
			e.Arcade = arcade(lib, in.Child.Arcade)
		}
	}
	return e, nil
}

func findDefault(ps map[string]Policy, os string) (Policy, bool) {
	ids := make([]string, 0, len(ps))
	for id := range ps {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if p := ps[id]; p.IsDefault && p.OS == os {
			return p, true
		}
	}
	return Policy{}, false
}
