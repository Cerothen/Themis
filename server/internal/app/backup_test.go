package app

import (
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Cerothen/themis/server/internal/backup"
)

func TestBackupDownload(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	do(t, admin, "POST", srv.URL+"/api/v1/children", map[string]any{"name": "Ada"}, nil)
	if res, err := client(t).Get(srv.URL + "/api/v1/system/backup"); err != nil || res.StatusCode != 401 {
		t.Fatalf("anonymous backup: %v %v", res.StatusCode, err)
	}
	res, err := admin.Get(srv.URL + "/api/v1/system/backup")
	if err != nil || res.StatusCode != 200 || !strings.Contains(res.Header.Get("Content-Disposition"), ".tar.gz") {
		t.Fatalf("backup: %v %v", res.StatusCode, err)
	}
	defer res.Body.Close()
	dst := filepath.Join(t.TempDir(), "restored")
	if _, err := backup.Restore(res.Body, dst, false); err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, res.Body)
}
