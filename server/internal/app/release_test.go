package app

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

// TestAppRelease covers the self-update endpoints. Set THEMIS_TEST_APK to a real APK to also
// check upload, metadata and download.
func TestAppRelease(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	_, bearer := enroll(t, srv, admin)
	if code, _ := do(t, client(t), "GET", srv.URL+"/api/device/v1/app/latest", nil, bearer); code != 404 {
		t.Fatalf("latest without a release: %d", code)
	}
	put := func(body []byte) (int, map[string]any) {
		req, _ := http.NewRequest("PUT", srv.URL+"/api/v1/downloads/apk", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/vnd.android.package-archive")
		res, err := admin.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = jsonDecode(res.Body, &out)
		return res.StatusCode, out
	}
	if res, err := http.Get(srv.URL + "/app"); err != nil || res.StatusCode != 404 {
		t.Fatalf("/app without a release: %v %v", res, err)
	}
	if code, _ := put([]byte("not an apk")); code != 422 {
		t.Fatalf("garbage upload: %d", code)
	}
	if _, st := do(t, admin, "GET", srv.URL+"/api/v1/downloads/apk", nil, nil); st["available"] != false {
		t.Fatalf("rejected upload left a file: %v", st)
	}

	path := os.Getenv("THEMIS_TEST_APK")
	if path == "" {
		t.Skip("THEMIS_TEST_APK not set")
	}
	apk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	code, st := put(apk)
	rel, _ := st["release"].(map[string]any)
	if code != 200 || rel == nil || rel["versionCode"].(float64) <= 0 {
		t.Fatalf("upload: %d %v", code, st)
	}
	_, latest := do(t, client(t), "GET", srv.URL+"/api/device/v1/app/latest", nil, bearer)
	if latest["sha256"] != rel["sha256"] {
		t.Fatalf("latest: %v", latest)
	}
	req, _ := http.NewRequest("GET", srv.URL+"/api/device/v1/app/apk", nil)
	req.Header.Set("Authorization", bearer["Authorization"])
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !bytes.Equal(got, apk) {
		t.Fatalf("download: %d bytes, want %d", len(got), len(apk))
	}

	// The public /app download needs no sign-in and supports ranges.
	res, err = http.Get(srv.URL + "/app")
	if err != nil {
		t.Fatal(err)
	}
	got, _ = io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !bytes.Equal(got, apk) || !strings.Contains(res.Header.Get("Content-Disposition"), fmt.Sprintf("app-%v.apk", rel["versionName"])) {
		t.Fatalf("/app: %d %q, %d bytes", res.StatusCode, res.Header.Get("Content-Disposition"), len(got))
	}
	req, _ = http.NewRequest("GET", srv.URL+"/app", nil)
	req.Header.Set("Range", "bytes=0-3")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	got, _ = io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 206 || !bytes.Equal(got, apk[:4]) {
		t.Fatalf("/app range: %d %d bytes", res.StatusCode, len(got))
	}
}

func TestApkLibraryInstall(t *testing.T) {
	srv, a := newTestApp(t, nil)
	dev := client(t)
	admin := client(t)
	do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil)
	deviceID, bearer := enroll(t, srv, admin)
	up := func(body []byte) (int, map[string]any) {
		req, _ := http.NewRequest("POST", srv.URL+"/api/v1/apks", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/vnd.android.package-archive")
		res, err := admin.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = jsonDecode(res.Body, &out)
		return res.StatusCode, out
	}
	if code, _ := up([]byte("not an apk")); code != 422 {
		t.Fatalf("garbage upload: %d", code)
	}
	cmds := srv.URL + "/api/v1/devices/" + deviceID + "/commands"
	if code, _ := do(t, admin, "POST", cmds, map[string]any{"kind": "install_app", "payload": map[string]any{"apkId": "nope"}}, nil); code != 422 {
		t.Fatalf("unknown apk: %d", code)
	}
	// Screen lock password: admin only, validated, never shown back, dropped once answered.
	if code, _ := do(t, admin, "POST", cmds, map[string]any{"kind": "set_lock_password", "payload": map[string]any{"password": "12"}}, nil); code != 422 {
		t.Fatalf("short password: %d", code)
	}
	code, lp := do(t, admin, "POST", cmds, map[string]any{"kind": "set_lock_password", "payload": map[string]any{"password": "2468"}}, nil)
	if code != 201 || fmt.Sprint(lp["payload"]) != "map[remove:false]" {
		t.Fatalf("set_lock_password: %d %v", code, lp)
	}
	_, pending := do(t, dev, "GET", srv.URL+"/api/device/v1/commands", nil, bearer)
	if !strings.Contains(fmt.Sprint(pending), "password:2468") {
		t.Fatalf("device should get the password: %v", pending)
	}
	if code, r := do(t, dev, "POST", srv.URL+"/api/device/v1/commands/"+lp["id"].(string)+"/ack", map[string]any{"ok": true}, bearer); code != 200 {
		t.Fatalf("ack: %d %v", code, r)
	}
	var stored string
	if err := a.DB.QueryRow(`SELECT payload_json FROM device_command WHERE id = ?`, lp["id"]).Scan(&stored); err != nil || strings.Contains(stored, "2468") {
		t.Fatalf("password kept after ack: %q %v", stored, err)
	}

	path := os.Getenv("THEMIS_TEST_APK")
	if path == "" {
		t.Skip("set THEMIS_TEST_APK to a real APK to test uploads")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	code, x := up(b)
	if code != 201 || x["package"] == "" || x["sha256"] == "" {
		t.Fatalf("upload: %d %v", code, x)
	}
	if code, again := up(b); code != 201 || again["id"] == x["id"] {
		t.Fatalf("re-upload replaces: %d %v", code, again)
	}
	_, list := do(t, admin, "GET", srv.URL+"/api/v1/apks", nil, nil)
	items := list["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("list: %v", list)
	}
	id := items[0].(map[string]any)["id"].(string)
	code, cmd := do(t, admin, "POST", cmds, map[string]any{"kind": "install_app", "payload": map[string]any{"apkId": id}}, nil)
	if p := cmd["payload"].(map[string]any); code != 201 || p["sha256"] != x["sha256"] || p["package"] != x["package"] {
		t.Fatalf("command: %d %v", code, cmd)
	}
	req, _ := http.NewRequest("GET", srv.URL+"/api/device/v1/apks/"+id, nil)
	req.Header.Set("Authorization", bearer["Authorization"])
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !bytes.Equal(got, b) {
		t.Fatalf("download: %d %d bytes", res.StatusCode, len(got))
	}
	if code, _ := do(t, admin, "DELETE", srv.URL+"/api/v1/apks/"+id, nil, nil); code != 204 {
		t.Fatalf("delete: %d", code)
	}
}
