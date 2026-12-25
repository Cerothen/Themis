package app

import (
	"net/http"
	"net/http/cookiejar"
	"slices"
	"strings"
	"testing"

	"github.com/Cerothen/themis/server/internal/policyspec"
)

// signInAs makes a person in the given groups and signs them in.
func signInAs(admin *client, name string, groups ...string) (*client, string) {
	id := createdID(admin, "/api/v1/users/builtin", obj{"username": name, "name": name, "email": "", "password": "correct horse", "isAdmin": false, "groups": groups})
	jar, _ := cookiejar.New(nil)
	c := &client{t: admin.t, base: admin.base, http: &http.Client{Transport: admin.http.Transport, Jar: jar}}
	c.do("POST", "/api/v1/auth/login", obj{"username": name, "password": "correct horse"}, 200, nil)
	return c, id
}

// A group's rules are about its own children and devices only: somebody who may do everything
// with one child and device can't touch another that they may only look at, or not see at all.
func TestGroupRulesStayWithTheirItems(t *testing.T) {
	_, admin, ids := household(t)
	child, device := ids("/children/"), ids("/devices/")
	kim, other := newChild(admin, "Kim"), enrolTablet(t, admin).id
	spec, _ := policyspec.Load()
	var all []obj
	for _, p := range spec.Permissions {
		all = append(all, obj{"permission": p.ID, "effect": "allow"})
	}
	group := func(name string, rules []obj, child, device string) string {
		return createdID(admin, "/api/v1/groups", obj{"name": name, "idpClaim": "", "rules": rules, "children": []obj{{"childId": child}}, "devices": []obj{{"deviceId": device}}})
	}
	full := group("Kim's", all, kim, other)
	look := group("Look at Sam's", []obj{{"permission": "children.view", "effect": "allow"}, {"permission": "devices.view", "effect": "allow"}}, child, device)
	stranger, _ := signInAs(admin, "stranger", full)
	aunt, _ := signInAs(admin, "aunt", full, look)

	about := func(r route) bool {
		return strings.HasPrefix(r.path, "/api/v1/children/{") || strings.HasPrefix(r.path, "/api/v1/devices/{") || strings.HasPrefix(r.path, "/api/v1/screenshots/{") || strings.HasPrefix(r.path, "/api/v1/transfers/{")
	}
	// What a look at a child or device allows.
	look1 := []string{"get-children", "usage-children", "reset-custom-game-state", // learning.edit is about the whole server
		"get-child-policies", "get-child-avatar", "get-child-time", "list-temp-windows",
		"get-device", "usage-device", "get-device-policies", "get-device-assignment", "get-device-status", "list-device-commands", "get-device-command",
		"list-device-apps", "get-device-wireguard", "get-device-software-groups", "list-required-software"}
	n := 0
	for _, r := range routes(t) {
		if !about(r) {
			continue
		}
		n++
		if code, body := stranger.try(r, ids); code != 404 {
			t.Errorf("stranger: %s %s (%s): %d %s", r.method, r.path, r.id, code, body)
		}
		if slices.Contains(look1, r.id) {
			if code, body := aunt.try(r, ids); code == 403 || code >= 500 {
				t.Errorf("aunt can't look: %s %s (%s): %d %s", r.method, r.path, r.id, code, body)
			}
		} else if code, body := aunt.try(r, ids); code != 403 && code != 404 && code != 422 {
			t.Errorf("aunt: %s %s (%s): %d %s", r.method, r.path, r.id, code, body)
		}
	}
	if n < 40 {
		t.Errorf("only %d routes tried", n)
	}

	var list []obj
	stranger.do("GET", "/api/v1/devices", nil, 200, &list)
	if len(list) != 1 || list[0]["id"] != other {
		t.Errorf("the stranger sees %v", list)
	}
	var live struct{ Children, Devices []obj }
	aunt.do("GET", "/api/v1/live", nil, 200, &live)
	if len(live.Children) != 2 || len(live.Devices) != 2 {
		t.Errorf("the aunt's dashboard: %v", live)
	}
	var me struct{ ItemPermissions map[string][]string }
	aunt.do("GET", "/api/v1/me", nil, 200, &me)
	if got := me.ItemPermissions[device]; !slices.Equal(got, []string{"devices.view"}) {
		t.Errorf("the aunt's permissions for the device: %v", got)
	}
	if got := me.ItemPermissions[kim]; !slices.Contains(got, "children.edit") || slices.Contains(got, "devices.view") {
		t.Errorf("the aunt's permissions for Kim: %v", got)
	}
	aunt.do("POST", "/api/v1/locks", obj{"kind": "child", "id": child}, 403, nil)
	aunt.do("POST", "/api/v1/locks", obj{"kind": "child", "id": kim}, 200, nil)

	// What somebody adds is linked to their groups, or they couldn't see it.
	made := newChild(stranger, "Lee")
	stranger.do("GET", "/api/v1/children/"+made, nil, 200, nil)
	mine := enrolTablet(t, stranger).id
	stranger.do("GET", "/api/v1/devices/"+mine+"/status", nil, 200, nil)
	var g struct{ Devices []obj }
	admin.do("GET", "/api/v1/groups/"+full, nil, 200, &g)
	if len(g.Devices) != 2 {
		t.Errorf("the group's devices: %v", g.Devices)
	}
}
