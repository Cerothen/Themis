package app

import (
	"encoding/json"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Cerothen/themis/server/internal/config"
)

func startWithAdmin(t *testing.T) (*App, *client) {
	t.Helper()
	cfg := config.Defaults()
	cfg.DataDir = t.TempDir()
	a, err := Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(a.Handler) // session cookies are Secure
	t.Cleanup(func() { srv.Close(); a.Close() })
	jar, _ := cookiejar.New(nil)
	hc := srv.Client()
	hc.Jar = jar
	c := &client{t: t, base: srv.URL, http: hc}
	c.do("POST", "/api/v1/auth/first-run", obj{"username": "parent", "password": "correct horse", "name": "Parent"}, 200, nil)
	return a, c
}

func createdID(c *client, path string, body obj) string {
	var out struct{ ID string }
	c.do("POST", path, body, 201, &out)
	return out.ID
}

func TestPolicyExportAndImport(t *testing.T) {
	_, c := startWithAdmin(t)
	apps := createdID(c, "/api/v1/software-groups", obj{"name": "School apps", "os": "android", "packages": []obj{{"packageName": "org.school"}}})
	wifi := createdID(c, "/api/v1/wifi-groups", obj{"name": "Home", "networks": []obj{{"ssid": "home", "action": "add", "security": "wpa2", "hidden": false, "autoJoin": true, "password": "secret-wifi"}}})
	hol := createdID(c, "/api/v1/holidays", obj{"name": "Break", "startDate": "2027-03-15", "endDate": "2027-03-19", "behavior": "unlimited", "weekday": 0})
	earn := createdID(c, "/api/v1/earnings", obj{"name": "Maths", "secondsPerCorrect": 60, "maxMinutesPerWindow": 30, "skips": 3, "skipWindowMinutes": 60, "repeatPenaltyPct": 10, "repeatForgetAfter": 15, "minSeconds": 3, "bankable": true, "arcadeToLearning": false, "items": []obj{}})
	sch := createdID(c, "/api/v1/schedules", obj{"name": "Week", "holidays": []obj{{"holidayId": hol}}, "windows": []obj{
		{"daysMask": 31, "start": "15:00", "end": "20:00", "mode": "time_limited", "limitMinutes": 60, "earningAllowed": true, "earningId": earn, "allowBank": true, "lockStatusBar": false},
		{"daysMask": 127, "start": "20:00", "end": "24:00", "mode": "no_access", "limitMinutes": 0, "earningAllowed": false, "allowBank": false, "lockStatusBar": true, "softwareGroupId": apps}}})
	pol := createdID(c, "/api/v1/policies", obj{"name": "Kids", "kind": "child", "settings": obj{"web.safe_search": true},
		"triggers": obj{"op": "any", "items": []obj{{"kind": "wifi", "name": "Grandma"}, {"op": "all", "items": []obj{{"kind": "bluetooth_seen", "address": "aa-bb-cc-00-11-22"}, {"kind": "no_internet"}}}}}, "items": []obj{
			{"kind": "schedule", "scheduleId": sch, "action": "", "limitMinutes": 0},
			{"kind": "software", "softwareGroupId": apps, "action": "limit", "limitMinutes": 20},
			{"kind": "wifi", "wifiGroupId": wifi, "action": "", "limitMinutes": 0}}})
	doc := c.do("GET", "/api/v1/policies/"+pol+"/export", nil, 200, nil).Get("X-Body")
	if strings.Contains(doc, "secret-wifi") || strings.Contains(doc, "createdAt") || !strings.Contains(doc, "AA:BB:CC:00:11:22") || strings.Contains(doc, apps) {
		t.Fatalf("export holds a password, a server field or an id, or lacks its triggers:\n%s", doc)
	}

	type result struct {
		ID, Name                    string
		Created, Reused             []struct{ Kind, Name string }
		NeedPasswords, MissingGames []string
	}
	var again result
	c.do("POST", "/api/v1/policies/import", obj{"document": doc}, 201, &again)
	if again.Name != "Kids (2)" || len(again.Created) != 0 || len(again.Reused) != 5 {
		t.Fatalf("import on the same server: %+v", again)
	}

	_, other := startWithAdmin(t)
	var r result
	other.do("POST", "/api/v1/policies/import", obj{"document": doc}, 201, &r)
	if len(r.Created) != 5 || len(r.Reused) != 0 || len(r.NeedPasswords) != 1 {
		t.Fatalf("import on a new server: %+v", r)
	}
	if doc2 := other.do("GET", "/api/v1/policies/"+r.ID+"/export", nil, 200, nil).Get("X-Body"); doc2 != doc {
		t.Fatalf("export after import differs:\n%s\n---\n%s", doc, doc2)
	}
	other.do("POST", "/api/v1/policies/import", obj{"document": "just text"}, 422, nil)
	other.do("POST", "/api/v1/policies/import", obj{"document": "name: X\nkind: child\nsettings: {}\nitems: [{kind: place, name: Nowhere, action: both}]"}, 422, nil)

	// A file from before new games could join a group by kind.
	other.do("POST", "/api/v1/policies/import", obj{"document": "name: Old\nkind: child\nsettings: {}\nitems: []\ngameGroups: [{name: Every game, autoAdd: true, games: []}]"}, 201, nil)
	var groups []obj
	other.do("GET", "/api/v1/game-groups?q=Every", nil, 200, &groups)
	if len(groups) != 1 || groups[0]["autoAddArcade"] != true || groups[0]["autoAddEducation"] != true {
		t.Fatalf("game group of an older file: %v", groups)
	}

	// And one from before a profile's multiplier went into its time.
	other.do("POST", "/api/v1/policies/import", obj{"document": "name: Older\nkind: child\nsettings: {}\nitems: []\nearnings: [{name: Doubled, secondsPerCorrect: 45, timeMultiplierPct: 200}]"}, 201, nil)
	var earnings []obj
	other.do("GET", "/api/v1/earnings?q=Doubled", nil, 200, &earnings)
	if len(earnings) != 1 || earnings[0]["secondsPerCorrect"] != 90.0 {
		t.Fatalf("earning of an older file: %v", earnings)
	}

	var ts []struct{ ID string }
	other.do("GET", "/api/v1/templates", nil, 200, &ts)
	items := map[string]int{"in-the-car": 1, "little-kids": 2, "middle-kids": 2, "teens": 3}
	for _, x := range ts {
		var r result
		other.do("POST", "/api/v1/policies/import", obj{"template": x.ID}, 201, &r)
		// Reused blocks would give a policy another one's games or hours.
		if len(r.Reused) != 0 || len(r.MissingGames) != 0 {
			t.Errorf("template %s: %+v", x.ID, r)
		}
		var p struct{ Items []obj }
		other.do("GET", "/api/v1/policies/"+r.ID, nil, 200, &p)
		if len(p.Items) != items[x.ID] {
			t.Errorf("template %s: %d items, want %d", x.ID, len(p.Items), items[x.ID])
		}
	}
	if len(ts) != len(items) {
		t.Fatalf("templates: %+v", ts)
	}
}

func TestListLocks(t *testing.T) {
	_, c := startWithAdmin(t)
	id := createdID(c, "/api/v1/phone-groups", obj{"name": "Family", "numbers": []obj{}})
	var l []struct {
		EntityID, UserName string
		Mine               bool
	}
	c.do("GET", "/api/v1/locks?kind=phone-group", nil, 200, &l)
	if len(l) != 0 {
		t.Fatalf("locks before editing: %+v", l)
	}
	c.do("POST", "/api/v1/locks", obj{"kind": "phone-group", "id": id}, 200, nil)
	c.do("GET", "/api/v1/locks?kind=phone-group", nil, 200, &l)
	if len(l) != 1 || l[0].EntityID != id || l[0].UserName != "Parent" || !l[0].Mine {
		b, _ := json.Marshal(l)
		t.Fatalf("locks: %s", b)
	}
	c.do("GET", "/api/v1/locks?kind=policy", nil, 200, &l)
	if len(l) != 0 {
		t.Fatalf("locks of another kind: %+v", l)
	}
}
