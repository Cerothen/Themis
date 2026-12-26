package app

import (
	"strings"
	"testing"
)

// A policy with triggers reaches the device as a variant, and what the device says is met decides
// what the server counts with.
func TestPolicyWithTriggers(t *testing.T) {
	const v = "/api/v1"
	_, c := startWithAdmin(t)
	dc := enrolTablet(t, c)
	child := newChild(c, "Sam")
	dc.assign(c, child)
	c.do("POST", v+"/locks", obj{"kind": "child", "id": child}, 200, nil)
	policy := func(name, mode string, triggers any) string {
		p := obj{"name": name, "kind": "child", "settings": obj{"time.outside_windows": mode}, "items": []obj{}}
		if triggers != nil {
			p["triggers"] = triggers
		}
		return createdID(c, v+"/policies", p)
	}
	charging := obj{"kind": "charging"}
	kids, car := policy("Kids", "no_access", nil), policy("Car", "unlimited", obj{"op": "any", "items": []obj{{"kind": "bluetooth_seen", "name": "Car"}}})
	must := func(method, path string, body any, want int) string {
		t.Helper()
		got, out := c.code(method, path, body)
		if got != want {
			t.Fatalf("%s %s: %d, want %d: %s", method, path, got, want, out)
		}
		return out
	}
	link := func(want int, ids ...string) string {
		t.Helper()
		return must("PUT", v+"/children/"+child+"/policies", obj{"policyIds": ids}, want)
	}
	link(200, car, kids)

	var b struct {
		Triggers []struct{ PolicyID string }
		Children []struct {
			Settings map[string]any
			Variants []struct {
				Active []string
				Set    struct{ Settings map[string]any }
			}
		}
	}
	dc.do("GET", "/api/device/v1/bundle", nil, 200, &b)
	if len(b.Triggers) != 1 || b.Triggers[0].PolicyID != car || len(b.Children) != 1 || len(b.Children[0].Variants) != 1 {
		t.Fatalf("bundle: %+v", b)
	}
	one := b.Children[0]
	if one.Settings["time.outside_windows"] != "no_access" || one.Variants[0].Set.Settings["time.outside_windows"] != "unlimited" {
		t.Errorf("rules without and with it: %+v", one)
	}

	mode := func(want string, active any) {
		t.Helper()
		ask := obj{"deviceId": dc.id, "childId": child}
		if active != nil {
			ask["active"] = active
		}
		var out struct {
			Effective struct {
				Settings map[string]struct{ Value any }
			}
		}
		c.do("POST", v+"/preview", ask, 200, &out)
		if got := out.Effective.Settings["time.outside_windows"].Value; got != want {
			t.Errorf("%v: %v, want %s", active, got, want)
		}
	}
	mode("no_access", nil)
	mode("unlimited", []string{car})
	dc.do("PUT", "/api/device/v1/now", obj{"childId": child, "state": "unlimited", "activePolicies": []string{car}}, 204, nil)
	mode("unlimited", nil)
	mode("no_access", []string{})
	if live := string(c.raw("GET", v+"/live", "", nil, 200)); !strings.Contains(live, `"activePolicies":["`+car+`"]`) {
		t.Errorf("the dashboard doesn't know: %s", live)
	}
	dc.do("PUT", "/api/device/v1/now", obj{"childId": child, "state": "locked"}, 204, nil)
	mode("no_access", nil)

	// Only a few of them for one child, however they get there.
	ids := []string{car, policy("2", "unlimited", charging), policy("3", "unlimited", charging), policy("4", "unlimited", charging), kids}
	link(200, ids...)
	if body := link(422, append(ids, policy("5", "unlimited", charging))...); !strings.Contains(body, "triggers_linked") {
		t.Errorf("five linked: %s", body)
	}
	put := func(id string, change obj, want int) string {
		var p obj
		c.do("GET", v+"/policies/"+id, nil, 200, &p)
		for k, x := range change {
			p[k] = x
		}
		c.do("POST", v+"/locks", obj{"kind": "policy", "id": id}, 200, nil)
		return must("PUT", v+"/policies/"+id, p, want)
	}
	if body := put(kids, obj{"triggers": charging}, 422); !strings.Contains(body, "triggers_linked") {
		t.Errorf("a fifth by editing: %s", body)
	}
	put(car, obj{"triggers": obj{"kind": "wifi", "name": " Home "}}, 200)
	if body := put(car, obj{"triggers": nil}, 200); strings.Contains(body, `"triggers"`) {
		t.Errorf("always again: %s", body)
	}
	var list []obj
	c.do("GET", v+"/policies", nil, 200, &list)
	for _, p := range list {
		if p["isDefault"] == true {
			if body := put(p["id"].(string), obj{"triggers": charging}, 422); !strings.Contains(body, "triggers_default") {
				t.Errorf("default policy: %s", body)
			}
			break
		}
	}
}
