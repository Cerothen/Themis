package app

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"testing"
)

func TestLocationRingMessageAndAvatar(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	deviceID, bearer := enroll(t, srv, admin)
	dev := srv.URL + "/api/v1/devices/" + deviceID

	// Location: the newest fix wins; an older one is ignored.
	loc := srv.URL + "/api/device/v1/location"
	if code, _ := do(t, client(t), "POST", loc, map[string]any{"lat": 43.65, "lon": -79.38, "accuracyM": 20, "provider": "passive", "at": "2026-12-15T13:00:00Z"}, bearer); code != 204 {
		t.Fatalf("location: %d", code)
	}
	do(t, client(t), "POST", loc, map[string]any{"lat": 1, "lon": 1, "at": "2026-12-15T12:00:00Z"}, bearer)
	if code, _ := do(t, client(t), "POST", loc, map[string]any{"lat": 91, "lon": 1, "at": "2026-12-15T12:00:00Z"}, bearer); code != 422 {
		t.Fatalf("bad latitude: %d", code)
	}
	_, d := do(t, admin, "GET", dev, nil, nil)
	l, _ := d["location"].(map[string]any)
	if l == nil || l["lat"].(float64) != 43.65 || l["accuracyM"].(float64) != 20 {
		t.Fatalf("device location: %v", d["location"])
	}

	// Ring and message commands.
	for _, k := range []string{"ring", "stop_ring", "locate"} {
		if code, _ := do(t, admin, "POST", dev+"/commands", map[string]any{"kind": k}, nil); code != 201 {
			t.Fatalf("%s: %d", k, code)
		}
	}
	if code, _ := do(t, admin, "POST", dev+"/commands", map[string]any{"kind": "message", "payload": map[string]any{"title": ""}}, nil); code != 422 {
		t.Fatalf("empty message: %d", code)
	}
	if code, _ := do(t, admin, "POST", dev+"/commands", map[string]any{"kind": "message", "payload": map[string]any{"title": "Dinner", "body": "Come down", "fullScreen": true}}, nil); code != 201 {
		t.Fatalf("message: %d", code)
	}

	// Profile picture: a wide JPEG becomes a 256 x 256 PNG, listed on the child and in the bundle.
	_, kid := do(t, admin, "POST", srv.URL+"/api/v1/children", map[string]any{"name": "Ada"}, nil)
	kidID := kid["id"].(string)
	src := image.NewRGBA(image.Rect(0, 0, 400, 300))
	for x := 0; x < 400; x++ {
		for y := 0; y < 300; y++ {
			src.Set(x, y, color.RGBA{uint8(x), uint8(y), 99, 255})
		}
	}
	var jb bytes.Buffer
	_ = jpeg.Encode(&jb, src, nil)
	put := func(body []byte) int {
		req, _ := http.NewRequest("PUT", srv.URL+"/api/v1/children/"+kidID+"/avatar", bytes.NewReader(body))
		req.Header.Set("Content-Type", "image/jpeg")
		res, err := admin.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if code := put([]byte("not an image")); code != 422 {
		t.Fatalf("junk avatar: %d", code)
	}
	if code := put(jb.Bytes()); code != 200 {
		t.Fatalf("avatar: %d", code)
	}
	_, c := do(t, admin, "GET", srv.URL+"/api/v1/children/"+kidID, nil, nil)
	if c["avatar"] == nil || c["avatar"] == "" {
		t.Fatalf("child avatar hash: %v", c)
	}
	_, bundle := do(t, client(t), "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	if got := bundle["children"].([]any)[0].(map[string]any)["avatar"]; got != c["avatar"] {
		t.Fatalf("bundle avatar: %v", got)
	}
	req, _ := http.NewRequest("GET", srv.URL+"/api/device/v1/children/"+kidID+"/avatar", nil)
	for k, v := range bearer {
		req.Header.Set(k, v)
	}
	res, err := client(t).Do(req)
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("device avatar: %v %v", err, res)
	}
	img, err := png.Decode(res.Body)
	res.Body.Close()
	if err != nil || img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
		t.Fatalf("avatar png: %v %v", err, img)
	}
	if code, _ := do(t, admin, "DELETE", srv.URL+"/api/v1/children/"+kidID+"/avatar", nil, nil); code != 204 {
		t.Fatalf("delete avatar: %d", code)
	}
}
