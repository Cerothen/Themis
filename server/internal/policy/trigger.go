package policy

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Trigger is a condition a device checks by itself: either a block that combines others (Op and
// Items) or one thing it notices (Kind, and which one by Name and Address).
type Trigger struct {
	Op      string    `json:"op,omitempty" enum:"all,any" doc:"A block: all or any of items"`
	Items   []Trigger `json:"items,omitempty" maxItems:"20"`
	Kind    string    `json:"kind,omitempty" enum:"bluetooth_connected,bluetooth_seen,wifi,wifi_seen,charging,no_internet" doc:"One thing the device notices"`
	Name    string    `json:"name,omitempty" maxLength:"64" doc:"Name of the Bluetooth device or Wi-Fi network"`
	Address string    `json:"address,omitempty" maxLength:"17" doc:"Bluetooth address, or that of the Wi-Fi network's router, as 00:11:22:AA:BB:CC. It decides wherever the system tells it"`
}

// Leaves are the single triggers in it.
func (t *Trigger) Leaves() []Trigger {
	if t.Op == "" {
		return []Trigger{*t}
	}
	var out []Trigger
	for i := range t.Items {
		out = append(out, t.Items[i].Leaves()...)
	}
	return out
}

// Limits of what a person can build. Every policy with triggers doubles the rule sets a device is
// sent, so a chain holds only a few.
const (
	MaxTriggerDepth = 5
	MaxTriggers     = 40
	// MaxTriggeredChild and MaxTriggeredDevice are how many of the policies linked to one child,
	// and to one device, can have triggers.
	MaxTriggeredChild  = 4
	MaxTriggeredDevice = 2
)

// CheckTrigger puts t into its plain form and reports what is wrong, by JSON path below path.
func CheckTrigger(t *Trigger, path string, problem func(code, path string)) {
	count := 0
	var walk func(t *Trigger, path string, depth int)
	walk = func(t *Trigger, path string, depth int) {
		if t.Op != "" {
			t.Kind, t.Name, t.Address = "", "", ""
			if len(t.Items) == 0 {
				problem("trigger_empty", path)
			}
			if depth > MaxTriggerDepth {
				problem("trigger_deep", path)
				return
			}
			for i := range t.Items {
				walk(&t.Items[i], fmt.Sprintf("%s.items[%d]", path, i), depth+1)
			}
			return
		}
		t.Items = nil
		if count++; count == MaxTriggers+1 {
			problem("trigger_many", path)
		}
		t.Name = strings.TrimSpace(t.Name)
		t.Address = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(t.Address), "-", ":"))
		switch t.Kind {
		case "charging", "no_internet":
			t.Name, t.Address = "", ""
		case "wifi", "wifi_seen":
			if t.Name == "" {
				problem("required", path+".name")
			}
		case "bluetooth_connected", "bluetooth_seen":
			if t.Name == "" && t.Address == "" {
				problem("required", path+".name")
			}
		default:
			problem("required", path+".kind")
		}
		if t.Address != "" && !isMAC(t.Address) {
			problem("mac", path+".address")
		}
	}
	walk(t, path, 1)
}

func isMAC(s string) bool {
	if len(s) != 17 {
		return false
	}
	for i, c := range []byte(s) {
		if i%3 == 2 {
			if c != ':' {
				return false
			}
		} else if !strings.ContainsRune("0123456789ABCDEF", rune(c)) {
			return false
		}
	}
	return true
}

// BundleTrigger is a policy that applies only while its triggers are met, for the device to check.
type BundleTrigger struct {
	PolicyID string  `json:"policyId"`
	Name     string  `json:"name"`
	When     Trigger `json:"when"`
}

// Variant is what changes in a BundleChild while exactly these policies with triggers apply. Set
// holds whole fields. Without a matching variant the plain rules hold, which have none of them.
type Variant struct {
	Active []string                   `json:"active"` // policy ids, sorted
	Set    map[string]json.RawMessage `json:"set"`
}

// triggered lists the policies with triggers in the chain of in, in order, as many as may be linked.
func triggered(in Input) []string {
	var out []string
	take := func(ids []string, most int) {
		for _, id := range ids {
			if in.Policies[id].Triggers != nil && most > 0 && !slices.Contains(out, id) {
				out, most = append(out, id), most-1
			}
		}
	}
	if in.Child != nil {
		take(in.Child.Policies, MaxTriggeredChild)
	}
	take(in.Device.Policies, MaxTriggeredDevice)
	return out
}

// variants builds the rules for every mix of the policies with triggers in the chain. plain are the
// rules without any of them; build makes the others.
func variants(in Input, plain BundleChild, build func(Input) (BundleChild, error)) ([]Variant, []BundleChild, error) {
	ids := triggered(in)
	if len(ids) == 0 {
		return nil, nil, nil
	}
	base, err := fields(plain)
	if err != nil {
		return nil, nil, err
	}
	var out []Variant
	var full []BundleChild
	for mask := 1; mask < 1<<len(ids); mask++ {
		v, active := Variant{Set: map[string]json.RawMessage{}}, map[string]bool{}
		for i, id := range ids {
			if mask&(1<<i) != 0 {
				v.Active, active[id] = append(v.Active, id), true
			}
		}
		slices.Sort(v.Active)
		x := in
		x.Active = active
		c, err := build(x)
		if err != nil {
			return nil, nil, err
		}
		f, err := fields(c)
		if err != nil {
			return nil, nil, err
		}
		for k, b := range f {
			if string(b) != string(base[k]) {
				v.Set[k] = b
			}
		}
		out, full = append(out, v), append(full, c)
	}
	return out, full, nil
}

func fields(c BundleChild) (map[string]json.RawMessage, error) {
	b, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	var m map[string]json.RawMessage
	return m, json.Unmarshal(b, &m)
}

// bundleTriggers lists the conditions of every policy the variants name.
func bundleTriggers(ps map[string]Policy, all ...[]Variant) []BundleTrigger {
	seen := map[string]bool{}
	for _, vs := range all {
		for _, v := range vs {
			for _, id := range v.Active {
				seen[id] = true
			}
		}
	}
	out := []BundleTrigger{}
	for _, id := range slices.Sorted(maps.Keys(seen)) {
		out = append(out, BundleTrigger{PolicyID: id, Name: ps[id].Name, When: *ps[id].Triggers})
	}
	return out
}
