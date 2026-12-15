package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Cerothen/themis/server/internal/db"
)

func TestRoundTrip(t *testing.T) {
	src := t.TempDir()
	d, err := db.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO child (id, name) VALUES ('c1', 'Ada')`); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(src, "secret.key"), []byte("k"), 0o600)
	os.MkdirAll(filepath.Join(src, "media", "screenshots"), 0o700)
	os.WriteFile(filepath.Join(src, "media", "screenshots", "s1"), []byte("png"), 0o600)

	var buf bytes.Buffer
	if err := Write(context.Background(), d, src, &buf, false); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "data")
	if _, err := Restore(bytes.NewReader(buf.Bytes()), dst, false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "secret.key")); string(b) != "k" {
		t.Fatal("secret.key not restored")
	}
	if _, err := os.Stat(filepath.Join(dst, "media", "screenshots", "s1")); err == nil {
		t.Fatal("screenshots restored without media")
	}
	r, err := db.Open(dst)
	if err != nil {
		t.Fatal(err)
	}
	var name string
	if err := r.QueryRow(`SELECT name FROM child WHERE id = 'c1'`).Scan(&name); err != nil || name != "Ada" {
		t.Fatalf("child: %q %v", name, err)
	}
	r.Close()

	if _, err := Restore(bytes.NewReader(buf.Bytes()), dst, false); err != ErrNotEmpty {
		t.Fatalf("restore over data: %v", err)
	}
	moved, err := Restore(bytes.NewReader(buf.Bytes()), dst, true)
	if err != nil || moved == "" {
		t.Fatalf("forced restore: %q %v", moved, err)
	}
	if _, err := os.Stat(filepath.Join(moved, db.FileName)); err != nil || filepath.Dir(moved) != dst {
		t.Fatalf("old data not kept inside the data directory: %s", moved)
	}
	// A failed forced restore puts the old files back.
	if _, err := Restore(bytes.NewReader([]byte("junk")), dst, true); err == nil {
		t.Fatal("accepted junk")
	}
	if _, err := os.Stat(filepath.Join(dst, db.FileName)); err != nil {
		t.Fatal("failed restore lost the data")
	}
}

func TestRejectsUnsafePaths(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	m := []byte(`{"format":1}`)
	tw.WriteHeader(&tar.Header{Name: manifestName, Mode: 0o600, Size: int64(len(m))})
	tw.Write(m)
	tw.WriteHeader(&tar.Header{Name: "../evil", Mode: 0o600, Size: 1})
	tw.Write([]byte("x"))
	tw.Close()
	gz.Close()
	if _, err := Restore(&buf, filepath.Join(t.TempDir(), "d"), false); err == nil {
		t.Fatal("accepted ../evil")
	}
}
