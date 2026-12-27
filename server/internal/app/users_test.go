package app

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// User accounts of a device: reported at check-in, linked to a child and an app list, and with
// the app in another account enrolled below its device.
func TestDeviceUsers(t *testing.T) {
	s, c := startWithAdmin(t)
	sam, ana := newChild(c, "Sam"), newChild(c, "Ana")
	apps := createdID(c, "/api/v1/software-groups", obj{"name": "School", "os": "android", "packages": []obj{{"packageName": "org.school"}}})
	main := obj{"key": "0", "name": "Main", "kind": "main", "managed": true}
	second := obj{"key": "10", "name": "Sam", "kind": "user", "managed": true}
	d := enrolTablet(t, c, "users", []obj{main})

	// The app in the new account enrols with a ticket its device asked for, before it is reported.
	var ticket obj
	d.do("POST", "/api/device/v1/users/ticket", nil, 200, &ticket)
	u := enrolWith(t, c, ticket["token"], obj{"userKey": "10", "userName": "Sam"})
	u.do("POST", "/api/device/v1/users/ticket", nil, 403, nil)
	var dev obj
	c.do("GET", "/api/v1/devices/"+u.id, nil, 200, &dev)
	if dev["name"] != "Tablet · Sam" || dev["parentId"] != d.id {
		t.Fatalf("the account's device: %v", dev)
	}
	report := func(users ...obj) {
		t.Helper()
		d.do("POST", "/api/device/v1/checkin", obj{"controlTier": "device_owner", "users": users}, 200, nil)
	}
	report(main)
	report(main, second)

	c.do("POST", "/api/v1/locks", obj{"kind": "device", "id": d.id}, 200, nil)
	assignment := obj{"loginMode": "default_child", "defaultChildId": ana, "childIds": []string{}, "users": []obj{{"key": "0", "softwareGroupId": nil}, {"key": "10", "childId": sam, "softwareGroupId": apps}}}
	var got obj
	c.do("PUT", "/api/v1/devices/"+d.id+"/assignment", assignment, 200, &got)
	users := got["users"].([]any)
	if len(users) != 2 || users[0].(obj)["key"] != "0" || users[1].(obj)["childId"] != sam || users[1].(obj)["deviceId"] != u.id || len(got["childIds"].([]any)) != 2 {
		t.Fatalf("assignment: %v", got)
	}

	bundle := func(x *tablet) obj {
		t.Helper()
		var b obj
		x.do("GET", "/api/device/v1/bundle", nil, 200, &b)
		return b["device"].(obj)
	}
	if b := bundle(d); b["defaultChildId"] != ana || b["onlyApps"] != nil {
		t.Errorf("main account: %v", b)
	}
	pin := bundle(d)["overridePinHash"]
	b := bundle(u)
	if b["defaultChildId"] != sam || b["loginMode"] != "default_child" || b["overridePinHash"] != pin || pin == nil {
		t.Errorf("second account: %v", b)
	}
	if only, _ := b["onlyApps"].(obj); only["name"] != "School" || only["packages"].([]any)[0] != "org.school" {
		t.Errorf("app list: %v", b["onlyApps"])
	}
	var all struct{ Children []obj }
	u.do("GET", "/api/device/v1/bundle", nil, 200, &all)
	if len(all.Children) != 2 {
		t.Errorf("the account can't be switched to the other child: %v", all.Children)
	}

	// It counts as one device for the child.
	var uses []obj
	c.do("GET", "/api/v1/children/"+sam+"/usage", nil, 200, &uses)
	if len(uses) != 1 || uses[0]["id"] != d.id {
		t.Errorf("what uses the child: %v", uses)
	}

	// Without a link the account does what the device does.
	assignment["users"] = []obj{{"key": "10"}}
	c.do("PUT", "/api/v1/devices/"+d.id+"/assignment", assignment, 200, nil)
	if b := bundle(u); b["loginMode"] != "default_child" || b["defaultChildId"] != ana || b["onlyApps"] != nil {
		t.Errorf("unlinked account: %v", b)
	}
	assignment["loginMode"] = "ask"
	c.do("PUT", "/api/v1/devices/"+d.id+"/assignment", assignment, 200, nil)
	if b := bundle(u); b["loginMode"] != "ask" {
		t.Errorf("unlinked account of a device that asks: %v", b)
	}

	// The two are one device in lists and on the dashboard.
	var listed []obj
	c.do("GET", "/api/v1/devices", nil, 200, &listed)
	if len(listed) != 1 || listed[0]["id"] != d.id {
		t.Errorf("devices: %v", listed)
	}
	u.do("PUT", "/api/device/v1/now", obj{"childId": ana, "state": "unlimited", "package": "org.school"}, 204, nil)
	var live struct{ Devices []obj }
	c.do("GET", "/api/v1/live", nil, 200, &live)
	if len(live.Devices) != 1 || live.Devices[0]["id"] != d.id || live.Devices[0]["name"] != "Tablet" || live.Devices[0]["now"].(obj)["childId"] != ana {
		t.Errorf("dashboard: %v", live.Devices)
	}

	// Whoever is on the screen, parents see one device and send to it. A pause and a message reach
	// every account; a screenshot is for the one on the screen, and adding a user for the main one.
	now := func(x *tablet, body obj) {
		t.Helper()
		x.do("PUT", "/api/device/v1/now", body, 204, nil)
	}
	kinds := func(x *tablet) string {
		t.Helper()
		var cmds []obj
		x.do("GET", "/api/device/v1/commands", nil, 200, &cmds)
		var out []string
		for _, c := range cmds {
			if p, _ := c["payload"].(obj); c["kind"] == "pause_restrictions" && x == u && p["until"] == nil {
				t.Errorf("a pause without an end: %v", c)
			}
			out = append(out, c["kind"].(string))
			x.do("POST", "/api/device/v1/commands/"+c["id"].(string)+"/result", obj{"ok": true, "result": obj{}}, 204, nil)
		}
		slices.Sort(out)
		return strings.Join(out, " ")
	}
	send := func(kind string, status int) (cmd obj) {
		t.Helper()
		c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": kind, "payload": obj{"minutes": 15, "control": true}}, status, &cmd)
		return cmd
	}
	status := func() obj {
		t.Helper()
		var s obj
		c.do("GET", "/api/v1/devices/"+d.id+"/status", nil, 200, &s)
		return s
	}
	now(d, obj{"state": "screen_off", "away": true})
	var shot obj
	for _, kind := range []string{"pause_restrictions", "message", "create_user", "switch_user", "screenshot"} {
		shot = send(kind, 201)
	}
	if got := kinds(u); got != "message pause_restrictions screenshot" {
		t.Errorf("commands for the account on the screen: %s", got)
	}
	if got := kinds(d); got != "create_user message pause_restrictions switch_user" {
		t.Errorf("commands for the main account: %s", got)
	}
	c.do("GET", "/api/v1/devices/"+d.id+"/commands/"+shot["id"].(string), nil, 200, &shot)
	if shot["status"] != "done" {
		t.Errorf("the answer of the account on the screen: %v", shot)
	}
	var sent []obj
	c.do("GET", "/api/v1/devices/"+d.id+"/commands", nil, 200, &sent)
	if len(sent) != 7 {
		t.Errorf("commands of the device: %v", sent)
	}
	in, _ := status()["inUse"].(obj)
	if in["name"] != "Sam" || in["main"] != false || in["deviceId"] != u.id || status()["now"].(obj)["childId"] != ana {
		t.Errorf("the account on the screen: %v", status())
	}
	// What only the main account allows is refused with the way out.
	able := func(ok bool) []obj { return []obj{{"feature": "screen.remote_control", "available": ok}} }
	d.do("POST", "/api/device/v1/checkin", obj{"controlTier": "device_owner", "capabilities": able(true)}, 200, nil)
	u.do("POST", "/api/device/v1/checkin", obj{"controlTier": "device_owner", "capabilities": able(false)}, 200, nil)
	if e := send("start_live_share", 409); e["detail"] != "switch_user" {
		t.Errorf("control the account doesn't allow: %v", e)
	}
	now(u, obj{"childId": sam, "state": "screen_off", "away": true})
	now(d, obj{"state": "unlimited"})
	send("screenshot", 201)
	if got := kinds(u) + kinds(d); got != "screenshot" || status()["inUse"].(obj)["main"] != true {
		t.Errorf("back in the main account: %s, %v", got, status()["inUse"])
	}
	// With the screen off it stays the one that was last.
	now(d, obj{"state": "screen_off"})
	if status()["inUse"].(obj)["main"] != true {
		t.Errorf("with the screen off: %v", status()["inUse"])
	}
	c.do("POST", "/api/v1/locks", obj{"kind": "device", "id": u.id}, 200, nil)
	c.do("PUT", "/api/v1/devices/"+u.id+"/assignment", assignment, 422, nil)

	// An account that is gone takes its device with it, but not what the child did there.
	day := time.Now().UTC().Format(time.DateOnly)
	for _, x := range []*tablet{d, u} {
		x.do("POST", "/api/device/v1/events", obj{"events": []obj{
			{"type": "usage", "childId": ana, "day": day, "package": "org.school", "seconds": 60},
			{"type": "app_time", "childId": ana, "at": time.Now().UTC().Format(time.RFC3339), "package": "org.school", "seconds": 60},
			{"type": "web", "childId": ana, "seq": 1, "url": "https://example.org/", "at": time.Now().UTC().Format(time.RFC3339)},
		}}, 200, nil)
	}
	// The child's other devices learn which apps are part of the system.
	u.do("PUT", "/api/device/v1/apps", obj{"apps": []obj{{"package": "org.home", "label": "Home", "system": true, "launchable": false}, {"package": "org.school", "label": "School", "launchable": true}}}, 200, nil)
	u.do("POST", "/api/device/v1/events", obj{"events": []obj{{"type": "usage", "childId": ana, "day": day, "package": "org.home", "seconds": 5}}}, 200, nil)
	var shared struct {
		Children []struct {
			Usage []struct {
				Package string
				System  bool
			}
		}
	}
	d.do("GET", "/api/device/v1/shared", nil, 200, &shared)
	parts := map[string]bool{}
	for _, x := range shared.Children {
		for _, use := range x.Usage {
			parts[use.Package] = use.System
		}
	}
	if home, ok := parts["org.home"]; !ok || !home || parts["org.school"] {
		t.Errorf("parts of the system: %v", parts)
	}
	report(main)
	for q, want := range map[string]int{
		`SELECT sum(seconds) FROM usage_daily WHERE device_id = ? AND package_name = 'org.school'`: 120,
		`SELECT count(*) FROM web_visit WHERE device_id = ?`:                                       2,
		`SELECT count(*) FROM app_time WHERE device_id = ?`:                                        1,
		`SELECT count(*) FROM audit_log WHERE action = 'device.user_removed' AND actor_id = ?`:     1,
	} {
		var n int
		if err := s.DB.QueryRow(q, d.id).Scan(&n); err != nil || n != want {
			t.Errorf("%s: %d, want %d, %v", q, n, want, err)
		}
	}
	c.do("GET", "/api/v1/devices/"+u.id, nil, 404, nil)
	if tok := u.raw("GET", "/api/device/v1/bundle", "", nil, 401); strings.Contains(string(tok), "children") {
		t.Error("the removed account still gets rules")
	}

	// One that was removed before its device ever reported it goes too, once it had time to.
	d.do("POST", "/api/device/v1/users/ticket", nil, 200, &ticket)
	late := enrolWith(t, c, ticket["token"], obj{"userKey": "11", "userName": "Late"})
	report(main)
	c.do("GET", "/api/v1/devices/"+late.id, nil, 200, nil)
	if _, err := s.DB.Exec(`UPDATE device SET enrolled_at = '2026-01-01T00:00:00.000Z' WHERE id = ?`, late.id); err != nil {
		t.Fatal(err)
	}
	report(main)
	c.do("GET", "/api/v1/devices/"+late.id, nil, 404, nil)
}

// The app that manages a device can't be suspended or uninstalled like another app.
func TestOwnApp(t *testing.T) {
	_, c := startWithAdmin(t)
	d := enrolTablet(t, c)
	const agent = "io.github.cerothen.themis"
	d.do("PUT", "/api/device/v1/apps", obj{"apps": []obj{{"package": agent, "label": "Agent", "launchable": true}, {"package": "org.game", "label": "Game", "launchable": true}}}, 200, nil)
	var apps []obj
	c.do("GET", "/api/v1/devices/"+d.id+"/apps", nil, 200, &apps)
	if len(apps) != 2 || apps[0]["own"] != true || apps[1]["own"] != nil {
		t.Errorf("apps: %v", apps)
	}
	for _, kind := range []string{"suspend_app", "uninstall_app"} {
		var e obj
		c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": kind, "payload": obj{"package": agent}}, 409, &e)
		if e["detail"] != "own_app" {
			t.Errorf("%s: %v", kind, e)
		}
		c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": kind, "payload": obj{"package": "org.game"}}, 201, nil)
	}
	c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": "unsuspend_app", "payload": obj{"package": agent}}, 201, nil)
	// Nor can the push app be suspended while the device is woken through it; a parent may still remove it.
	push := func(wakes bool, code int) {
		t.Helper()
		d.do("PUT", "/api/device/v1/apps", obj{"apps": []obj{{"package": "io.push", "label": "Push", "launchable": true, "wakes": wakes}}}, 200, nil)
		var apps []obj
		c.do("GET", "/api/v1/devices/"+d.id+"/apps", nil, 200, &apps)
		if len(apps) != 1 || (apps[0]["wakes"] == true) != wakes {
			t.Errorf("push app: %v", apps)
		}
		c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": "suspend_app", "payload": obj{"package": "io.push"}}, code, nil)
	}
	push(true, 409)
	c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": "uninstall_app", "payload": obj{"package": "io.push"}}, 201, nil)
	push(false, 201)
	// A Windows computer lists the program by its folder.
	for id, code := range map[string]int{`C:\Program Files\Themis\*`: 409, `C:\Program Files\Themis Park\*`: 201, "themis": 409, "chrome.exe": 201} {
		c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": "suspend_app", "payload": obj{"package": id}}, code, nil)
	}
	c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": "package_uninstall", "payload": obj{"manager": "winget", "id": `ARP\Machine\X64\ThemisAgent`}}, 409, nil)
}
