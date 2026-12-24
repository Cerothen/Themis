package app

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Cerothen/themis/server/internal/games"
	"github.com/Cerothen/themis/server/internal/policy"
)

// reviewed covers problems found when phases 10 and 11 were checked again.
func reviewed(t *testing.T, a *App, c, dc *client, child, devID string) {
	t.Helper()
	// An emergency call from a child who is no longer on the device is kept, and a
	// clock that runs ahead does not put it in the future.
	dc.do("POST", "/api/device/v1/events", obj{"events": []obj{
		{"type": "call", "childId": "gone", "seq": 991, "number": "911", "direction": "outgoing", "emergency": true, "at": time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)},
	}}, 200, nil)
	var at string
	if err := a.DB.QueryRow(`SELECT started_at FROM call_log WHERE device_call_id = 991 AND child_id IS NULL`).Scan(&at); err != nil {
		t.Fatal("emergency call lost: ", err)
	}
	if when, err := time.Parse(time.RFC3339Nano, at); err != nil || when.After(time.Now().Add(time.Minute)) {
		t.Fatalf("call at %s is in the future", at)
	}

	// A refused chore can be ticked again the same day; an approved one can not.
	chore := createdID(c, "/api/v1/chores", obj{"name": "Dishes", "rewardSeconds": 900, "days": 127, "kind": "repeat", "children": []obj{{"childId": child}}})
	tick := func(want string) string {
		dc.do("POST", "/api/device/v1/events", obj{"events": []obj{{"type": "chore_done", "childId": child, "choreId": chore, "day": "2026-12-21"}}}, 200, nil)
		var id, status string
		if err := a.DB.QueryRow(`SELECT id, status FROM chore_done WHERE chore_id = ?`, chore).Scan(&id, &status); err != nil || status != want {
			t.Fatalf("chore is %q, want %q (%v)", status, want, err)
		}
		return id
	}
	id := tick("pending")
	c.do("POST", "/api/v1/requests/chores/"+id, obj{"approve": false}, 204, nil)
	tick("pending")
	c.do("POST", "/api/v1/requests/chores/"+id, obj{"approve": true}, 204, nil)
	tick("approved")

	// 02:00 UTC is still the evening before in Toronto.
	for _, q := range []string{
		`INSERT INTO custom_game (id, created_at) VALUES ('adding', '2026-03-01T00:00:00.000Z')`,
		`INSERT INTO custom_game_version (game_id, version, package_hash, size, unpacked_size, files, manifest_json, uploaded_at) VALUES ('adding', '1', '` + strings.Repeat("0", 64) + `', 1, 1, 1, '{}', '2026-03-01T00:00:00.000Z')`,
		`INSERT INTO custom_game_session (id, child_id, device_id, game_id, version, package_hash, grade, seed, settings_json, passed, skipped, awarded_seconds, played_at, received_at)
			VALUES ('tz', '` + child + `', '` + devID + `', 'adding', '1', '', 'G1', '1', '{}', 1, 0, 60, '2026-03-11T02:00:00.000Z', '')`,
	} {
		if _, err := a.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for _, x := range []struct{ tz, day string }{{"America/Toronto", "2026-03-10"}, {"UTC", "2026-03-11"}} {
		var r struct {
			Days   []struct{ Day string }
			Types  []struct{ Type string }
			Rounds []struct{ Seed string }
		}
		c.do("GET", "/api/v1/reports/learning?childId="+child+"&from="+x.day+"&to="+x.day+"&tz="+x.tz, nil, 200, &r)
		if len(r.Days) != 1 || r.Days[0].Day != x.day || len(r.Types) != 1 || r.Types[0].Type != "custom:adding" || len(r.Rounds) != 1 {
			t.Errorf("learning in %s: %+v, want %s", x.tz, r, x.day)
		}
	}

	// Free time is no learning, and can be left out.
	for rounds, n := range map[string]int{"all": 1, "earning": 1, "free": 0} {
		var r struct{ Days, Types, Rounds []obj }
		c.do("GET", "/api/v1/reports/learning?childId="+child+"&from=2026-03-11&to=2026-03-11&tz=UTC&rounds="+rounds, nil, 200, &r)
		if len(r.Days) != n || len(r.Types) != n || len(r.Rounds) != n {
			t.Errorf("learning, only %s: %+v", rounds, r)
		}
	}

	// A round a child clicked through stays in the list, marked, and counts nowhere else.
	const ledger = "/api/device/v1/ledger"
	var usage struct{ Ledger map[string]int64 }
	time2 := time.Now().UTC().Format(time.RFC3339)
	dc.do("POST", ledger, obj{"entries": []obj{{"seq": 9001, "childId": child, "kind": "earned", "seconds": 300, "ref": "w/9", "at": time2}}}, 200, nil)
	bank := func() int64 {
		var ct struct{ BankSeconds int64 }
		c.do("GET", "/api/v1/children/"+child+"/time", nil, 200, &ct)
		return ct.BankSeconds
	}
	report := func() map[string]int64 {
		usage.Ledger = nil
		c.do("GET", "/api/v1/reports/usage?childId="+child, nil, 200, &usage)
		return usage.Ledger
	}
	had, earned := bank(), report()["earned"]
	dc.do("POST", ledger, obj{"entries": []obj{{"seq": 9002, "childId": child, "kind": "revoked", "seconds": 120, "ref": "w/9", "at": time2},
		{"seq": 9003, "childId": child, "kind": "revoked_window", "seconds": 60, "ref": "w/8", "at": time2}}}, 200, nil)
	if n := bank(); n != had-120 {
		t.Errorf("bank after revoking 120 s: %d, was %d", n, had)
	}
	if l := report(); l["earned"] != earned-180 || l["revoked"] != 180 || l["revoked_window"] != 0 {
		t.Errorf("time totals after revoking: %v, earned was %d", l, earned)
	}
	dc.do("POST", "/api/device/v1/custom-games/sessions", obj{"sessions": []obj{}, "revoked": []string{"tz", "unknown"}}, 200, nil)
	var learned struct {
		Days, Types []obj
		Rounds      []struct{ Revoked bool }
	}
	c.do("GET", "/api/v1/reports/learning?childId="+child+"&from=2026-03-11&to=2026-03-11&tz=UTC", nil, 200, &learned)
	if len(learned.Days) != 0 || len(learned.Types) != 0 || len(learned.Rounds) != 1 || !learned.Rounds[0].Revoked {
		t.Errorf("learning with a revoked round: %+v", learned)
	}
	dc.do("POST", "/api/device/v1/events", obj{"events": []obj{{"type": "earning_revoked", "childId": child, "seconds": 120, "questions": 10}}}, 200, nil)

	if _, err := a.DB.Exec(`DELETE FROM custom_game_session; DELETE FROM custom_game WHERE id = 'adding'`); err != nil {
		t.Fatal(err)
	}

	// The dashboard shows who is on the device.
	dc.do("PUT", "/api/device/v1/now", obj{"childId": child, "state": "limited", "remainingSeconds": 600}, 204, nil)
	h := c.do("GET", "/api/v1/live", nil, 200, nil)
	if body := h.Get("X-Body"); !strings.Contains(body, `"remainingSeconds":600`) || !strings.Contains(body, child) {
		t.Fatalf("live: %s", body)
	}
}

func TestCustomGameSettings(t *testing.T) {
	a, c := startWithAdmin(t)
	m, err := a.Deps.Games.Add(t.Context(), tarDir(t, "../../../docs/examples/custom-game/hop"), "")
	if err != nil {
		t.Fatal(err)
	}
	var list []struct {
		ID, Key        string
		SettingsSchema []obj
	}
	c.do("GET", "/api/v1/games", nil, 200, &list)
	id := ""
	for _, g := range list {
		if g.Key == "custom:"+m.GameID {
			id = g.ID
			if len(g.SettingsSchema) != 3 {
				t.Fatalf("schema: %v", g.SettingsSchema)
			}
		}
	}
	c.do("POST", "/api/v1/locks", obj{"kind": "game", "id": id}, 200, nil)
	c.do("PUT", "/api/v1/games/"+id, obj{"name": "Hop", "freeSkips": false, "settings": obj{"hops": 99}}, 422, nil)
	c.do("PUT", "/api/v1/games/"+id, obj{"name": "Hop", "freeSkips": true, "settings": obj{"hops": 5, "showTicks": true}}, 200, nil)
	var saved string
	if err := a.DB.QueryRow(`SELECT settings_json FROM game WHERE id = ?`, id).Scan(&saved); err != nil || saved != `{"hops":5}` {
		t.Fatalf("stored %s (%v), want only what differs from the defaults", saved, err)
	}
	b, err := games.BundleGames(t.Context(), a.DB)
	b = slices.DeleteFunc(b, func(g policy.CustomGame) bool { return !strings.HasPrefix(g.Key, games.KeyPrefix) })
	if err != nil || len(b) != 1 || !b[0].FreeSkips || b[0].Settings["hops"] != 5.0 || b[0].Settings["tries"] != "3" {
		t.Fatalf("bundle: %+v %v", b, err)
	}
}

// A group that takes new games gets each once, on its first upload, and not again with a new version.
func TestGameGroupAutoAdd(t *testing.T) {
	a, c := startWithAdmin(t)
	create := func(body obj) string {
		var out obj
		c.do("POST", "/api/v1/game-groups", body, 201, &out)
		return out["id"].(string)
	}
	var list []obj
	c.do("GET", "/api/v1/games", nil, 200, &list)
	both := create(obj{"name": "All", "autoAddArcade": true, "autoAddEducation": true, "games": []obj{{"gameId": list[0]["id"]}}})
	education := create(obj{"name": "Learning", "autoAddEducation": true, "games": []obj{}})
	arcade := create(obj{"name": "Fun", "autoAddArcade": true, "games": []obj{}})
	plain := create(obj{"name": "Some", "games": []obj{}})
	want := func(when string, counts ...int) {
		t.Helper()
		for i, id := range []string{both, education, arcade, plain} {
			var g struct {
				Name  string
				Games []obj
			}
			c.do("GET", "/api/v1/game-groups/"+id, nil, 200, &g)
			if len(g.Games) != counts[i] {
				t.Errorf("%s: %d games in %s, want %d", when, len(g.Games), g.Name, counts[i])
			}
		}
	}
	want("before any upload", 1, 0, 0, 0)
	learning := tarDir(t, "../../../docs/examples/custom-game/hop")
	m, err := a.Deps.Games.Add(t.Context(), learning, "")
	if err != nil {
		t.Fatal(err)
	}
	want("after a learning game", 2, 1, 0, 0)
	// The same length, as the archive holds the size.
	change := func(pkg []byte, from, to string) []byte {
		t.Helper()
		if len(from) != len(to) || !bytes.Contains(pkg, []byte(from)) {
			t.Fatalf("can't put %q in place of %q", to, from)
		}
		return bytes.ReplaceAll(pkg, []byte(from), []byte(to))
	}
	version := `"version": "` + m.Version + `"`
	fun := change(change(learning, `"id": "`+m.GameID+`"`, `"id": "`+strings.Repeat("z", len(m.GameID))+`"`), `"kind": "LEARNING"`, `"kind":   "ARCADE"`)
	f, err := a.Deps.Games.Add(t.Context(), fun, "")
	if err != nil || !f.Manifest.Arcade() {
		t.Fatalf("arcade game: %+v %v", f, err)
	}
	want("after an arcade game", 3, 1, 1, 0)
	c.do("GET", "/api/v1/games", nil, 200, &list)
	for _, g := range list {
		if g["arcade"] != (g["key"] == f.GameID || g["key"] == "custom:"+f.GameID) {
			t.Errorf("%v: arcade %v", g["key"], g["arcade"])
		}
	}

	// Taken out by a parent, a game stays out when its next version arrives.
	c.do("POST", "/api/v1/locks", obj{"kind": "game-group", "id": both}, 200, nil)
	c.do("PUT", "/api/v1/game-groups/"+both, obj{"name": "All", "autoAddArcade": true, "autoAddEducation": true, "games": []obj{}}, 200, nil)
	next := change(learning, version, `"version": "`+strings.Repeat("9", len(m.Version))+`"`)
	if v, err := a.Deps.Games.Add(t.Context(), next, ""); err != nil || v.Version == m.Version {
		t.Fatalf("next version: %+v %v", v, err)
	}
	want("after a new version", 0, 1, 1, 0)
}
