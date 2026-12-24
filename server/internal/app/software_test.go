package app

import (
	"bytes"
	"mime/multipart"
	"os"
	"strings"
	"testing"
	"time"
)

// putSoftware uploads an installer to the library.
func putSoftware(t *testing.T, c *client, file string, content []byte, fields map[string]string, want int) (out obj) {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	f, _ := w.CreateFormFile("file", file)
	_, _ = f.Write(content)
	_ = w.Close()
	raw := c.raw("POST", "/api/v1/app-files", w.FormDataContentType(), b.Bytes(), want)
	if want == 201 {
		if err := jsonInto(raw, &out); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// Versions of a software: the first is the active one, and it goes last.
func TestSoftwareLibrary(t *testing.T) {
	_, c := startWithAdmin(t)
	vlc := func(version string) obj {
		t.Helper()
		return putSoftware(t, c, "vlc-"+version+".exe", []byte("MZ"+version), map[string]string{"name": "VLC", "packageName": "vlc.exe", "version": version, "os": "windows", "arguments": "/S"}, 201)
	}
	one, two := vlc("3.0"), vlc("3.1")
	if one["active"] != true || two["active"] != false {
		t.Fatalf("first copies: %v %v", one, two)
	}
	c.do("DELETE", "/api/v1/app-files/"+one["id"].(string), nil, 422, nil)
	c.do("PUT", "/api/v1/app-files/"+two["id"].(string)+"/active", nil, 200, nil)
	var known []obj
	c.do("GET", "/api/v1/apps?os=windows", nil, 200, &known)
	if len(known) != 1 || known[0]["package"] != "vlc.exe" || known[0]["label"] != "VLC" || known[0]["stored"] != true || known[0]["storedVersion"] != "3.1" {
		t.Errorf("known apps: %v", known)
	}
	c.do("GET", "/api/v1/apps?os=android", nil, 200, &known)
	if len(known) != 0 {
		t.Errorf("a Windows program among Android apps: %v", known)
	}
	// Renamed to another software, the active copy leaves its place to the other one.
	c.do("PUT", "/api/v1/app-files/"+two["id"].(string), obj{"name": "Player", "packageName": "player.exe", "version": "3.1"}, 200, &two)
	var l []obj
	c.do("GET", "/api/v1/app-files", nil, 200, &l)
	for _, f := range l {
		if f["active"] != true {
			t.Errorf("a software without an active copy: %v", f)
		}
	}
	// Back again there are two, and only one is active.
	c.do("PUT", "/api/v1/app-files/"+two["id"].(string), obj{"name": "VLC", "packageName": "VLC.exe", "version": "3.1"}, 200, &two)
	if two["active"] != false {
		t.Errorf("two active copies: %v", two)
	}
	c.do("DELETE", "/api/v1/app-files/"+two["id"].(string), nil, 204, nil)
	c.do("DELETE", "/api/v1/app-files/"+one["id"].(string), nil, 204, nil)

	putSoftware(t, c, "a.txt", []byte("x"), nil, 422)
	putSoftware(t, c, "a.exe", []byte("x"), map[string]string{"os": "macos"}, 422)
	if m := putSoftware(t, c, "Tool.dmg", []byte("x"), nil, 201); m["os"] != "macos" || m["name"] != "Tool" {
		t.Errorf("a Mac installer: %v", m)
	}
	c.do("POST", "/api/v1/app-files/store", obj{"source": "winget", "storeId": "--evil"}, 422, nil)
	c.do("POST", "/api/v1/app-files/store", obj{"source": "winget", "storeId": "Mozilla.Firefox", "packageName": "firefox.exe"}, 201, nil)
	c.do("POST", "/api/v1/app-files/store", obj{"source": "winget", "storeId": "mozilla.firefox"}, 422, nil)
}

// What a device's software groups ask for is installed from where it can be had, until it is there.
func TestRequiredSoftware(t *testing.T) {
	s, c := startWithAdmin(t)
	now := time.Now()
	s.Deps.Now = func() time.Time { return now }
	small, err := os.ReadFile("testdata/small.apk")
	if err != nil {
		t.Fatal(err)
	}
	apk := putSoftware(t, c, "small.apk", small, map[string]string{"os": "android"}, 201)
	own := apk["packageName"].(string)
	d := enrolTablet(t, c)
	group := createdID(c, "/api/v1/software-groups", obj{"name": "School", "os": "android", "packages": []obj{{"packageName": own}, {"packageName": "org.play"}, {"packageName": "org.here"}}})
	other := createdID(c, "/api/v1/software-groups", obj{"name": "PC", "os": "windows", "packages": []obj{}})
	apps := func(l ...obj) {
		t.Helper()
		d.do("PUT", "/api/device/v1/apps", obj{"apps": l}, 200, nil)
	}
	here := obj{"package": "org.here", "label": "Here", "launchable": true}
	apps(here)

	path := "/api/v1/devices/" + d.id + "/software-groups"
	c.do("PUT", path, obj{"softwareGroupIds": []string{group}}, 409, nil) // without the edit lock
	c.do("POST", "/api/v1/locks", obj{"kind": "device", "id": d.id}, 200, nil)
	c.do("PUT", path, obj{"softwareGroupIds": []string{other}}, 422, nil)
	c.do("PUT", path, obj{"softwareGroupIds": []string{group}}, 200, nil)
	c.do("PUT", path, obj{"softwareGroupIds": []string{group}}, 200, nil)

	commands := func() map[string]obj {
		t.Helper()
		var l []obj
		d.do("GET", "/api/device/v1/commands", nil, 200, &l)
		out := map[string]obj{}
		for _, x := range l {
			p := x["payload"].(obj)
			if out[p["package"].(string)] != nil {
				t.Errorf("asked twice: %v", p)
			}
			out[p["package"].(string)] = x
		}
		return out
	}
	answer := func(x obj, ok bool, result obj) {
		t.Helper()
		d.do("POST", "/api/device/v1/commands/"+x["id"].(string)+"/result", obj{"ok": ok, "result": result}, 204, nil)
	}
	states := func() map[string]string {
		t.Helper()
		var l []obj
		c.do("GET", "/api/v1/devices/"+d.id+"/required-software", nil, 200, &l)
		out := map[string]string{}
		for _, x := range l {
			out[x["package"].(string)] = x["state"].(string)
		}
		return out
	}
	if got := states(); got[own] != "waiting" || got["org.play"] != "waiting" || got["org.here"] != "installed" {
		t.Errorf("at first: %v", got)
	}
	cmds := commands()
	if len(cmds) != 2 || cmds[own]["payload"].(obj)["source"] != "file" || cmds["org.play"]["payload"].(obj)["source"] != "play" {
		t.Fatalf("commands: %v", cmds)
	}
	if got := d.raw("GET", "/api/device/v1/app-files/"+apk["id"].(string), "", nil, 200); !bytes.Equal(got, small) {
		t.Error("the device got another file")
	}
	answer(cmds[own], true, obj{"message": "Installed Small"})
	answer(cmds["org.play"], false, obj{"error": "no store"})
	ownApp := obj{"package": own, "label": "Small", "launchable": true, "version": apk["version"]}
	apps(here, ownApp)
	if got := states(); got[own] != "installed" || got["org.play"] != "failed" {
		t.Errorf("after the answers: %v", got)
	}
	// What failed waits an hour, then two.
	if len(commands()) != 0 {
		t.Error("asked again at once")
	}
	for i, wait := range []time.Duration{61 * time.Minute, 121 * time.Minute} {
		now = now.Add(wait - 2*time.Minute)
		s.Deps.InstallRequired(t.Context(), "")
		if n := len(commands()); n != 0 {
			t.Errorf("try %d came early", i+2)
		}
		now = now.Add(2 * time.Minute)
		s.Deps.InstallRequired(t.Context(), "")
		cmds = commands()
		if len(cmds) != 1 {
			t.Fatalf("try %d: %v", i+2, cmds)
		}
		s.mustExec(t, `UPDATE device_command SET status = 'failed', acked_at = ? WHERE id = ?`, now.UTC().Format(time.RFC3339Nano), cmds["org.play"]["id"])
	}
	// A child who takes the app off gets it back.
	apps(here)
	if got := commands(); len(got) != 1 || got[own] == nil {
		t.Errorf("after it was removed: %v", got)
	}

	// The activity log tells who asked, for what, and what came of it.
	var log []obj
	c.do("GET", "/api/v1/audit?target=device/"+d.id, nil, 200, &log)
	asked, told := false, false
	for _, e := range log {
		details := e["details"].(string)
		asked = asked || e["actorKind"] == "server" && e["action"] == "device.command.install_app" && e["targetName"] == "Tablet" && strings.Contains(details, `"group":"School"`)
		told = told || e["action"] == "device.command_result" && strings.Contains(details, "Installed Small")
	}
	if !asked || !told {
		t.Errorf("activity log: %v", log)
	}

	// A software group in use says so, and lets go when it is deleted.
	var uses []obj
	c.do("GET", "/api/v1/software-groups/"+group+"/usage", nil, 200, &uses)
	if len(uses) != 1 || uses[0]["id"] != d.id {
		t.Errorf("used by: %v", uses)
	}
	c.do("DELETE", "/api/v1/software-groups/"+group, nil, 200, nil)
	if got := states(); len(got) != 0 {
		t.Errorf("after the group is gone: %v", got)
	}
}

// Software goes to several devices at once; each pair answers for itself.
func TestPushSoftware(t *testing.T) {
	_, c := startWithAdmin(t)
	a, b := enrolTablet(t, c), enrolTablet(t, c)
	play := obj{}
	c.do("POST", "/api/v1/app-files/store", obj{"source": "play", "storeId": "org.play", "name": "Play"}, 201, &play)
	pc := putSoftware(t, c, "a.exe", []byte("MZ"), nil, 201)
	var out []obj
	c.do("POST", "/api/v1/app-files/push", obj{"fileIds": []any{play["id"], pc["id"]}, "deviceIds": []string{a.id, b.id, "nobody"}}, 200, &out)
	good := 0
	for _, r := range out {
		if r["error"] == nil {
			good++
		} else if r["fileId"] == play["id"] && r["deviceId"] != "nobody" {
			t.Errorf("not sent: %v", r)
		}
	}
	if len(out) != 6 || good != 2 {
		t.Errorf("results: %v", out)
	}
	for _, d := range []*tablet{a, b} {
		var l []obj
		d.do("GET", "/api/device/v1/commands", nil, 200, &l)
		if len(l) != 1 || l[0]["payload"].(obj)["id"] != "org.play" || l[0]["payload"].(obj)["source"] != "play" {
			t.Errorf("commands: %v", l)
		}
	}
}
