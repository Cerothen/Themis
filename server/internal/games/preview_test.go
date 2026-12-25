package games

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/Cerothen/themis/server/internal/store"
)

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	// The middle is red, so that a crop to it can be told.
	for y := range h {
		for x := range w {
			c := color.RGBA{B: 255, A: 255}
			if abs(2*x-w)*3 < 4*h && abs(2*y-h)*4 < 3*w {
				c = color.RGBA{R: 255, A: 255}
			}
			m.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func testStore(t *testing.T) *Store {
	t.Helper()
	d, err := store.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	s, err := New(d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func abs(n int) int { return max(n, -n) }

func TestPreviewKeepsTheMiddle(t *testing.T) {
	for _, size := range [][2]int{{800, 300}, {300, 800}, {640, 480}, {16, 16}} {
		b, err := previewJPEG(testPNG(t, size[0], size[1]))
		if err != nil {
			t.Fatal(size, err)
		}
		m, kind, err := image.Decode(bytes.NewReader(b))
		if err != nil || kind != "jpeg" || m.Bounds() != image.Rect(0, 0, previewWidth, previewHeight) {
			t.Fatal(size, kind, err)
		}
		for _, at := range [][2]int{{40, 40}, {440, 40}, {40, 320}, {440, 320}} {
			if r, _, blue, _ := m.At(at[0], at[1]).RGBA(); r < 0xc000 || blue > 0x4000 {
				t.Errorf("%v: the sides were kept", size)
				break
			}
		}
	}
	for _, bad := range [][]byte{nil, []byte("<svg/>"), testPNG(t, 8, 8)} {
		if _, err := previewJPEG(bad); err == nil {
			t.Error("took a bad picture")
		}
	}
}

func TestPreviews(t *testing.T) {
	s := testStore(t)
	ctx := t.Context()
	add := func(version, manifest string, files ...file) *Version {
		t.Helper()
		b, err := pack(append([]file{{"index.html", []byte("<html></html>")},
			{"manifest.json", []byte(`{"specVersion":"3.0","id":"hop","name":"Hop","version":"` + version + `","supportedGrades":["G1"]` + manifest + `}`)}}, files...))
		if err != nil {
			t.Fatal(err)
		}
		v, err := s.Add(ctx, b, "")
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	see := func(own bool, mark string) {
		t.Helper()
		l, err := s.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if l[0].PreviewOwn != own || l[0].Preview != mark && mark != "any" || mark == "any" && l[0].Preview == "" {
			t.Errorf("own %v, mark %q", l[0].PreviewOwn, l[0].Preview)
		}
		sent, err := BundleGames(ctx, s.DB)
		if err != nil || sent[0].Preview != l[0].Preview {
			t.Errorf("devices are told %q: %v", sent[0].Preview, err)
		}
		if b, err := s.Preview(ctx, "hop"); (err == nil) != (l[0].Preview != "") || err == nil && len(b) == 0 {
			t.Errorf("%d bytes, %v", len(b), err)
		}
	}
	if v := add("1", ""); len(v.Manifest.Notes) > 0 {
		t.Error(v.Manifest.Notes)
	}
	see(false, "")
	for i, m := range []string{`,"preview":"gone.png"`, `,"preview":"index.html"`, `,"preview":"../../x"`} {
		if v := add("2."+string(rune('0'+i)), m); len(v.Manifest.Notes) != 1 || !strings.HasPrefix(v.Manifest.Notes[0], "preview: ") {
			t.Errorf("%s: %v", m, v.Manifest.Notes)
		}
		see(false, "")
	}
	v := add("3", `,"preview":"art/p.png"`, file{"art/p.png", testPNG(t, 64, 48)})
	see(false, v.PackageHash)

	if err := s.SetPreview(ctx, "hop", testPNG(t, 100, 100)); err != nil {
		t.Fatal(err)
	}
	see(true, "any")
	add("4", "")
	see(true, "any")
	if err := s.SetPreview(ctx, "hop", []byte("no picture")); err == nil {
		t.Error("took a text file")
	}
	if err := s.SetPreview(ctx, "none", testPNG(t, 100, 100)); err != ErrNotFound {
		t.Error(err)
	}
	if err := s.ResetPreview(ctx, "hop"); err != nil {
		t.Fatal(err)
	}
	see(false, "")
}
