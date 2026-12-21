package app

import (
	"strings"
	"testing"
	"time"

	"github.com/Cerothen/themis/server/internal/games"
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
	if _, err := a.DB.Exec(`INSERT INTO question_attempt (id, child_id, device_id, device_seq, type, grade, seed, prompt, expected, given, outcome, arcade, credited_seconds, answer_ms, answered_at)
		VALUES ('tz', ?, ?, 990, 'add', 1, 1, '', '', '', 'correct', 0, 60, 10, '2026-03-11T02:00:00.000Z')`, child, devID); err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct{ tz, day string }{{"America/Toronto", "2026-03-10"}, {"UTC", "2026-03-11"}} {
		var r struct{ Days []struct{ Day string } }
		c.do("GET", "/api/v1/reports/learning?childId="+child+"&from="+x.day+"&to="+x.day+"&tz="+x.tz, nil, 200, &r)
		if len(r.Days) != 1 || r.Days[0].Day != x.day {
			t.Errorf("learning in %s: %+v, want %s", x.tz, r.Days, x.day)
		}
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
	c.do("PUT", "/api/v1/games/"+id, obj{"name": "Hop", "settings": obj{"hops": 99}}, 422, nil)
	c.do("PUT", "/api/v1/games/"+id, obj{"name": "Hop", "settings": obj{"hops": 5, "showTicks": true}}, 200, nil)
	var saved string
	if err := a.DB.QueryRow(`SELECT settings_json FROM game WHERE id = ?`, id).Scan(&saved); err != nil || saved != `{"hops":5}` {
		t.Fatalf("stored %s (%v), want only what differs from the defaults", saved, err)
	}
	b, err := games.BundleGames(t.Context(), a.DB)
	if err != nil || len(b) != 1 || b[0].Settings["hops"] != 5.0 || b[0].Settings["tries"] != "3" {
		t.Fatalf("bundle: %+v %v", b, err)
	}
}
