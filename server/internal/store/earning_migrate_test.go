package store_test

import (
	"context"
	"testing"

	"github.com/pressly/goose/v3"

	"github.com/Cerothen/themis/server/internal/db"
	"github.com/Cerothen/themis/server/migrations"
)

// A profile's multiplier goes into its time per right answer.
func TestUpdateKeepsWhatAnAnswerEarns(t *testing.T) {
	ctx := context.Background()
	d, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	up, err := goose.NewProvider(goose.DialectSQLite3, d, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := up.UpTo(ctx, 18); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		id       string
		sec, pct int
	}{{"same", 45, 100}, {"double", 60, 200}, {"half", 120, 50}, {"most", 3600, 200}, {"least", 15, 25}} {
		if _, err := d.ExecContext(ctx, `INSERT INTO earning (id, name, seconds_per_correct, time_multiplier_pct) VALUES (?1, ?1, ?2, ?3)`, c.id, c.sec, c.pct); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := up.Up(ctx); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]int{"same": 45, "double": 120, "half": 60, "most": 3600, "least": 15} {
		var got int
		if err := d.QueryRowContext(ctx, `SELECT seconds_per_correct FROM earning WHERE id = ?`, id).Scan(&got); err != nil || got != want {
			t.Errorf("%s: %d s, want %d (%v)", id, got, want, err)
		}
	}
	if _, err := up.DownTo(ctx, 17); err != nil {
		t.Errorf("back: %v", err)
	}
}
