package entity_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/store"
)

func open(t *testing.T, rows ...string) *sql.DB {
	t.Helper()
	d, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	for _, q := range rows {
		if _, err := d.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	return d
}

var fixture = []string{
	`INSERT INTO user (id, name, is_admin) VALUES ('u1', 'Pat', 1), ('u2', 'Sam', 0)`,
	`INSERT INTO child (id, name) VALUES ('c1', 'Ada'), ('c2', 'Bo')`,
	`INSERT INTO policy (id, name, kind) VALUES ('p1', 'Kids', 'child'), ('p2', 'Teens', 'child')`,
	`INSERT INTO policy_link (policy_id, child_id, position) VALUES ('p1', 'c1', 0), ('p1', 'c2', 0), ('p2', 'c2', 1)`,
	`INSERT INTO software_group (id, name, os) VALUES ('g1', 'Games', 'android')`,
	`INSERT INTO schedule (id, name) VALUES ('s1', 'School')`,
	`INSERT INTO earning (id, name) VALUES ('e1', 'Math')`,
	`UPDATE child SET earning_override_id = 'e1' WHERE id = 'c2'`,
	`INSERT INTO schedule_window (schedule_id, position, days_mask, start_local, end_local, mode, limit_minutes, earning_allowed, earning_id, software_group_id) VALUES ('s1', 0, 31, '15:00', '17:00', 'time_limited', 60, 1, 'e1', 'g1')`,
	`INSERT INTO policy_item (policy_id, kind, position, software_group_id, action) VALUES ('p1', 'software', 0, 'g1', 'deny'), ('p2', 'software', 0, 'g1', 'allow')`,
	`INSERT INTO policy_item (policy_id, kind, position, schedule_id) VALUES ('p1', 'schedule', 0, 's1')`,
	`INSERT INTO holiday (id, name, start_date, end_date, behavior) VALUES ('h1', 'Break', '2026-12-24', '2027-01-02', 'unlimited')`,
	`INSERT INTO schedule_holiday (schedule_id, holiday_id, position) VALUES ('s1', 'h1', 0)`,
}

func TestEveryKindHasATableAndValidRefs(t *testing.T) {
	d := open(t)
	for _, k := range entity.All() {
		if _, err := d.Exec("SELECT " + entity.MetaColumns + " FROM " + k.Table + " LIMIT 0"); err != nil {
			t.Errorf("%s: %v", k.ID, err)
		}
		for _, r := range k.Refs {
			if _, ok := entity.Get(r.Owner); !ok {
				t.Errorf("%s: unknown owner kind %s", k.ID, r.Owner)
			}
		}
		if _, err := entity.Usage(context.Background(), d, k.ID, "none"); err != nil {
			t.Errorf("%s usage query: %v", k.ID, err)
		}
	}
}

func TestUsage(t *testing.T) {
	d := open(t, fixture...)
	ctx := context.Background()
	uses, err := entity.Usage(ctx, d, "software-group", "g1")
	if err != nil {
		t.Fatal(err)
	}
	want := []entity.Use{{Kind: "policy", ID: "p1", Name: "Kids"}, {Kind: "policy", ID: "p2", Name: "Teens"}, {Kind: "schedule", ID: "s1", Name: "School"}}
	if len(uses) != len(want) {
		t.Fatalf("got %+v", uses)
	}
	for i := range want {
		if uses[i] != want[i] {
			t.Errorf("use %d: got %+v want %+v", i, uses[i], want[i])
		}
	}
	uses, _ = entity.Usage(ctx, d, "earning", "e1")
	if len(uses) != 2 || uses[0].Kind != "child" || uses[1].Kind != "schedule" {
		t.Errorf("earning usage: %+v", uses)
	}
	uses, _ = entity.Usage(ctx, d, "policy", "p1")
	if len(uses) != 2 {
		t.Errorf("policy usage: %+v", uses)
	}
}

func count(t *testing.T, d *sql.DB, q string) int {
	t.Helper()
	var n int
	if err := d.QueryRow(q).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestDeleteRemovesReferences(t *testing.T) {
	d := open(t, fixture...)
	ctx := context.Background()
	uses, err := entity.Delete(ctx, d, "software-group", "g1")
	if err != nil || len(uses) != 3 {
		t.Fatalf("delete: %v %+v", err, uses)
	}
	if n := count(t, d, `SELECT count(*) FROM policy_item WHERE kind = 'software'`); n != 0 {
		t.Errorf("%d software items left", n)
	}
	if n := count(t, d, `SELECT count(*) FROM schedule_window WHERE software_group_id IS NOT NULL`); n != 0 {
		t.Errorf("window still scoped to the deleted group")
	}

	// Deleting an Earning turns earning off on its windows and clears overrides.
	if _, err := entity.Delete(ctx, d, "earning", "e1"); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM schedule_window WHERE earning_allowed = 1 OR earning_id IS NOT NULL`); n != 0 {
		t.Error("window still earns")
	}
	if n := count(t, d, `SELECT count(*) FROM child WHERE earning_override_id IS NOT NULL`); n != 0 {
		t.Error("override still set")
	}

	if _, err := entity.Delete(ctx, d, "holiday", "h1"); err != nil {
		t.Fatal(err)
	}
	if _, err := entity.Delete(ctx, d, "schedule", "s1"); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM policy_item`); n != 0 {
		t.Errorf("%d items left", n)
	}
	if _, err := entity.Delete(ctx, d, "child", "c2"); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM policy_link WHERE child_id = 'c2'`); n != 0 {
		t.Error("links of deleted child remain")
	}
	if _, err := entity.Delete(ctx, d, "child", "nope"); !errors.Is(err, entity.ErrNotFound) {
		t.Errorf("missing item: %v", err)
	}
}

func TestProtectedDeletes(t *testing.T) {
	d := open(t, fixture...)
	ctx := context.Background()
	var def string
	d.QueryRow(`SELECT id FROM policy WHERE is_default = 1 AND os = 'android'`).Scan(&def)
	if _, err := entity.Delete(ctx, d, "policy", def); !errors.Is(err, entity.ErrProtected) {
		t.Errorf("default policy: %v", err)
	}
	if _, err := entity.Delete(ctx, d, "user", "u1"); !errors.Is(err, entity.ErrProtected) {
		t.Errorf("last admin: %v", err)
	}
	if _, err := entity.Delete(ctx, d, "user", "u2"); err != nil {
		t.Errorf("ordinary user: %v", err)
	}
}

func TestLocks(t *testing.T) {
	d := open(t, fixture...)
	ctx := context.Background()
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	ttl := entity.DefaultLockTTL
	l, err := entity.AcquireLock(ctx, d, "policy", "p1", "u1", "sA", now, ttl, false)
	if err != nil || !l.ExpiresAt.Equal(now.Add(ttl)) {
		t.Fatalf("acquire: %v %+v", err, l)
	}
	var le *entity.LockedError
	if _, err := entity.AcquireLock(ctx, d, "policy", "p1", "u2", "sB", now.Add(time.Minute), ttl, false); !errors.As(err, &le) || le.Holder.UserID != "u1" {
		t.Fatalf("second session got the lock: %v", err)
	}
	// Renewal keeps the original acquisition time.
	l2, err := entity.AcquireLock(ctx, d, "policy", "p1", "u1", "sA", now.Add(2*time.Minute), ttl, false)
	if err != nil || !l2.AcquiredAt.Equal(now) || !l2.ExpiresAt.Equal(now.Add(12*time.Minute)) {
		t.Fatalf("renew: %v %+v", err, l2)
	}
	if err := entity.CheckLock(ctx, d, "policy", "p1", "sB", now); !errors.Is(err, entity.ErrNoLock) {
		t.Error("save without the lock allowed")
	}
	if err := entity.CheckLock(ctx, d, "policy", "p1", "sA", now.Add(13*time.Minute)); !errors.Is(err, entity.ErrNoLock) {
		t.Error("save with an expired lock allowed")
	}
	// After expiry anyone can take it; before expiry only a take-over.
	if _, err := entity.AcquireLock(ctx, d, "policy", "p1", "u2", "sB", now.Add(13*time.Minute), ttl, false); err != nil {
		t.Fatal(err)
	}
	if _, err := entity.AcquireLock(ctx, d, "policy", "p1", "u1", "sA", now.Add(14*time.Minute), ttl, true); err != nil {
		t.Fatal("take over:", err)
	}
	if err := entity.ReleaseLock(ctx, d, "policy", "p1", "sB"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := entity.LockHolder(ctx, d, "policy", "p1", now.Add(14*time.Minute)); !ok {
		t.Error("another session released my lock")
	}
	entity.ReleaseLock(ctx, d, "policy", "p1", "sA")
	if _, ok, _ := entity.LockHolder(ctx, d, "policy", "p1", now.Add(14*time.Minute)); ok {
		t.Error("lock not released")
	}
}

func TestRetention(t *testing.T) {
	d := open(t, append(fixture,
		`INSERT INTO device (id, name, os, public_key) VALUES ('d1', 'Tab', 'android', x'00')`,
		`INSERT INTO usage_daily (device_id, child_id, day, package_name, seconds) VALUES ('d1', 'c1', '2026-10-01', 'a', 1), ('d1', 'c1', '2026-12-20', 'a', 1)`,
		`INSERT INTO time_request (id, child_id, minutes, status, created_at) VALUES ('r1', 'c1', 5, 'pending', '2026-01-01T00:00:00.000Z'), ('r2', 'c1', 5, 'denied', '2026-01-01T00:00:00.000Z')`,
		`INSERT INTO time_ledger (id, child_id, kind, seconds, occurred_at) VALUES ('l1', 'c1', 'used', 5, '2020-01-01T00:00:00.000Z')`,
		`INSERT INTO audit_log (id, actor_kind, actor_id, action, at) VALUES ('a1', 'user', 'u1', 'x', '2026-06-01T00:00:00.000Z'), ('a2', 'user', 'u1', 'x', '2025-06-01T00:00:00.000Z')`,
	)...)
	ctx := context.Background()
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	k := entity.DataKinds[3] // usage
	if n, _ := entity.CountExpired(ctx, d, k, 30, now); n != 1 {
		t.Errorf("count expired usage = %d", n)
	}
	got, err := entity.Prune(ctx, d, now)
	if err != nil {
		t.Fatal(err)
	}
	if got["usage"] != 1 || got["time_requests"] != 1 || got["activity_log"] != 1 {
		t.Errorf("pruned %v", got)
	}
	if n := count(t, d, `SELECT count(*) FROM time_ledger`); n != 1 {
		t.Error("ledger is kept forever by default")
	}
	if n := count(t, d, `SELECT count(*) FROM time_request WHERE status = 'pending'`); n != 1 {
		t.Error("pending requests must stay")
	}
}
