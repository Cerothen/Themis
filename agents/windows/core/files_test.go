package core

import (
	"os"
	"path/filepath"
	"testing"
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
