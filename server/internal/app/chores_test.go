package app

import "testing"

func TestChores(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	deviceID, bearer := enroll(t, srv, admin)
	_, kid := do(t, admin, "POST", srv.URL+"/api/v1/children", map[string]any{"name": "Ada"}, nil)
	url := srv.URL + "/api/v1/children/" + kid["id"].(string) + "/chores"
	if code, _ := do(t, admin, "PUT", url, map[string]any{"items": []any{map[string]any{"name": "Dishes", "minutes": 0.3, "days": []int{}}}}, nil); code != 422 {
		t.Fatalf("bad minutes: %d", code)
	}
	code, set := do(t, admin, "PUT", url, map[string]any{"items": []any{
		map[string]any{"name": "Dishes", "minutes": 10, "days": []int{}},
		map[string]any{"name": "Bed", "minutes": 2.5, "days": []int{6, 7}},
	}}, nil)
	if code != 200 || len(set["items"].([]any)) != 2 {
		t.Fatalf("set: %d %v", code, set)
	}
	dishes := set["items"].([]any)[0].(map[string]any)
	// Saving again with the id keeps the chore; leaving one out deletes it.
	dishes["minutes"] = 15
	_, set2 := do(t, admin, "PUT", url, map[string]any{"items": []any{dishes}}, nil)
	if got := set2["items"].([]any); len(got) != 1 || got[0].(map[string]any)["id"] != dishes["id"] || got[0].(map[string]any)["minutes"].(float64) != 15 {
		t.Fatalf("update: %v", set2)
	}
	_, bundle := do(t, client(t), "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	ch := bundle["children"].([]any)[0].(map[string]any)["chores"].([]any)
	if len(ch) != 1 || ch[0].(map[string]any)["seconds"].(float64) != 900 {
		t.Fatalf("bundle chores: %v", ch)
	}

	doneURL := srv.URL + "/api/device/v1/chores/" + dishes["id"].(string) + "/done"
	body := map[string]any{"child_id": kid["id"], "day": "2026-12-15"}
	code, tick := do(t, client(t), "POST", doneURL, body, bearer)
	if code != 201 || tick["status"] != "pending" || tick["deviceId"] != deviceID {
		t.Fatalf("tick: %d %v", code, tick)
	}
	if _, again := do(t, client(t), "POST", doneURL, body, bearer); again["id"] != tick["id"] {
		t.Fatal("second tick the same day must return the first")
	}
	_, done := do(t, client(t), "GET", srv.URL+"/api/device/v1/chores/done?child_id="+kid["id"].(string)+"&day=2026-12-15", nil, bearer)
	if len(done["items"].([]any)) != 1 {
		t.Fatalf("done: %v", done)
	}
	_, list := do(t, admin, "GET", srv.URL+"/api/v1/chore-checks", nil, nil)
	if len(list["items"].([]any)) != 1 {
		t.Fatalf("pending: %v", list)
	}
	dec := srv.URL + "/api/v1/chore-checks/" + tick["id"].(string) + "/decision"
	if code, out := do(t, admin, "POST", dec, map[string]any{"approve": true}, nil); code != 200 || out["status"] != "approved" {
		t.Fatalf("approve: %d %v", code, out)
	}
	if code, _ := do(t, admin, "POST", dec, map[string]any{"approve": false}, nil); code != 409 {
		t.Fatalf("second decision: %d", code)
	}
	_, cmds := do(t, admin, "GET", srv.URL+"/api/v1/devices/"+deviceID+"/commands", nil, nil)
	found := false
	for _, c := range cmds["items"].([]any) {
		m := c.(map[string]any)
		if m["kind"] == "adjust_time" && m["payload"].(map[string]any)["seconds"].(float64) == 900 {
			found = true
		}
	}
	if !found {
		t.Fatalf("no bonus command: %v", cmds)
	}
}
