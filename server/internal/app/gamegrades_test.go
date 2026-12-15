package app

import "testing"

func TestGameGrades(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	_, bearer := enroll(t, srv, admin)
	url := srv.URL + "/api/v1/game-grades"
	_, all := do(t, admin, "GET", url, nil, nil)
	if n := len(all["items"].([]any)); n != 25*10 {
		t.Fatalf("matrix size %d", n)
	}
	if code, _ := do(t, admin, "PUT", url, map[string]any{"items": []any{map[string]any{"type": "nope", "grade": "1", "enabled": true, "weight": 1, "levelShift": 0}}}, nil); code != 422 {
		t.Fatalf("unknown type: %d", code)
	}
	if code, _ := do(t, admin, "PUT", url, map[string]any{"items": []any{map[string]any{"type": "cannon", "grade": "3", "enabled": true, "weight": 1, "levelShift": 3}}}, nil); code != 422 {
		t.Fatalf("shift out of range: %d", code)
	}
	cells := []any{
		map[string]any{"type": "cannon", "grade": "3", "enabled": false, "weight": 1, "levelShift": 0},
		map[string]any{"type": "balance", "grade": "5", "enabled": true, "weight": 3, "levelShift": -1},
	}
	if code, _ := do(t, admin, "PUT", url, map[string]any{"items": cells}, nil); code != 200 {
		t.Fatalf("set: %d", code)
	}
	_, bundle := do(t, client(t), "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	gg := bundle["game_grades"].([]any)
	if len(gg) != 2 {
		t.Fatalf("bundle game_grades: %v", gg)
	}
	// Back to defaults drops the cell.
	cells[1] = map[string]any{"type": "balance", "grade": "5", "enabled": true, "weight": 1, "levelShift": 0}
	do(t, admin, "PUT", url, map[string]any{"items": cells[1:]}, nil)
	_, bundle = do(t, client(t), "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	if len(bundle["game_grades"].([]any)) != 1 {
		t.Fatalf("after reset: %v", bundle["game_grades"])
	}
}
