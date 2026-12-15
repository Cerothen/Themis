package db

import (
	"context"
	"testing"

	"github.com/pressly/goose/v3"

	"github.com/Cerothen/themis/server/migrations"
)

// Data written in the JSON-list layout of migration 3 survives the move to related tables.
func TestRelationsMigrationKeepsData(t *testing.T) {
	ctx := context.Background()
	d, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	p, err := goose.NewProvider(goose.DialectSQLite3, d, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 3); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO guardian (id, display_name, role) VALUES ('g1', 'P', 'admin')`,
		`INSERT INTO device (id, name, public_key) VALUES ('d1', 'Tab', x'00')`,
		`INSERT INTO child (id, name) VALUES ('c1', 'Ada')`,
		`INSERT INTO app_group (id, child_id, name, packages_json) VALUES ('a1', NULL, 'Games', '["com.game","org.puzzle"]')`,
		`INSERT INTO schedule (id, child_id, name, windows_json) VALUES ('s1', 'c1', 'School', '[{"days":31,"start":"15:00","end":"17:00","mode":"fixed","limit_minutes":60,"scope":"group","group_id":"a1","allow_earning":false,"allow_bank":false,"lock_status_bar":false},{"days":31,"start":"20:00","end":"07:00","mode":"no_access","limit_minutes":0,"scope":"device","allow_earning":false,"allow_bank":false,"lock_status_bar":true}]')`,
		`INSERT INTO always_allowed (child_id, package_name) VALUES ('', 'com.school'), ('c1', 'com.reader'), ('gone', 'x')`,
		`INSERT INTO device_assignment (device_id, login_mode, default_child_id, child_ids_json) VALUES ('d1', 'ask', 'c1', '["c1","gone"]')`,
		`INSERT INTO time_ledger (id, child_id, device_id, kind, seconds, occurred_at, device_seq) VALUES ('l1', 'c1', 'd1', 'used', 60, '2026-12-14T20:00:00.000Z', 1)`,
		`INSERT INTO enrollment_token (id, token_hash, created_by, expires_at, device_id) VALUES ('e1', x'01', 'g1', '2026-12-15T00:00:00Z', 'd1')`,
		`INSERT INTO device_command (id, device_id, kind, created_by) VALUES ('m1', 'd1', 'lock', 'g1')`,
	} {
		if _, err := d.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{
		`SELECT count(*) FROM schedule_window WHERE schedule_id = 's1'`:                       2,
		`SELECT count(*) FROM schedule_window WHERE group_id = 'a1' AND limit_minutes = 60`:   1,
		`SELECT count(*) FROM schedule_window WHERE lock_status_bar = 1 AND group_id IS NULL`: 1,
		`SELECT count(*) FROM app_group_member WHERE group_id = 'a1'`:                         2,
		`SELECT count(*) FROM always_allowed WHERE child_id IS NULL`:                          1,
		`SELECT count(*) FROM always_allowed`:                                                 2,
		`SELECT count(*) FROM device_assignment_child`:                                        1,
		`SELECT count(*) FROM time_ledger`:                                                    1,
		`SELECT count(*) FROM enrollment_token WHERE created_by = 'g1' AND device_id = 'd1'`:  1,
		`SELECT count(*) FROM device_command WHERE created_by = 'g1'`:                         1,
	}
	for q, want := range counts {
		var n int
		if err := d.QueryRowContext(ctx, q).Scan(&n); err != nil || n != want {
			t.Errorf("%s = %d (%v), want %d", q, n, err, want)
		}
	}
	// The relations hold: a used group can't go, a deleted guardian leaves history behind.
	if _, err := d.ExecContext(ctx, `DELETE FROM app_group WHERE id = 'a1'`); err == nil {
		t.Error("deleting a group used by a window should fail")
	}
	if _, err := d.ExecContext(ctx, `DELETE FROM guardian WHERE id = 'g1'`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ExecContext(ctx, `DELETE FROM child WHERE id = 'c1'`); err != nil {
		t.Fatalf("deleting a child should cascade: %v", err)
	}
	var left int
	d.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM schedule_window) + (SELECT count(*) FROM time_ledger) + (SELECT count(*) FROM device_assignment_child)`).Scan(&left)
	if left != 0 {
		t.Errorf("child rows left after delete: %d", left)
	}
	rows, err := d.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	if rows.Next() {
		t.Error("foreign key violations found")
	}
	rows.Close()
}
