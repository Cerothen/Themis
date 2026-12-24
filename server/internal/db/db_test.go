package db

import (
	"context"
	"testing"

	"github.com/pressly/goose/v3"

	"github.com/Cerothen/themis/server/migrations"
)

// Software groups that were allowed follow the schedule after the update; nothing else changes.
func TestAllowedSoftwareFollowsTheSchedule(t *testing.T) {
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
	if _, err := p.UpTo(ctx, 14); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO policy (id, name, kind) VALUES ('p', 'Kids', 'child')`,
		`INSERT INTO software_group (id, name, os) VALUES ('a', 'A', 'android'), ('b', 'B', 'android'), ('c', 'C', 'android')`,
		`INSERT INTO domain_group (id, name) VALUES ('d', 'D')`,
		`INSERT INTO policy_item (policy_id, kind, position, software_group_id, action, limit_minutes) VALUES ('p', 'software', 0, 'a', 'allow', 0), ('p', 'software', 1, 'b', 'deny', 0), ('p', 'software', 2, 'c', 'limit', 20)`,
		`INSERT INTO policy_item (policy_id, kind, position, domain_group_id, action) VALUES ('p', 'domain', 0, 'd', 'allow')`,
	} {
		if _, err := d.Exec(q); err != nil {
			t.Fatal(q, err)
		}
	}
	check := func(want string) {
		t.Helper()
		var got string
		if err := d.QueryRow(`SELECT group_concat(kind || ':' || action || ':' || limit_minutes, ' ' ORDER BY kind, position) FROM policy_item`).Scan(&got); err != nil || got != want {
			t.Errorf("got %q (%v), want %q", got, err, want)
		}
	}
	if _, err := p.UpTo(ctx, 15); err != nil {
		t.Fatal(err)
	}
	check("domain:allow:0 software:schedule:0 software:deny:0 software:limit:20")
	if _, err := d.Exec(`UPDATE policy_item SET action = 'allow' WHERE software_group_id = 'b'`); err != nil {
		t.Error("always must still be possible:", err)
	}
	if _, err := p.DownTo(ctx, 14); err != nil {
		t.Fatal(err)
	}
	check("domain:allow:0 software:allow:0 software:allow:0 software:limit:20")
}
