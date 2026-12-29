package core

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// A child makes a folder of theirs a link to one that only the service may write to, and waits for
// a parent to copy or delete something there.
func TestNoChangesBehindALink(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	system, home := filepath.Join(root, "system"), filepath.Join(root, "home")
	for _, d := range []string{system, home} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(home, "pictures")
	if err := os.Symlink(system, link); err != nil {
		t.Skip(err)
	}
	for _, p := range []string{filepath.Join(link, "x.txt"), filepath.Join(link, "new", "x.txt")} {
		if direct(p) == nil {
			t.Errorf("%s is changed behind a link", p)
		}
	}
	// The link itself, a real folder and one that is still to be made.
	for _, p := range []string{link, filepath.Join(system, "x.txt"), filepath.Join(home, "a", "b", "x.txt")} {
		if err := direct(p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	if err := os.Remove(system); err != nil {
		t.Fatal(err)
	}
	if direct(filepath.Join(link, "x.txt")) == nil {
		t.Error("a link that leads nowhere is followed")
	}
}

func TestDrivePaths(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("drives are a matter of Windows")
	}
	a := &Agent{dir: `C:\ProgramData\agent-of-this-test`}
	for in, want := range map[string]string{
		"/C:": `C:\`, "C:": `C:\`, "/C:/": `C:\`, "C:/": `C:\`, "C:/..": `C:\`,
		"C:/test/Testing": `C:\test\Testing`, "/c:/test/Testing": `c:\test\Testing`,
		"C:.": "", "C:test": "", "//nas/share": "", "test": "", "C:/a:b": "", "/C:/ProgramData/agent-of-this-test/x": "",
	} {
		got, err := a.safe(in)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q, %v; want %q", in, got, err, want)
		}
	}
}

// Nobody who may only handle files takes the service's own ones away, not by the folder above them
// either, or puts another program in its place, which would run as the system.
func TestOwnFoldersStay(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &Agent{dir: filepath.Join(root, "data", "agent"), filesUntil: time.Now().Add(time.Hour)}
	if err := os.MkdirAll(a.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if self, err = filepath.EvalSymlinks(self); err != nil {
		t.Fatal(err)
	}
	try := func(kind, path string, want bool) {
		t.Helper()
		_, err := a.files(t.Context(), kind, payload{Path: filepath.ToSlash(path)})
		if (err == nil) != want {
			t.Errorf("%s %s: %v", kind, path, err)
		}
	}
	try("file_delete", filepath.Join(root, "data"), false)
	try("file_delete", root, false)
	try("file_delete", filepath.Join(root, "data", "agent"), false)
	try("file_mkdir", filepath.Join(filepath.Dir(self), "x"), false)
	try("file_put", self, false)
	try("file_delete", self, false)
	try("file_mkdir", filepath.Join(root, "data", "other"), true)
	try("file_delete", filepath.Join(root, "data", "other"), true)
	if _, err := os.Stat(filepath.Join(root, "data", "agent")); err != nil {
		t.Error(err)
	}
}
