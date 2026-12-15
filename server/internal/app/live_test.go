package app

import (
	"bytes"
	"io"
	"net/http"
	"testing"
)

func TestLiveShare(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	deviceID, bearer := enroll(t, srv, admin)
	frameURL := srv.URL + "/api/v1/devices/" + deviceID + "/live/frame"
	if code, _ := do(t, admin, "GET", frameURL, nil, nil); code != 404 {
		t.Fatalf("frame before sharing: %d", code)
	}
	send := func(img []byte) map[string]any {
		req, _ := http.NewRequest("POST", srv.URL+"/api/device/v1/live/frame", bytes.NewReader(img))
		req.Header.Set("Content-Type", "image/jpeg")
		req.Header.Set("Authorization", bearer["Authorization"])
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = jsonDecode(res.Body, &out)
		if res.StatusCode != 200 {
			t.Fatalf("send: %d %v", res.StatusCode, out)
		}
		return out
	}
	if out := send([]byte("frame1")); out["keepSharing"] != true {
		t.Fatalf("first frame: %v", out)
	}
	send([]byte("frame2"))
	res, err := admin.Get(frameURL)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || string(got) != "frame2" {
		t.Fatalf("view: %d %q", res.StatusCode, got)
	}
	// Devices can't read frames.
	if code, _ := do(t, client(t), "GET", frameURL, nil, bearer); code != 401 && code != 403 {
		t.Fatalf("device read frames: %d", code)
	}
	req, _ := http.NewRequest("DELETE", srv.URL+"/api/device/v1/live/frame", nil)
	req.Header.Set("Authorization", bearer["Authorization"])
	if res, _ := http.DefaultClient.Do(req); res.StatusCode != 204 {
		t.Fatalf("stop: %d", res.StatusCode)
	}
	if code, _ := do(t, admin, "GET", frameURL, nil, nil); code != 404 {
		t.Fatalf("frame kept after stop: %d", code)
	}
}
