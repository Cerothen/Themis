package appid

import (
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestNames(t *testing.T) {
	dir := t.TempDir()
	open := func() *Store { return New(dir, "app.example", time.Now) }
	first, former, err := open().Get()
	if err != nil || len(former) != 0 || !regexp.MustCompile(`^app\.example\.uid[0-9a-f]{32}$`).MatchString(first.Package) {
		t.Fatalf("%+v %v %v", first, former, err)
	}
	if again, _, _ := open().Get(); again != first {
		t.Fatal("the name changed at a restart")
	}
	if _, err := open().Change("something", ""); !errors.Is(err, ErrWrong) {
		t.Fatal("changed without the right UUID", err)
	}
	second, err := open().Change(" "+strings.ToUpper(first.UUID), "")
	if err != nil || second.Package == first.Package {
		t.Fatal(second, err)
	}
	if ok, err := open().Knows(first.Package); err != nil || !ok {
		t.Fatal("devices with the old name are forgotten", err)
	}
	if ok, _ := open().Knows("app.example.other"); ok {
		t.Fatal("knows a foreign name")
	}
	if _, err := open().Change(second.UUID, "none"); !errors.Is(err, ErrUnknown) {
		t.Fatal(err)
	}
	if back, err := open().Change(second.UUID, first.UUID); err != nil || back != first {
		t.Fatal(back, err)
	}
	if now, former, _ := open().Get(); now != first || len(former) != 1 || former[0] != second {
		t.Fatal(now, former)
	}
	if _, _, err := New(t.TempDir(), "Not valid", time.Now).Get(); !errors.Is(err, ErrPrefix) {
		t.Fatal(err)
	}
}
