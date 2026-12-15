package app

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
)

func manifestV2(id string, mutate func(map[string]any)) string {
	m := map[string]any{
		"specVersion": "2.0", "id": id, "name": "Aether", "version": "1.0.0", "description": "Reference game",
		"supportedGrades": []string{"G3"}, "curriculumStrands": []string{"MATH_NUMBER"}, "viewportPolicy": "SINGLE_SCREEN_LOCKED",
		"orientation": "PORTRAIT", "minSecondsPerPuzzle": 25, "preloadAssets": []string{"./assets/Hero.svg"},
		"hostChrome": map[string]any{"showSkip": false, "showMute": true, "showPause": true},
		"settingsSchema": []any{map[string]any{"key": "difficulty", "type": "ENUM_SELECT", "label": "Difficulty", "defaultValue": "NORMAL",
			"options": []any{map[string]any{"value": "NORMAL", "label": "Normal"}, map[string]any{"value": "HARD", "label": "Hard"}}}},
	}
	if mutate != nil {
		mutate(m)
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func TestCustomGamesV2(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil)
	up := func(b []byte) (int, map[string]any) {
		code, body, _ := raw(t, admin, "POST", srv.URL+"/api/v1/custom-games", "application/x-tar", b, nil)
		var out map[string]any
		_ = json.Unmarshal(body, &out)
		return code, out
	}
	html := `<html><head><link rel="stylesheet" href="./styles.css"><script src="game.js"></script></head><body></body></html>`
	pkg := func(mf, index, css string) []byte {
		return makeTar(tarFile{name: "manifest.json", body: mf}, tarFile{name: "index.html", body: index}, tarFile{name: "game.js", body: "window.MDM={}"},
			tarFile{name: "styles.css", body: css}, tarFile{name: "assets/Hero.svg", body: "<svg/>"})
	}
	for name, bad := range map[string][]byte{
		"wrong case":     pkg(manifestV2("aether", nil), html, `body{background:url(assets/hero.svg)}`),
		"missing file":   pkg(manifestV2("aether", nil), html, `body{background:url(./assets/nope.png)}`),
		"absolute":       pkg(manifestV2("aether", nil), `<script src="/game.js"></script>`, ""),
		"cdn":            pkg(manifestV2("aether", nil), `<script src="https://cdn.example/x.js"></script>`, ""),
		"preload case":   pkg(manifestV2("aether", func(m map[string]any) { m["preloadAssets"] = []string{"assets/hero.svg"} }), html, ""),
		"no description": pkg(manifestV2("aether", func(m map[string]any) { delete(m, "description") }), html, ""),
		"old tts value":  pkg(manifestV2("aether", func(m map[string]any) { m["ttsPolicy"] = "DISABLED_READING_TEST" }), html, ""),
		"bad seed mode":  pkg(manifestV2("aether", func(m map[string]any) { m["seedContract"] = map[string]any{"seedMode": "SOMETIMES"} }), html, ""),
		"spec 3":         pkg(manifestV2("aether", func(m map[string]any) { m["specVersion"] = "3.0" }), html, ""),
	} {
		if code, out := up(bad); code != 422 {
			t.Errorf("%s: want 422, got %d %v", name, code, out)
		}
	}
	good := pkg(manifestV2("aether", nil), html, `body{background:url("./assets/Hero.svg")}`)
	// Wrapped in a .zip: stored and hashed as the .tar inside.
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	w, _ := zw.Create("aether.tar")
	w.Write(good)
	zw.Close()
	code, v := up(zb.Bytes())
	sum := sha256.Sum256(good)
	if code != 201 || v["packageHash"] != hex.EncodeToString(sum[:]) {
		t.Fatalf("zip upload: %d %v", code, v)
	}
	mf := v["manifest"].(map[string]any)
	if mf["ttsPolicy"] != "ALLOWED" || mf["seedContract"].(map[string]any)["seedMode"] != "NONE" || mf["graphicsBackend"] != "CANVAS_2D" {
		t.Fatalf("defaults: %v", mf)
	}
	// An arcade game: accepted, but never part of the earning mix.
	arcade := pkg(manifestV2("blaster", func(m map[string]any) { m["curriculumStrands"] = []string{"ARCADE_REWARD"} }), html, "")
	if code, out := up(arcade); code != 201 {
		t.Fatalf("arcade: %d %v", code, out)
	}
	_, kid := do(t, admin, "POST", srv.URL+"/api/v1/children", map[string]any{"name": "Ada", "grade": "3", "reducedMotion": true}, nil)
	kidID, _ := kid["id"].(string)
	if kid["reducedMotion"] != true {
		t.Fatalf("accessibility: %v", kid)
	}
	_, earn := do(t, admin, "GET", srv.URL+"/api/v1/children/"+kidID+"/earning", nil, nil)
	for _, q := range earn["questionTypes"].([]any) {
		if q.(map[string]any)["type"] == "custom:blaster" {
			t.Fatalf("arcade game in the earning mix: %v", earn)
		}
	}
	devID, bearer := enroll(t, srv, admin)
	do(t, admin, "PUT", srv.URL+"/api/v1/devices/"+devID+"/assignment", map[string]any{"childIds": []string{kidID}, "defaultChildId": kidID, "loginMode": "default_child"}, nil)
	_, rules := do(t, client(t), "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	var sawArcade, sawAether bool
	for _, p := range rules["custom_games"].([]any) {
		m := p.(map[string]any)
		switch m["game_id"] {
		case "blaster":
			sawArcade = m["arcade"] == true
		case "aether":
			sawAether = m["orientation"] == "PORTRAIT" && m["show_skip"] == false && m["show_mute"] == true && m["seed_mode"] == "NONE"
		}
	}
	child := rules["children"].([]any)[0].(map[string]any)
	if !sawArcade || !sawAether || child["accessibility"].(map[string]any)["reduced_motion"] != true {
		t.Fatalf("bundle: %v / %v", rules["custom_games"], child["accessibility"])
	}
	// The package's minSecondsPerPuzzle is the per-child default.
	_, cg := do(t, admin, "GET", srv.URL+"/api/v1/children/"+kidID+"/custom-games", nil, nil)
	for _, it := range cg["items"].([]any) {
		if m := it.(map[string]any); m["gameId"] == "aether" && m["minSecondsPerPuzzle"].(float64) != 25 {
			t.Fatalf("min seconds default: %v", m)
		}
	}
	// Saved state: shared by the child's devices, newest save wins, a guardian can reset it.
	st := srv.URL + "/api/device/v1/custom-games/aether/state?child=" + kidID
	if code, _ := do(t, client(t), "GET", st, nil, bearer); code != 404 {
		t.Fatalf("no state yet: %d", code)
	}
	if code, out := do(t, client(t), "PUT", st, map[string]any{"state": `{"level":3}`, "updatedAt": "2099-01-01T10:00:00Z"}, bearer); code != 204 {
		t.Fatalf("save: %d %v", code, out)
	}
	do(t, client(t), "PUT", st, map[string]any{"state": `{"level":1}`, "updatedAt": "2099-01-01T09:00:00Z"}, bearer)
	if _, out := do(t, client(t), "GET", st, nil, bearer); out["state"] != `{"level":3}` {
		t.Fatalf("newest wins: %v", out)
	}
	if code, _ := do(t, client(t), "PUT", st, map[string]any{"state": `not json`, "updatedAt": "2099-01-01T11:00:00Z"}, bearer); code != 422 {
		t.Fatalf("bad state: %d", code)
	}
	if code, _ := do(t, admin, "DELETE", srv.URL+"/api/v1/children/"+kidID+"/custom-games/aether/state", nil, nil); code != 204 {
		t.Fatalf("reset: %d", code)
	}
	// Sessions keep the graded result.
	sess := map[string]any{"id": "s1", "childId": kidID, "gameId": "aether", "version": "1.0.0", "packageHash": hex.EncodeToString(sum[:]), "grade": "G3",
		"seed": "42", "settings": map[string]any{}, "replayStateJson": `{"passed":true}`, "passed": true, "awardedSeconds": 60, "playedAt": "2099-01-01T10:00:00Z",
		"score": 850, "maxScore": 1000, "stars": 3, "durationMs": 38400, "telemetry": map[string]any{"nodesCharged": 3}}
	if code, out := do(t, client(t), "POST", srv.URL+"/api/device/v1/custom-games/sessions", map[string]any{"items": []any{sess}}, bearer); code >= 300 || out["stored"] != 1.0 {
		t.Fatalf("session: %d %v", code, out)
	}
	_, list := do(t, admin, "GET", srv.URL+"/api/v1/custom-games/sessions?game=aether", nil, nil)
	got := list["items"].([]any)[0].(map[string]any)
	if got["score"] != 850.0 || got["stars"] != 3.0 || got["telemetry"].(map[string]any)["nodesCharged"] != 3.0 {
		t.Fatalf("graded session: %v", got)
	}
}
