package games

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"io"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

var small = []file{{"index.html", []byte("<p>hi</p>")}, {"js/a.js", []byte("1")},
	{"manifest.json", []byte(`{"specVersion":"3.0","id":"hop","name":"Hop","version":"1","supportedGrades":["G1"]}`)}}

// small as a .tar.bz2 made with bzip2 1.0.8; Go only reads the format.
const smallBzip2 = "QlpoOTFBWSZTWZOoCM8AAPd/hM+AAEBQBf+VAMAJKm9330oIAIQIMAD5aQlTSTRhMCNNGgaaMRoBphBKTSYp6TQBoaAAaAAGglCU9T1DQBkNAAB6hpoAoCPOi5dJl/QBTKqAnuZpAQEaE84NbAcF94+QIAVpQYEBwIoMFIMDqYLnMBGMvB8FzFyG8J7u8zh00KiAKEACvr2slAI5gTBdTEdjpSwpnCUIagconGO0OVhJEFgkl9ywQc9rQeEUbBhFtqPkNAxOjJ6SdGECymm2cKnkoZZey38YPqOeYOdq8+FYzjKuGSOLBTr+RxZIA/dI0KJbGsmLgVvheG0lqVhZGW2xBXAV0H2lqB0J+kwIH8XckU4UJCTqAjPA"

func zipOf(t *testing.T, files ...file) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, f := range files {
		e, err := w.Create(f.name)
		if err != nil {
			t.Fatal(err)
		}
		e.Write(f.data)
	}
	w.Close()
	return buf.Bytes()
}

func compressed(t *testing.T, b []byte, open func(io.Writer) (io.WriteCloser, error)) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := open(&buf)
	if err != nil {
		t.Fatal(err)
	}
	w.Write(b)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func gz(w io.Writer) (io.WriteCloser, error) { return gzip.NewWriter(w), nil }

// However a game is packed, the same files are stored as the same package.
func TestArchiveFormats(t *testing.T) {
	plain, err := pack(small)
	if err != nil {
		t.Fatal(err)
	}
	wrapped := []file{}
	windows := []file{}
	for _, f := range small {
		wrapped = append(wrapped, file{"my-game/" + f.name, f.data})
		windows = append(windows, file{"my-game\\" + strings.ReplaceAll(f.name, "/", "\\"), f.data})
	}
	folder, _ := pack(wrapped)
	bz, _ := base64.StdEncoding.DecodeString(smallBzip2)
	gzipped := compressed(t, plain, gz)
	for name, b := range map[string][]byte{
		"tar": plain, "tar with a folder": folder, "tar.gz": gzipped, "tar.bz2": bz,
		"tar.zst": compressed(t, folder, func(w io.Writer) (io.WriteCloser, error) { return zstd.NewWriter(w) }),
		"tar.xz":  compressed(t, folder, func(w io.Writer) (io.WriteCloser, error) { return xz.NewWriter(w) }),
		"zip":     zipOf(t, small...), "zip with a folder": zipOf(t, wrapped...), "zip from old Windows": zipOf(t, windows...),
		"zip from a Mac":        zipOf(t, append(wrapped, file{"__MACOSX/my-game/._index.html", []byte("x")}, file{"my-game/.DS_Store", []byte("x")})...),
		"zip holding a tar":     zipOf(t, file{"game.tar", folder}),
		"zip holding a .tar.gz": zipOf(t, file{"dist/game.tar.gz", gzipped}, file{"__MACOSX/dist/._game.tar.gz", []byte("x")}),
	} {
		_, files, err := Unpack(b)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got, _ := pack(files); !bytes.Equal(got, plain) {
			t.Errorf("%s: stored as another package", name)
		}
	}
}

func TestArchiveRefused(t *testing.T) {
	link := func(typ byte, name string) []byte {
		var buf bytes.Buffer
		w := tar.NewWriter(&buf)
		w.WriteHeader(&tar.Header{Name: name, Linkname: "/etc/passwd", Typeflag: typ})
		w.Close()
		return buf.Bytes()
	}
	var ln bytes.Buffer
	zw := zip.NewWriter(&ln)
	h := &zip.FileHeader{Name: "index.html"}
	h.SetMode(0o777 | 1<<27) // a symbolic link
	e, _ := zw.CreateHeader(h)
	e.Write([]byte("/etc/passwd"))
	zw.Close()
	bomb := make([]byte, MaxPackage+1)
	nested := zipOf(t, small...)
	for range 3 {
		nested = zipOf(t, file{"game.zip", nested})
	}
	for want, b := range map[string][]byte{
		"not an archive":        []byte("Rar!\x1a\x07\x01\x00 is another format"),
		"no links":              link(tar.TypeSymlink, "index.html"),
		"no links or":           ln.Bytes(),
		"unsafe path":           zipOf(t, file{"../index.html", nil}),
		"unsafe path in":        zipOf(t, file{"..\\index.html", nil}),
		"larger than 20 MB":     compressed(t, bomb, gz),
		"more than 15 MB":       zipOf(t, file{"a.bin", bomb}),
		"damaged":               compressed(t, bytes.Repeat([]byte("abc"), 99), gz)[:20],
		"too many archives":     nested,
		"manifest.json is miss": zipOf(t, file{"index.html", nil}, file{"other.tar", nil}),
	} {
		if _, _, err := Unpack(b); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
}
