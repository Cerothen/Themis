package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A server's own name, logo and colour: seen without a sign-in, changed only with the
// permission, and sent to the devices.
func TestBranding(t *testing.T) {
	a, c := startWithAdmin(t)
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		a.Handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}
	d := enrolTablet(t, c)
	device := func() obj {
		var b obj
		d.do("GET", "/api/device/v1/bundle", nil, 200, &b)
		return b["device"].(obj)
	}
	if w := get("/api/v1/branding"); w.Code != 200 || !strings.Contains(w.Body.String(), `"name":"Themis"`) {
		t.Fatal("the product's own name without a sign-in", w.Code, w.Body)
	}
	if w := get("/app-icon"); w.Code != http.StatusFound || get("/api/v1/branding/logo").Code != 404 {
		t.Error("no logo yet", w.Code)
	}
	if device()["branding"] != nil {
		t.Error("devices hear nothing of the product's own name")
	}

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPut, "/api/v1/branding", strings.NewReader(`{"name":"x","shortName":"","color":"","loginText":""}`))
	r.Header.Set("Content-Type", "application/json")
	if a.Handler.ServeHTTP(w, r); w.Code != 401 {
		t.Error("changing it needs a sign-in", w.Code)
	}
	body := obj{"name": " Kids Table ", "shortName": "Kids", "color": "#e8590c", "loginText": "Ask Alex"}
	var b obj
	c.do("PUT", "/api/v1/branding", body, 200, &b)
	if b["name"] != "Kids Table" || b["ownName"] != "Themis" {
		t.Errorf("%v", b)
	}
	c.do("PUT", "/api/v1/branding", with(body, "color", "red"), 422, nil)

	wide := image.NewRGBA(image.Rect(0, 0, 200, 100))
	for i := range wide.Pix {
		wide.Pix[i] = 255
	}
	var pic bytes.Buffer
	_ = png.Encode(&pic, wide)
	c.raw("PUT", "/api/v1/branding/logo", "application/octet-stream", pic.Bytes(), 200)
	c.raw("PUT", "/api/v1/branding/logo", "application/octet-stream", []byte("<svg/>"), 422)
	icon := get("/app-icon")
	img, err := png.Decode(icon.Body)
	if err != nil || img.Bounds().Dx() != 512 || img.Bounds().Dy() != 512 {
		t.Fatal("the logo", err)
	}
	_, _, _, corner := img.At(5, 5).RGBA()
	if middle := color.NRGBAModel.Convert(img.At(256, 256)).(color.NRGBA); corner != 0 || middle.A != 255 {
		t.Error("a wide logo keeps its shape on a transparent square", corner, middle)
	}
	if m := get("/manifest.webmanifest").Body.String(); !strings.Contains(m, `"name":"Kids Table"`) || !strings.Contains(m, `"short_name":"Kids"`) || !strings.Contains(m, "branding/logo") {
		t.Error("manifest", m)
	}
	if x := device()["branding"].(obj); x["name"] != "Kids Table" || len(x["logo"].(string)) != 64 {
		t.Errorf("on devices: %v", x)
	}
	d.raw("GET", "/api/device/v1/logo", "", nil, 200)
	d.raw("GET", "/api/device/v1/branding/logo", "", nil, 200)
	d.raw("GET", "/api/device/v1/branding/wordmark", "", nil, 404)

	// The written name keeps its shape, and a background picture is used at once.
	c.raw("PUT", "/api/v1/branding/wordmark", "application/octet-stream", pic.Bytes(), 200)
	if img, err := png.Decode(get("/api/v1/branding/wordmark").Body); err != nil || img.Bounds().Dx() != 200 || img.Bounds().Dy() != 100 {
		t.Error("the wordmark", err)
	}
	c.raw("PUT", "/api/v1/branding/background", "application/octet-stream", pic.Bytes(), 200)
	c.do("GET", "/api/v1/branding", nil, 200, &b)
	x := device()["branding"].(obj)
	if b["background"] != "picture" || x["background"] != "picture" || x["picture"] != b["picture"] || x["wordmark"] != b["wordmark"] || x["color"] != "#e8590c" {
		t.Errorf("own pictures: %v, on devices: %v", b, x)
	}
	with(body, "color", "#e8590c") // the refused one from before
	c.do("PUT", "/api/v1/branding", with(body, "background", "stripes"), 422, nil)
	c.do("PUT", "/api/v1/branding", with(body, "background", "blocks"), 200, &b)
	if x = device()["branding"].(obj); b["background"] != "blocks" || x["background"] != "blocks" || x["picture"] != nil {
		t.Errorf("another background: %v", x)
	}
	c.do("PUT", "/api/v1/branding", with(body, "background", "picture"), 200, nil)
	c.do("DELETE", "/api/v1/branding/background", nil, 200, &b)
	if b["background"] != "hill" || b["picture"] != "" {
		t.Errorf("the background picture is gone: %v", b)
	}
	c.do("DELETE", "/api/v1/branding/wordmark", nil, 200, nil)

	c.do("DELETE", "/api/v1/branding/logo", nil, 200, &b)
	if b["logo"] != "" || get("/app-icon").Code != http.StatusFound {
		t.Error("the logo is gone", b)
	}
}
