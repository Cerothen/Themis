package app

import (
	"bytes"
	"io"
	"net/http"
	"os"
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
}
