package backup

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Cerothen/themis/server/internal/db"
)

func TestEncryptedRoundTripAndPrune(t *testing.T) {
	ctx, src := context.Background(), t.TempDir()
	d, err := db.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := db.Migrate(ctx, d); err != nil {
		t.Fatal(err)
	}
	var name string
	for i := range 3 {
		if name, _, err = WriteFile(ctx, d, src, "pass phrase", false, time.Date(2026, 1, 1+i, 0, 0, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
	}
	if err := Prune(src, 1); err != nil {
		t.Fatal(err)
	}
	left, _ := os.ReadDir(filepath.Join(src, Dir))
	if len(left) != 1 || left[0].Name() != name {
		t.Fatalf("after prune: %v", left)
	}
	open := func(pass string) error {
		f, err := os.Open(filepath.Join(src, Dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		r, err := Decrypt(f, pass)
		if err != nil {
			return err
		}
		_, err = Restore(r, filepath.Join(t.TempDir(), "data"), false)
		return err
	}
	if err := open("pass phrase"); err != nil {
		t.Fatal(err)
	}
	if open("wrong") == nil || open("") == nil {
		t.Fatal("opened without the passphrase")
	}
}
