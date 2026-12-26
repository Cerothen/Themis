package agents

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func zipOf(t *testing.T, names ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, n := range names {
		if _, err := z.Create(n); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestSystemOf(t *testing.T) {
	dmg := make([]byte, 2000)
	copy(dmg[len(dmg)-512:], "koly")
	for name, x := range map[string]struct {
		file []byte
		want string
	}{
		"apk":           {zipOf(t, "classes.dex", "AndroidManifest.xml"), "android"},
		"apk in a zip":  {zipOf(t, "checksums.txt", "app.APK"), "android"},
		"exe":           {[]byte("MZ and more"), "windows"},
		"exe in a zip":  {zipOf(t, "app.exe"), "windows"},
		"ipa":           {zipOf(t, "Payload/App.app/Info.plist"), "ios"},
		"pkg":           {[]byte("xar!..."), "macos"},
		"dmg":           {dmg, "macos"},
		"both in a zip": {zipOf(t, "app.exe", "app.apk"), ""},
		"other zip":     {zipOf(t, "notes.txt"), ""},
		"text":          {[]byte("hi"), ""},
		"one byte":      {[]byte("M"), ""},
	} {
		path := filepath.Join(t.TempDir(), "f")
		if err := os.WriteFile(path, x.file, 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := systemOf(path)
		if got != x.want || (x.want == "") != errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
}
