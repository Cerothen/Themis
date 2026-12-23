package app

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"testing"

	"github.com/Cerothen/themis/server/internal/exestamp"
	"github.com/Cerothen/themis/server/internal/exestamp/exetest"
)

// A Windows computer: its program is signed and carries its settings, one agent controls every
// account, and an administrator's account starts without rules.
func TestWindows(t *testing.T) {
	_, c := startWithAdmin(t)
	sam, ana := newChild(c, "Sam"), newChild(c, "Ana")
	c.do("POST", "/api/v1/enrollments/app", obj{"os": "windows"}, 404, nil)
	upload(t, c, "windows", "", []byte("MZ something else"), 422)
	app := upload(t, c, "windows", "", exetest.Program("w26.12.220900"), 201)
	var zipped bytes.Buffer
	z := zip.NewWriter(&zipped)
	w, _ := z.Create("app-setup.exe")
	_, _ = w.Write(exetest.Program("x26.12.220900"))
	_ = z.Close()
	if a := upload(t, c, "windows", "", zipped.Bytes(), 201); a["version"] != "x26.12.220900" || a["signedBy"] != app["signedBy"] {
		t.Fatalf("package from a zip with a new letter: %v", a)
	}
	var key obj
	c.do("GET", "/api/v1/signing-key", nil, 200, &key)
	if app["version"] != "w26.12.220900" || app["signedBy"] != key["fingerprint"] {
		t.Fatalf("package: %v", app)
	}
	in, _ := json.Marshal(obj{"os": "windows"})
	exe := c.raw("POST", "/api/v1/enrollments/app", "application/json", in, 200)
	var set struct{ Server, Token, CA string }
	if err := json.Unmarshal(exestamp.Settings(exe), &set); err != nil || set.Server == "" || set.Token == "" || set.CA == "" {
		t.Fatalf("settings: %+v, %v", set, err)
	}

	pc := enrolWith(t, c, set.Token, obj{"name": "Family PC", "os": "windows"}, "users", []obj{
		{"key": "S-1-5-21-1-1001", "name": "Mum", "kind": "admin", "managed": true}, {"key": "S-1-5-21-1-1002", "name": "sam", "kind": "user", "managed": true}, {"key": "S-1-5-21-1-1003", "name": "all", "kind": "user", "managed": true}})
	group := createdID(c, "/api/v1/software-groups", obj{"name": "School", "os": "windows", "packages": []obj{{"packageName": "winword.exe"}}})
	pc.assign(c, ana)
	var got obj
	c.do("PUT", "/api/v1/devices/"+pc.id+"/assignment", obj{"loginMode": "default_child", "defaultChildId": ana, "childIds": []string{},
		"users": []obj{{"key": "S-1-5-21-1-1002", "childId": sam, "softwareGroupId": group}}}, 200, &got)
	var b struct {
		Device struct {
			OS       string
			Accounts []struct {
				Key, ChildID string
				Exempt       bool
				OnlyApps     *struct{ Packages []string }
			}
		}
		Children []obj
	}
	pc.do("GET", "/api/device/v1/bundle", nil, 200, &b)
	a := b.Device.Accounts
	if b.Device.OS != "windows" || len(b.Children) != 2 || len(a) != 3 || !a[0].Exempt || a[1].Exempt || a[1].ChildID != sam || a[1].OnlyApps == nil || a[1].OnlyApps.Packages[0] != "winword.exe" || a[2].Exempt || a[2].ChildID != "" {
		t.Fatalf("bundle: %+v", b)
	}
	// Reporting the accounts again changes nothing a parent chose.
	c.do("PUT", "/api/v1/devices/"+pc.id+"/assignment", obj{"loginMode": "default_child", "defaultChildId": ana, "childIds": []string{}, "users": []obj{{"key": "S-1-5-21-1-1001", "exempt": false}}}, 200, nil)
	pc.do("POST", "/api/device/v1/checkin", obj{"controlTier": "device_owner", "users": []obj{{"key": "S-1-5-21-1-1001", "name": "Mum", "kind": "admin", "managed": true}}}, 200, nil)
	c.do("GET", "/api/v1/devices/"+pc.id+"/assignment", nil, 200, &got)
	if u := got["users"].([]any); len(u) != 1 || u[0].(obj)["exempt"] == true {
		t.Errorf("accounts: %v", got["users"])
	}
}
