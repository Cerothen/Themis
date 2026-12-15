package app

import "testing"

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
	if code != 200 || e["minutesPerCorrect"].(float64) != 1 || len(e["questionTypes"].([]any)) != 5 {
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
	_, b := do(t, client(t), "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	earn := b["children"].([]any)[0].(map[string]any)["earning"].(map[string]any)
	qt := earn["question_types"].(map[string]any)
	if earn["grade"] != "3" || earn["minutes_per_correct"].(float64) != 2 || qt["arithmetic"].(float64) != 3 || qt["patterns"] != nil {
		t.Fatalf("bundle earning: %v", earn)
	}
}
