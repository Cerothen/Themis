package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Cerothen/themis/server/internal/devices"
)

func TestScreenshots(t *testing.T) {
	srv, a := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	deviceID, bearer := enroll(t, srv, admin)
	_, cmd := do(t, admin, "POST", srv.URL+"/api/v1/devices/"+deviceID+"/commands", map[string]any{"kind": "screenshot"}, nil)

	upload := func(ct string, body []byte) (int, map[string]any) {
		req, _ := http.NewRequest("POST", srv.URL+"/api/device/v1/screenshots?command="+cmd["id"].(string), bytes.NewReader(body))
		req.Header.Set("Content-Type", ct)
		req.Header.Set("Authorization", bearer["Authorization"])
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = jsonDecode(res.Body, &out)
		return res.StatusCode, out
	}
	if code, _ := upload("text/plain", []byte("x")); code != 415 {
		t.Fatalf("wrong type must fail: %d", code)
	}
	img := []byte("\xff\xd8\xff\xe0fake-jpeg")
	code, sh := upload("image/jpeg", img)
	if code != 201 || sh["commandId"] != cmd["id"] || sh["requestedBy"] == nil || sh["deviceId"] != deviceID {
		t.Fatalf("upload: %d %v", code, sh)
	}
	// Guardians only: the device token cannot list.
	if code, _ := do(t, client(t), "GET", srv.URL+"/api/v1/screenshots", nil, bearer); code != 401 && code != 403 {
		t.Fatalf("device listed screenshots: %d", code)
	}
	code, list := do(t, admin, "GET", srv.URL+"/api/v1/screenshots?device="+deviceID, nil, nil)
	if code != 200 || len(list["items"].([]any)) != 1 {
		t.Fatalf("list: %d %v", code, list)
	}
	res, err := admin.Get(srv.URL + "/api/v1/screenshots/" + sh["id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/jpeg" || !bytes.Equal(got, img) {
		t.Fatalf("image: %d %q %q", res.StatusCode, res.Header.Get("Content-Type"), got)
	}

	// Past the retention period both row and file go.
	later := &devices.Service{DB: a.DB, Now: func() time.Time { return time.Now().Add(devices.Retention + time.Hour) }}
	n, err := later.PruneScreenshots(context.Background(), a.Cfg.DataDir)
	if err != nil || n != 1 {
		t.Fatalf("prune: %d %v", n, err)
	}
	if _, err := os.Stat(filepath.Join(a.Cfg.DataDir, "media", "screenshots", sh["id"].(string))); !os.IsNotExist(err) {
		t.Fatal("file kept after prune")
	}
	if code, _ := do(t, admin, "GET", srv.URL+"/api/v1/screenshots/"+sh["id"].(string), nil, nil); code != 404 {
		t.Fatalf("pruned shot still served: %d", code)
	}
}

func jsonDecode(r io.Reader, v any) error { return json.NewDecoder(r).Decode(v) }
