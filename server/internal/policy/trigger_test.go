package policy

import (
	"slices"
	"testing"

	"github.com/Cerothen/themis/server/internal/capabilities"
)

func video(minutes int) []Item {
	return []Item{{Kind: KindSoftware, Ref: "video", Action: "limit", LimitMinutes: minutes}}
}

// A policy with triggers keeps its place: above the normal one it decides, below it doesn't.
func TestTriggeredKeepsItsPlace(t *testing.T) {
	for _, c := range []struct {
		order  []string
		active bool
		want   int
	}{
		{[]string{"car", "pc"}, false, 30}, {[]string{"car", "pc"}, true, 45},
		{[]string{"pc", "car"}, false, 30}, {[]string{"pc", "car"}, true, 30},
	} {
		i := in(&Policy{ID: "pc", Name: "Kids", Items: video(30)}, nil)
		i.Policies["car"] = Policy{ID: "car", Name: "Car", Kind: "child", Items: video(45), Triggers: &Trigger{Kind: "charging"}}
		i.Child.Policies, i.Active = c.order, map[string]bool{"car": c.active}
		e := resolve(t, i)
		if e.Software[0].LimitMinutes != c.want {
			t.Errorf("%v active=%v: limit %d, want %d", c.order, c.active, e.Software[0].LimitMinutes, c.want)
		}
		if waits := len(e.Waiting) == 1; waits == c.active {
			t.Errorf("%v active=%v: waiting %+v", c.order, c.active, e.Waiting)
		}
	}
}

func TestVariants(t *testing.T) {
	i := in(&Policy{ID: "pc", Name: "Kids", Items: video(30)}, nil)
	i.Child.Policies = nil
	for _, id := range []string{"t5", "t4", "t3", "t2", "t1"} { // one more than can be linked
		i.Policies[id] = Policy{ID: id, Name: id, Kind: "child", Triggers: &Trigger{Kind: "charging"}, Items: video(45)}
		i.Child.Policies = append(i.Child.Policies, id)
	}
	i.Child.Policies = append(i.Child.Policies, "pc")
	b, err := BuildBundle(spec, capabilities.Get(), BundleInput{Base: i, LoginMode: "ask", Caps: DeviceCaps{OS: "android"}, Children: []BundleChildInput{{Child: *i.Child}}})
	if err != nil {
		t.Fatal(err)
	}
	c := b.Children[0]
	if len(c.Variants) != 1<<MaxTriggeredChild-1 || len(b.Triggers) != MaxTriggeredChild || b.NoChild.Variants != nil {
		t.Fatalf("%d variants, %d triggers", len(c.Variants), len(b.Triggers))
	}
	for _, v := range c.Variants {
		if !slices.IsSorted(v.Active) || len(v.Set) == 0 || v.Set["segments"] != nil || v.Set["id"] != nil {
			t.Errorf("variant %v sets more than it changes", v.Active)
		}
	}
}

func TestCheckTrigger(t *testing.T) {
	deep := Trigger{Kind: "charging"}
	for range MaxTriggerDepth + 1 {
		deep = Trigger{Op: "all", Items: []Trigger{deep}}
	}
	for name, c := range map[string]struct {
		t    Trigger
		want []string
	}{
		"good":       {Trigger{Op: "any", Items: []Trigger{{Kind: "wifi", Name: "Home"}, {Kind: "no_internet"}}}, nil},
		"empty":      {Trigger{Op: "all"}, []string{"trigger_empty triggers"}},
		"inner":      {Trigger{Op: "all", Items: []Trigger{{Op: "any"}}}, []string{"trigger_empty triggers.items[0]"}},
		"no kind":    {Trigger{}, []string{"required triggers.kind"}},
		"no device":  {Trigger{Kind: "bluetooth_seen"}, []string{"required triggers.name"}},
		"wifi name":  {Trigger{Kind: "wifi", Address: "00:11:22:33:44:55"}, []string{"required triggers.name"}},
		"seen name":  {Trigger{Kind: "wifi_seen", Address: "00:11:22:33:44:55"}, []string{"required triggers.name"}},
		"no address": {Trigger{Kind: "bluetooth_seen", Address: "00:11:22"}, []string{"mac triggers.address"}},
		"deep":       {deep, []string{"trigger_deep triggers.items[0].items[0].items[0].items[0].items[0]"}},
	} {
		var got []string
		CheckTrigger(&c.t, "triggers", func(code, path string) { got = append(got, code+" "+path) })
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
	x := Trigger{Kind: "bluetooth_seen", Address: " aa-bb-cc-00-11-22 "}
	CheckTrigger(&x, "", func(code, path string) { t.Error(code, path) })
	if x.Address != "AA:BB:CC:00:11:22" {
		t.Errorf("address %q", x.Address)
	}
}

// The most that can be linked, for three children: this is what a device's fetch costs the server.
func BenchmarkVariants(b *testing.B) {
	i := in(&Policy{ID: "pc", Name: "Kids", Items: append(video(30), Item{Kind: KindSchedule, Ref: "low"})}, nil)
	i.Child.Policies = []string{"t1", "t2", "t3", "t4", "pc"}
	i.Device.Policies = []string{"d1", "d2"}
	for _, id := range []string{"t1", "t2", "t3", "t4"} {
		i.Policies[id] = Policy{ID: id, Kind: "child", Triggers: &Trigger{Kind: "charging"}, Items: append(video(45), Item{Kind: KindSchedule, Ref: "high"})}
	}
	for _, id := range i.Device.Policies {
		i.Policies[id] = Policy{ID: id, Kind: "device", OS: "android", Triggers: &Trigger{Kind: "charging"}}
	}
	k := BundleChildInput{Child: *i.Child}
	for range b.N {
		if _, err := BuildBundle(spec, capabilities.Get(), BundleInput{Base: i, LoginMode: "ask", Caps: DeviceCaps{OS: "android"}, Children: []BundleChildInput{k, k, k}}); err != nil {
			b.Fatal(err)
		}
	}
}
