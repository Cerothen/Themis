package app

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type tarFile struct {
	name, body string
	kind       byte
}

func makeTar(files ...tarFile) []byte {
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, f := range files {
		h := &tar.Header{Name: f.name, Mode: 0o644, Size: int64(len(f.body)), Typeflag: tar.TypeReg}
		if f.kind != 0 {
			h.Typeflag, h.Size, h.Linkname = f.kind, 0, "/etc/passwd"
		}
		w.WriteHeader(h)
		if f.kind == 0 {
			w.Write([]byte(f.body))
		}
	}
	w.Close()
	return buf.Bytes()
}

func manifest(version string, mutate func(map[string]any)) string {
	m := map[string]any{
		"specVersion": "1.0", "id": "pirate-fractions", "name": "Pirate Fractions", "version": version,
		"supportedGrades": []string{"G3", "G4"}, "ttsPolicy": "ALLOWED", "viewportPolicy": "SINGLE_SCREEN_LOCKED",
		"seedContract": map[string]any{"prng": "MULBERRY32"},
		"settingsSchema": []any{
			map[string]any{"key": "problemCount", "type": "INT_RANGE", "label": "Steps", "defaultValue": 1, "min": 1, "max": 5, "step": 1},
			map[string]any{"key": "mode", "type": "ENUM_SELECT", "label": "Focus", "defaultValue": "MIXED",
				"options": []any{map[string]any{"value": "MIXED", "label": "Mixed"}, map[string]any{"value": "ADD", "label": "Add"}}},
			map[string]any{"key": "words", "type": "STRING_LIST", "label": "Words", "defaultValue": []string{}},
		},
	}
	if mutate != nil {
		mutate(m)
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func raw(t *testing.T, c *http.Client, method, url, ctype string, body []byte, hdr map[string]string) (int, []byte, http.Header) {
	t.Helper()
	req, _ := http.NewRequest(method, url, bytes.NewReader(body))
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, b, res.Header
}

func TestCustomGames(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil)
	up := func(b []byte) (int, map[string]any) {
		code, body, _ := raw(t, admin, "POST", srv.URL+"/api/v1/custom-games", "application/x-tar", b, nil)
		var out map[string]any
		_ = json.Unmarshal(body, &out)
		return code, out
	}
	good := makeTar(tarFile{name: "pirate/manifest.json", body: manifest("1.0.0", nil)}, tarFile{name: "pirate/index.html", body: "<html><head><title>x</title></head><body></body></html>"},
		tarFile{name: "pirate/game.js", body: "window.MDM={init(){}}"})

	for name, bad := range map[string][]byte{
		"tar slip":      makeTar(tarFile{name: "manifest.json", body: manifest("1.0.0", nil)}, tarFile{name: "index.html", body: "x"}, tarFile{name: "../evil.js", body: "x"}),
		"symlink":       makeTar(tarFile{name: "manifest.json", body: manifest("1.0.0", nil)}, tarFile{name: "index.html", body: "x"}, tarFile{name: "a", kind: tar.TypeSymlink}),
		"no index":      makeTar(tarFile{name: "manifest.json", body: manifest("1.0.0", nil)}),
		"bad grade":     makeTar(tarFile{name: "manifest.json", body: manifest("1.0.0", func(m map[string]any) { m["supportedGrades"] = []string{"G9"} })}, tarFile{name: "index.html", body: "x"}),
		"bad default":   makeTar(tarFile{name: "manifest.json", body: manifest("1.0.0", func(m map[string]any) { m["settingsSchema"].([]any)[0].(map[string]any)["defaultValue"] = 9 })}, tarFile{name: "index.html", body: "x"}),
		"scroll young":  makeTar(tarFile{name: "manifest.json", body: manifest("1.0.0", func(m map[string]any) { m["viewportPolicy"] = "SCROLLABLE_PASSAGE_G4_PLUS" })}, tarFile{name: "index.html", body: "x"}),
		"not a tar":     []byte("hello"),
		"two wrappers":  makeTar(tarFile{name: "a/manifest.json", body: manifest("1.0.0", nil)}, tarFile{name: "b/index.html", body: "x"}),
		"absolute path": makeTar(tarFile{name: "manifest.json", body: manifest("1.0.0", nil)}, tarFile{name: "index.html", body: "x"}, tarFile{name: "/etc/x", body: "x"}),
	} {
		if code, out := up(bad); code != 422 {
			t.Errorf("%s: want 422, got %d %v", name, code, out)
		}
	}

	code, v := up(good)
	sum := sha256.Sum256(good)
	if code != 201 || v["packageHash"] != hex.EncodeToString(sum[:]) || v["files"] != 3.0 {
		t.Fatalf("upload: %d %v", code, v)
	}
	if code, _ := up(good); code != 201 {
		t.Fatalf("same bytes again: %d", code)
	}
	changed := makeTar(tarFile{name: "manifest.json", body: manifest("1.0.0", nil)}, tarFile{name: "index.html", body: "<p>other</p>"})
	if code, _ := up(changed); code != 409 {
		t.Fatalf("same version, other bytes: %d", code)
	}

	// Custom games appear on the grades page, marked custom, supported only in their package's grades.
	_, gg := do(t, admin, "GET", srv.URL+"/api/v1/game-grades", nil, nil)
	var g3, g5 map[string]any
	for _, c := range gg["items"].([]any) {
		c := c.(map[string]any)
		if c["type"] == "custom:pirate-fractions" && c["grade"] == "3" {
			g3 = c
		}
		if c["type"] == "custom:pirate-fractions" && c["grade"] == "5" {
			g5 = c
		}
	}
	if g3 == nil || g3["source"] != "custom" || g3["label"] != "Pirate Fractions" || g3["supported"] != true || g5["supported"] != false {
		t.Fatalf("custom grade cells: %v %v", g3, g5)
	}
	if code, out := do(t, admin, "PUT", srv.URL+"/api/v1/game-grades", map[string]any{"items": []any{
		map[string]any{"type": "custom:pirate-fractions", "grade": "3", "enabled": true, "weight": 4, "levelShift": 0}}}, nil); code != 200 {
		t.Fatalf("set custom cell: %d %v", code, out)
	}
	if code, _ := do(t, admin, "PUT", srv.URL+"/api/v1/game-grades", map[string]any{"items": []any{
		map[string]any{"type": "custom:nope", "grade": "3", "enabled": false, "weight": 1, "levelShift": 0}}}, nil); code != 422 {
		t.Fatalf("unknown custom game: %d", code)
	}

	_, kid := do(t, admin, "POST", srv.URL+"/api/v1/children", map[string]any{"name": "Ada"}, nil)
	kidID := kid["id"].(string)
	if code, out := do(t, admin, "PUT", srv.URL+"/api/v1/children/"+kidID+"/custom-games", map[string]any{"items": []any{
		map[string]any{"gameId": "pirate-fractions", "weight": 3, "minSecondsPerPuzzle": 10, "settings": map[string]any{"mode": "NOPE"}}}}, nil); code != 422 {
		t.Fatalf("bad enum: %d %v", code, out)
	}
	code, out := do(t, admin, "PUT", srv.URL+"/api/v1/children/"+kidID+"/custom-games", map[string]any{"items": []any{
		map[string]any{"gameId": "pirate-fractions", "weight": 3, "minSecondsPerPuzzle": 12, "settings": map[string]any{"mode": "ADD", "words": []string{" ship ", ""}}}}}, nil)
	items, _ := out["items"].([]any)
	if code != 200 || len(items) != 1 {
		t.Fatalf("set: %d %v", code, out)
	}
	set := items[0].(map[string]any)["settings"].(map[string]any)
	if set["problemCount"] != 1.0 || set["mode"] != "ADD" || len(set["words"].([]any)) != 1 {
		t.Fatalf("defaults and cleanup: %v", set)
	}

	devID, bearer := enroll(t, srv, admin)
	do(t, admin, "PUT", srv.URL+"/api/v1/devices/"+devID+"/assignment", map[string]any{"childIds": []string{kidID}, "defaultChildId": kidID, "loginMode": "default_child"}, nil)
	_, bundle := do(t, client(t), "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	pk, _ := bundle["custom_games"].([]any)
	if len(pk) != 1 || pk[0].(map[string]any)["package_hash"] != v["packageHash"] {
		t.Fatalf("bundle packages: %v", bundle["custom_games"])
	}
	var childGames []any
	for _, c := range bundle["children"].([]any) {
		if c.(map[string]any)["id"] == kidID {
			childGames, _ = c.(map[string]any)["custom_games"].([]any)
		}
	}
	if len(childGames) != 1 || childGames[0].(map[string]any)["min_seconds"] != 12.0 {
		t.Fatalf("bundle child games: %v", childGames)
	}
	// Custom games sit in the earning question mix like built-in games: in by default, out when
	// the mix leaves them out, and the mix weight is what the tablet gets.
	if _, e := do(t, admin, "GET", srv.URL+"/api/v1/children/"+kidID+"/earning", nil, nil); !strings.Contains(fmt.Sprint(e["questionTypes"]), "custom:pirate-fractions") {
		t.Fatalf("default mix lacks the custom game: %v", e["questionTypes"])
	}
	mix := map[string]any{"minutesPerCorrect": 1, "maxMinutesPerBlock": 30, "skipsPerWindow": 3, "skipWindowMinutes": 60, "minSecondsPerQuestion": 3, "bankable": false,
		"questionTypes": []map[string]any{{"type": "arithmetic", "weight": 1}, {"type": "custom:pirate-fractions", "weight": 7}}}
	if code, e := do(t, admin, "PUT", srv.URL+"/api/v1/children/"+kidID+"/earning", mix, nil); code != 200 {
		t.Fatalf("mix with custom game: %d %v", code, e)
	}
	_, bundle = do(t, client(t), "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	for _, c := range bundle["children"].([]any) {
		if c.(map[string]any)["id"] == kidID {
			childGames, _ = c.(map[string]any)["custom_games"].([]any)
		}
	}
	if len(childGames) != 1 || childGames[0].(map[string]any)["weight"] != 7.0 {
		t.Fatalf("mix weight in bundle: %v", childGames)
	}
	mix["questionTypes"] = []map[string]any{{"type": "custom:nope", "weight": 1}}
	if code, _ := do(t, admin, "PUT", srv.URL+"/api/v1/children/"+kidID+"/earning", mix, nil); code != 422 {
		t.Fatalf("unknown custom game in mix: %d", code)
	}

	code, pkg, _ := raw(t, client(t), "GET", srv.URL+"/api/device/v1/custom-games/pirate-fractions/versions/1.0.0/package", "", nil, bearer)
	if code != 200 || !bytes.Equal(pkg, good) {
		t.Fatalf("download: %d %d bytes", code, len(pkg))
	}

	sess := map[string]any{"id": "s1", "childId": kidID, "gameId": "pirate-fractions", "version": "1.0.0", "packageHash": v["packageHash"], "grade": "G3",
		"seed": "18446744073709551615", "settings": set, "replayStateJson": `{"answer":3}`, "passed": true, "awardedSeconds": 60, "playedAt": "2026-12-15T10:00:00Z"}
	wrong := map[string]any{}
	for k, x := range sess {
		wrong[k] = x
	}
	wrong["id"], wrong["packageHash"] = "s2", strings.Repeat("0", 64)
	_, st := do(t, client(t), "POST", srv.URL+"/api/device/v1/custom-games/sessions", map[string]any{"items": []any{sess, sess, wrong}}, bearer)
	if st["stored"] != 1.0 {
		t.Fatalf("sessions stored: %v", st)
	}
	_, list := do(t, admin, "GET", srv.URL+"/api/v1/custom-games/sessions?child="+kidID, nil, nil)
	if it, _ := list["items"].([]any); len(it) != 1 || it[0].(map[string]any)["seed"] != "18446744073709551615" {
		t.Fatalf("session list: %v", list)
	}
	if code, _ := do(t, admin, "DELETE", srv.URL+"/api/v1/custom-games/pirate-fractions/versions/1.0.0", nil, nil); code != 409 {
		t.Fatalf("referenced version must stay: %d", code)
	}

	// Replay: signed link, CSP naming only the replay path, bridge injected into index.html.
	_, link := do(t, admin, "POST", srv.URL+"/api/v1/custom-games/pirate-fractions/versions/1.0.0/replay-url", nil, nil)
	u := link["url"].(string)
	code, page, h := raw(t, client(t), "GET", srv.URL+u, "", nil, nil)
	csp := h.Get("Content-Security-Policy")
	if code != 200 || !strings.Contains(string(page), `<head><script src="__themis_host.js"></script><title>`) ||
		!strings.Contains(csp, "script-src "+srv.URL+"/api/replay-assets/;") || !strings.Contains(csp, "connect-src 'none'") {
		t.Fatalf("replay page: %d %s %s", code, page, csp)
	}
	if code, js, _ := raw(t, client(t), "GET", srv.URL+strings.Replace(u, "index.html", "game.js", 1), "", nil, nil); code != 200 || string(js) != "window.MDM={init(){}}" {
		t.Fatalf("asset: %d %s", code, js)
	}
	if code, _, _ := raw(t, client(t), "GET", srv.URL+strings.Replace(u, "index.html", "__themis_host.js", 1), "", nil, nil); code != 200 {
		t.Fatalf("bridge: %d", code)
	}
	tampered := strings.Replace(u, "1.0.0/", "1.0.1/", 1)
	if code, _, _ := raw(t, client(t), "GET", srv.URL+tampered, "", nil, nil); code != 403 {
		t.Fatalf("tampered link: %d", code)
	}
	if code, _, _ := raw(t, client(t), "GET", srv.URL+strings.Replace(u, "index.html", "..%2f..%2fmanifest.json", 1), "", nil, nil); code != 404 {
		t.Fatalf("traversal: %d", code)
	}

	// An unused version can be deleted.
	v2 := makeTar(tarFile{name: "manifest.json", body: manifest("1.1.0", nil)}, tarFile{name: "index.html", body: "x"})
	if code, _ := up(v2); code != 201 {
		t.Fatal("v2")
	}
	if code, _ := do(t, admin, "DELETE", srv.URL+"/api/v1/custom-games/pirate-fractions/versions/1.1.0", nil, nil); code != 204 {
		t.Fatalf("delete unused: %d", code)
	}
}
