package win

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// The way to call Windows that TestCallOnMovingStack proves, checked in the source, as the tests
// mostly run where there is no Windows.
func TestPointersForWindows(t *testing.T) {
	files, err := filepath.Glob("*_windows.go")
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	passes := regexp.MustCompile(`(?m)^(.*)\nfunc (\w+)\(.*args \.\.\.uintptr\)`)
	returns := regexp.MustCompile(`(?m)^func .*\buintptr \{ return uintptr\(unsafe\.Pointer`)
	n := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range passes.FindAllSubmatch(b, -1) {
			if n++; string(m[1]) != "//go:uintptrescapes" {
				t.Errorf("%s: %s passes pointers on to Windows without //go:uintptrescapes", f, m[2])
			}
		}
		if m := returns.Find(b); m != nil {
			t.Errorf("%s: nothing keeps alive what this points to: %s", f, m)
		}
	}
	if n < 3 {
		t.Errorf("found only %d functions that call Windows", n)
	}
}
