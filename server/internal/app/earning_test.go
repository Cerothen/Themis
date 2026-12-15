package app

import (
	"testing"
	"time"
)

func TestEarningSettings(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	_, bearer := enroll(t, srv, admin)
	_, kid := do(t, admin, "POST", srv.URL+"/api/v1/children", map[string]any{"name": "Ada", "grade": "3"}, nil)
	url := srv.URL + "/api/v1/children/" + kid["id"].(string) + "/earning"

	code, e := do(t, admin, "GET", url, nil, nil)
	if code != 200 || e["minutesPerCorrect"].(float64) != 1 || len(e["questionTypes"].([]any)) != 11 {
		t.Fatalf("defaults: %d %v", code, e)
	}
	bad := map[string]any{"minutesPerCorrect": 2, "maxMinutesPerBlock": 20, "skipsPerWindow": 1, "skipWindowMinutes": 30,
		"minSecondsPerQuestion": 4, "bankable": true, "questionTypes": []map[string]any{{"type": "arithmetic", "weight": 3}, {"type": "arithmetic", "weight": 1}}}
	if code, _ := do(t, admin, "PUT", url, bad, nil); code != 422 {
		t.Fatalf("duplicate type must fail: %d", code)
	}
	bad["questionTypes"] = []map[string]any{{"type": "arithmetic", "weight": 3}, {"type": "fractions", "weight": 1}}
	if code, e = do(t, admin, "PUT", url, bad, nil); code != 200 || e["bankable"] != true || len(e["questionTypes"].([]any)) != 2 {
		t.Fatalf("save: %d %v", code, e)
	}
	bad["minutesPerCorrect"] = 0.3
	if code, _ := do(t, admin, "PUT", url, bad, nil); code != 422 {
		t.Fatalf("0.3 min must fail: %d", code)
	}
	bad["minutesPerCorrect"] = 0.25
	if code, e = do(t, admin, "PUT", url, bad, nil); code != 200 || e["minutesPerCorrect"].(float64) != 0.25 {
		t.Fatalf("quarter minute: %d %v", code, e)
	}
	_, b0 := do(t, client(t), "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	if e0 := b0["children"].([]any)[0].(map[string]any)["earning"].(map[string]any); e0["seconds_per_correct"].(float64) != 15 || e0["minutes_per_correct"].(float64) != 1 {
		t.Fatalf("bundle seconds: %v", e0)
	}
	bad["minutesPerCorrect"] = 2
	do(t, admin, "PUT", url, bad, nil)
	_, b := do(t, client(t), "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	earn := b["children"].([]any)[0].(map[string]any)["earning"].(map[string]any)
	qt := earn["question_types"].(map[string]any)
	if earn["grade"] != "3" || earn["minutes_per_correct"].(float64) != 2 || qt["arithmetic"].(float64) != 3 || qt["patterns"] != nil {
		t.Fatalf("bundle earning: %v", earn)
	}
}

func TestLearningReport(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	_, bearer := enroll(t, srv, admin)
	_, kid := do(t, admin, "POST", srv.URL+"/api/v1/children", map[string]any{"name": "Ada", "grade": "3"}, nil)
	id := kid["id"].(string)
	at := "2026-12-15T10:00:00Z"
	attempts := []map[string]any{
		{"child_id": id, "device_seq": 1, "type": "arithmetic", "grade": "3", "seed": 7, "prompt": "3 + 4 = ?", "expected": "7", "given": "7", "outcome": "correct", "credited_seconds": 60, "answer_ms": 4000, "answered_at": at},
		{"child_id": id, "device_seq": 2, "type": "arithmetic", "grade": "3", "seed": 8, "prompt": "9 − 5 = ?", "expected": "4", "given": "5", "outcome": "wrong", "credited_seconds": 0, "answer_ms": 2000, "answered_at": at},
		{"child_id": id, "device_seq": 3, "type": "patterns", "grade": "3", "seed": 9, "prompt": "2, 4, ?, 8", "expected": "6", "outcome": "skipped", "answered_at": at},
		{"child_id": "gone", "device_seq": 4, "type": "patterns", "grade": "3", "seed": 9, "prompt": "x", "expected": "6", "outcome": "skipped", "answered_at": at},
	}
	for i := 0; i < 2; i++ { // the second upload is a resend and changes nothing
		if code, out := do(t, client(t), "POST", srv.URL+"/api/device/v1/events", map[string]any{"ledger": []any{}, "attempts": attempts}, bearer); code != 200 {
			t.Fatalf("upload: %d %v", code, out)
		}
	}
	_, list := do(t, admin, "GET", srv.URL+"/api/v1/children/"+id+"/questions/attempts", nil, nil)
	if n := len(list["items"].([]any)); n != 3 {
		t.Fatalf("attempts: %d %v", n, list)
	}
	_, rep := do(t, admin, "GET", srv.URL+"/api/v1/reports/learning?days=30", nil, nil)
	rows := rep["items"].([]any)
	arith := rows[0].(map[string]any)
	if len(rows) != 2 || arith["answered"].(float64) != 2 || arith["correct"].(float64) != 1 || arith["earnedSeconds"].(float64) != 60 || arith["avgAnswerMs"].(float64) != 3000 {
		t.Fatalf("report: %v", rows)
	}
	if p := rows[1].(map[string]any); p["skipped"].(float64) != 1 || p["answered"].(float64) != 0 {
		t.Fatalf("skips: %v", p)
	}
}

func TestUsageReport(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	_, bearer := enroll(t, srv, admin)
	_, kid := do(t, admin, "POST", srv.URL+"/api/v1/children", map[string]any{"name": "Ada"}, nil)
	id := kid["id"].(string)
	today := time.Now().Format("2006-01-02")
	send := func(game, read int) {
		usage := []map[string]any{
			{"day": today, "child_id": id, "package": "com.game", "seconds": game},
			{"day": today, "child_id": id, "package": "com.read", "seconds": read},
		}
		if code, out := do(t, client(t), "POST", srv.URL+"/api/device/v1/events", map[string]any{"ledger": []any{}, "usage": usage}, bearer); code != 200 {
			t.Fatalf("upload: %d %v", code, out)
		}
	}
	send(600, 120)
	send(900, 60) // totals only grow: com.read stays 120
	_, rep := do(t, admin, "GET", srv.URL+"/api/v1/reports/usage?days=7", nil, nil)
	days := rep["days"].([]any)
	apps := rep["apps"].([]any)
	if len(days) != 1 || days[0].(map[string]any)["seconds"].(float64) != 1020 || apps[0].(map[string]any)["package"] != "com.game" {
		t.Fatalf("report: %v", rep)
	}
}

func TestWebHistory(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	_, bearer := enroll(t, srv, admin)
	_, kid := do(t, admin, "POST", srv.URL+"/api/v1/children", map[string]any{"name": "Ada"}, nil)
	id := kid["id"].(string)
	now := time.Now().UTC()
	web := []map[string]any{
		{"child_id": id, "device_seq": 10, "url": "www.Example.com/a", "browser": "com.android.chrome", "visited_at": now.Add(-time.Hour).Format(time.RFC3339)},
		{"child_id": id, "device_seq": 11, "url": "https://example.com/b?x=1", "visited_at": now.Add(-time.Minute).Format(time.RFC3339)},
		{"child_id": id, "device_seq": 12, "url": "kids.org", "visited_at": now.Format(time.RFC3339)},
	}
	for i := 0; i < 2; i++ {
		if code, out := do(t, client(t), "POST", srv.URL+"/api/device/v1/events", map[string]any{"ledger": []any{}, "web": web}, bearer); code != 200 {
			t.Fatalf("upload: %d %v", code, out)
		}
	}
	_, h := do(t, admin, "GET", srv.URL+"/api/v1/reports/web?child="+id, nil, nil)
	visits, hosts := h["visits"].([]any), h["hosts"].([]any)
	if len(visits) != 3 || visits[0].(map[string]any)["host"] != "kids.org" || hosts[0].(map[string]any)["host"] != "example.com" || hosts[0].(map[string]any)["visits"].(float64) != 2 {
		t.Fatalf("history: %v", h)
	}
	_, h = do(t, admin, "GET", srv.URL+"/api/v1/reports/web?host=kids.org", nil, nil)
	if len(h["visits"].([]any)) != 1 {
		t.Fatalf("host filter: %v", h)
	}
}

func TestDeviceNow(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	deviceID, bearer := enroll(t, srv, admin)
	_, kid := do(t, admin, "POST", srv.URL+"/api/v1/children", map[string]any{"name": "Ada"}, nil)
	do(t, client(t), "PUT", srv.URL+"/api/device/v1/apps", map[string]any{"apps": []map[string]any{{"package": "com.game", "label": "Game", "launchable": true}}}, bearer)
	if code, out := do(t, client(t), "PUT", srv.URL+"/api/device/v1/now", map[string]any{"childId": kid["id"], "state": "limited", "remainingSeconds": 1200, "package": "com.game"}, bearer); code != 204 {
		t.Fatalf("now: %d %v", code, out)
	}
	if code, _ := do(t, client(t), "PUT", srv.URL+"/api/device/v1/now", map[string]any{"state": "sleeping"}, bearer); code != 422 {
		t.Fatal("bad state must fail")
	}
	_, list := do(t, admin, "GET", srv.URL+"/api/v1/devices", nil, nil)
	d := list["items"].([]any)[0].(map[string]any)
	now := d["now"].(map[string]any)
	if d["id"] != deviceID || now["childId"] != kid["id"] || now["remainingSeconds"].(float64) != 1200 || now["appLabel"] != "Game" {
		t.Fatalf("device now: %v", d)
	}
	// Removing the child keeps the report without a child.
	do(t, admin, "DELETE", srv.URL+"/api/v1/children/"+kid["id"].(string), nil, nil)
	_, list = do(t, admin, "GET", srv.URL+"/api/v1/devices", nil, nil)
	if now := list["items"].([]any)[0].(map[string]any)["now"].(map[string]any); now["childId"] != nil {
		t.Fatalf("child kept: %v", now)
	}
}

func TestTierDropAlert(t *testing.T) {
	srv, a := newTestApp(t, nil)
	admin := client(t)
	do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil)
	deviceID, bearer := enroll(t, srv, admin)
	for _, tier := range []string{"accessibility", "accessibility", "usage_access", "device_owner"} {
		do(t, client(t), "POST", srv.URL+"/api/device/v1/checkin", map[string]any{"controlTier": tier}, bearer)
	}
	var n int
	if err := a.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE action = 'device.tier_dropped' AND target = ?`, deviceID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("tier drops logged: %d %v", n, err)
	}
}
