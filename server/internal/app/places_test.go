package app

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// phase11 covers places and location, downloaded lists, file transfers and
// requests waiting on a parent.
func phase11(t *testing.T, a *App, c, dc *client, base, child, devID string) {
	t.Helper()
	create := func(path string, body obj) string {
		var out obj
		c.do("POST", "/api/v1/"+path, body, 201, &out)
		return out["id"].(string)
	}
	// A self-updating list reaches the device as a file named by its hash.
	src := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("0.0.0.0 ads.example.net\n"))
	}))
	t.Cleanup(src.Close)
	dom := create("domain-groups", with(meta("Ads"), "sourceUrl", src.URL, "sourceFormat", "hosts", "refreshHours", 24, "domains", []obj{}))
	var ref obj
	c.do("POST", "/api/v1/domain-groups/"+dom+"/refresh", nil, 200, &ref)
	// The test server's certificate is not trusted, so the fetch must fail and say so.
	if ref["error"] == nil {
		t.Fatalf("untrusted source accepted: %v", ref)
	}

	// A reachable source: routes only accept https, so point the row at a local
	// plain server to exercise the download.
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("0.0.0.0 ads.example.net\n"))
	}))
	t.Cleanup(plain.Close)
	if _, err := a.DB.Exec(`UPDATE domain_group SET source_url = ? WHERE id = ?`, plain.URL, dom); err != nil {
		t.Fatal(err)
	}
	ref = obj{}
	c.do("POST", "/api/v1/domain-groups/"+dom+"/refresh", nil, 200, &ref)
	if ref["domains"] != float64(1) {
		t.Fatalf("refresh: %v", ref)
	}
	var hash string
	if err := a.DB.QueryRow(`SELECT source_hash FROM domain_group WHERE id = ?`, dom).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if h := dc.do("GET", "/api/device/v1/lists/"+hash, nil, 200, nil); h.Get("X-Body") != "ads.example.net\n" {
		t.Fatalf("list: %q", h.Get("X-Body"))
	}

	// Location and place events.
	place := create("places", with(meta("Park"), "address", "", "lat", 43.6, "lon", -79.4, "radiusM", 150))
	var res obj
	now := time.Now().UTC().Format(time.RFC3339)
	dc.do("POST", "/api/device/v1/events", obj{"events": []obj{
		{"type": "location", "history": true, "at": now, "lat": 43.6, "lon": -79.4},
		{"type": "place", "childId": child, "placeId": place, "transition": "arrive", "at": now},
		{"type": "server_untrusted"},
		{"type": "time_request", "childId": child, "minutes": 15},
		{"type": "app_request", "childId": child, "package": "com.example.new", "label": "New"},
	}}, 200, &res)
	if res["accepted"] != float64(5) {
		t.Fatalf("events: %v", res)
	}
	h := c.do("GET", "/api/v1/devices/"+devID+"/locations", nil, 200, nil)
	if body := h.Get("X-Body"); !strings.Contains(body, `"lat":43.6`) || !strings.Contains(body, `"place":"Park"`) {
		t.Fatalf("history: %s", body)
	}

	// Requests: approving an app adds it to the chosen group and tells the device.
	var reqs struct {
		Time []obj `json:"time"`
		Apps []obj `json:"apps"`
	}
	c.do("GET", "/api/v1/requests", nil, 200, &reqs)
	if len(reqs.Apps) != 1 || len(reqs.Time) != 1 {
		t.Fatalf("requests: %+v", reqs)
	}
	group := create("software-groups", with(meta("Approved"), "os", "android", "packages", []obj{}))
	app := reqs.Apps[0]["id"].(string)
	c.do("POST", "/api/v1/requests/apps/"+app, obj{"approve": true}, 422, nil)
	c.do("POST", "/api/v1/requests/apps/"+app, obj{"approve": true, "softwareGroupId": group}, 204, nil)
	c.do("POST", "/api/v1/requests/apps/"+app, obj{"approve": false}, 404, nil)
	c.do("POST", "/api/v1/requests/time/"+reqs.Time[0]["id"].(string), obj{"approve": true, "minutes": 10}, 204, nil)
	h = c.do("GET", "/api/v1/software-groups/"+group, nil, 200, nil)
	if !strings.Contains(h.Get("X-Body"), "com.example.new") {
		t.Fatal("approved app not added")
	}

	// A file from the device, in two parts.
	var tr obj
	c.do("POST", "/api/v1/devices/"+devID+"/transfers", obj{"path": "../etc"}, 422, nil)
	c.do("POST", "/api/v1/devices/"+devID+"/transfers", obj{"path": "/sdcard/a.txt"}, 201, &tr)
	id := tr["id"].(string)
	put := func(offset string, data string, want int) {
		req, _ := http.NewRequest("PUT", base+"/api/device/v1/transfers/"+id+"?total=6&offset="+offset, strings.NewReader(data))
		req.Header.Set("Authorization", "Bearer "+dc.token)
		req.Header.Set("Content-Type", "application/octet-stream")
		r, err := dc.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		if r.StatusCode != want {
			b, _ := io.ReadAll(r.Body)
			t.Fatalf("chunk at %s: %d %s", offset, r.StatusCode, b)
		}
	}
	put("0", "abc", 200)
	put("0", "abc", 409)
	put("3", "def", 200)
	h = c.do("GET", "/api/v1/transfers/"+id+"/content", nil, 200, nil)
	if h.Get("X-Body") != "abcdef" {
		t.Fatalf("content: %q", h.Get("X-Body"))
	}

	// A file to the device.
	var buf bytes.Buffer
	m := multipart.NewWriter(&buf)
	_ = m.WriteField("path", "/sdcard/b.txt")
	f, _ := m.CreateFormFile("file", "b.txt")
	_, _ = f.Write([]byte("hello"))
	_ = m.Close()
	req, _ := http.NewRequest("POST", base+"/api/v1/devices/"+devID+"/uploads", &buf)
	req.Header.Set("Content-Type", m.FormDataContentType())
	up, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer up.Body.Close()
	if up.StatusCode != 201 {
		b, _ := io.ReadAll(up.Body)
		t.Fatalf("upload: %d %s", up.StatusCode, b)
	}
	var list []obj
	c.do("GET", "/api/v1/devices/"+devID+"/transfers", nil, 200, &list)
	got := ""
	for _, x := range list {
		if x["direction"] == "upload" {
			h = dc.do("GET", "/api/device/v1/transfers/"+x["id"].(string)+"?offset=0", nil, 200, nil)
			got = h.Get("X-Body")
		}
	}
	if got != "hello" {
		t.Fatalf("device got %q", got)
	}
	c.do("POST", "/api/v1/devices/"+devID+"/commands", obj{"kind": "file_list", "payload": obj{"path": "/sdcard"}}, 201, nil)
	c.do("POST", "/api/v1/devices/"+devID+"/commands", obj{"kind": "file_delete", "payload": obj{"path": "x"}}, 422, nil)
}
