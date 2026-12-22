package store

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Cerothen/themis/server/internal/policyspec"
)

func TestSeedIsCompleteAndIdempotent(t *testing.T) {
	ctx := context.Background()
	d, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := Seed(ctx, d); err != nil {
		t.Fatal("second seed:", err)
	}
	spec, _ := policyspec.Load()
	for _, os := range OSes {
		var raw string
		var n int
		if err := d.QueryRow(`SELECT settings_json, (SELECT count(*) FROM policy WHERE is_default = 1 AND os = ?1) FROM policy WHERE is_default = 1 AND os = ?1`, os).Scan(&raw, &n); err != nil {
			t.Fatalf("%s: %v", os, err)
		}
		if n != 1 {
			t.Fatalf("%s: %d default policies", os, n)
		}
		got := map[string]any{}
		json.Unmarshal([]byte(raw), &got)
		if len(got) != len(DefaultSettings(spec, os)) || len(got) == 0 {
			t.Errorf("%s: default policy has %d keys, want %d", os, len(got), len(DefaultSettings(spec, os)))
		}
	}
	var games, ret int
	d.QueryRow(`SELECT (SELECT count(*) FROM game WHERE type = 'builtin'), (SELECT count(*) FROM retention)`).Scan(&games, &ret)
	if games != len(spec.Games) || ret == 0 {
		t.Errorf("games %d (want %d), retention rows %d", games, len(spec.Games), ret)
	}
}

func TestSeedKeepsEditedDefaultsAndAddsNewKeys(t *testing.T) {
	ctx := context.Background()
	d, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	// An edited value survives, an unknown key goes, a missing key comes back.
	if _, err := d.Exec(`UPDATE policy SET settings_json = '{"games.arcade": false, "gone.key": 1}' WHERE is_default = 1 AND os = 'android'`); err != nil {
		t.Fatal(err)
	}
	if err := Seed(ctx, d); err != nil {
		t.Fatal(err)
	}
	var raw string
	d.QueryRow(`SELECT settings_json FROM policy WHERE is_default = 1 AND os = 'android'`).Scan(&raw)
	if !strings.Contains(raw, `"games.arcade":false`) || strings.Contains(raw, "gone.key") || !strings.Contains(raw, "time.outside_windows") {
		t.Errorf("merge wrong: %s", raw)
	}
}

// The schema itself refuses invalid shapes.
func TestSchemaChecks(t *testing.T) {
	ctx := context.Background()
	d, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	setup := []string{
		`INSERT INTO child (id, name) VALUES ('c1', 'Ada')`,
		`INSERT INTO device (id, name, os, public_key) VALUES ('d1', 'Tab', 'android', x'00')`,
		`INSERT INTO policy (id, name, kind) VALUES ('pc', 'Kids', 'child')`,
		`INSERT INTO policy (id, name, kind, os) VALUES ('pd', 'Tablets', 'device', 'android')`,
		`INSERT INTO policy (id, name, kind, os) VALUES ('pw', 'Win', 'device', 'windows')`,
		`INSERT INTO earning (id, name) VALUES ('e1', 'Math')`,
		`INSERT INTO schedule (id, name) VALUES ('s1', 'School')`,
		`INSERT INTO software_group (id, name, os) VALUES ('g1', 'Games', 'android')`,
	}
	for _, q := range setup {
		if _, err := d.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	ok := []string{
		`INSERT INTO policy_link (policy_id, child_id, position) VALUES ('pc', 'c1', 0)`,
		`INSERT INTO policy_link (policy_id, device_id, position) VALUES ('pd', 'd1', 0)`,
		`INSERT INTO policy_item (policy_id, kind, position, software_group_id, action, limit_minutes) VALUES ('pc', 'software', 0, 'g1', 'limit', 30)`,
		`INSERT INTO schedule_window (schedule_id, position, days_mask, start_local, end_local, mode, limit_minutes, earning_allowed, earning_id, allow_bank) VALUES ('s1', 0, 31, '15:00', '17:00', 'time_limited', 60, 1, 'e1', 1)`,
		`INSERT INTO schedule_window (schedule_id, position, days_mask, start_local, end_local, mode, earning_allowed, earning_id) VALUES ('s1', 1, 96, '09:00', '20:00', 'unlimited', 1, 'e1')`,
	}
	for _, q := range ok {
		if _, err := d.Exec(q); err != nil {
			t.Errorf("should pass: %s: %v", q, err)
		}
	}
	bad := map[string]string{
		"link with both owners":       `INSERT INTO policy_link (policy_id, child_id, device_id, position) VALUES ('pc', 'c1', 'd1', 1)`,
		"device policy on a child":    `INSERT INTO policy_link (policy_id, child_id, position) VALUES ('pd', 'c1', 1)`,
		"other-OS policy on a device": `INSERT INTO policy_link (policy_id, device_id, position) VALUES ('pw', 'd1', 1)`,
		"default policy linked":       `INSERT INTO policy_link (policy_id, device_id, position) SELECT id, 'd1', 2 FROM policy WHERE is_default = 1 AND os = 'android'`,
		"child policy with an OS":     `INSERT INTO policy (id, name, kind, os) VALUES ('x', 'X', 'child', 'android')`,
		"second android default":      `INSERT INTO policy (id, name, kind, os, is_default) VALUES ('x', 'X', 'device', 'android', 1)`,
		"item with wrong action":      `INSERT INTO policy_item (policy_id, kind, position, software_group_id, action) VALUES ('pc', 'software', 1, 'g1', 'arrive')`,
		"item with two targets":       `INSERT INTO policy_item (policy_id, kind, position, software_group_id, schedule_id, action) VALUES ('pc', 'software', 1, 'g1', 's1', 'allow')`,
		"earning on no access":        `INSERT INTO schedule_window (schedule_id, position, days_mask, start_local, end_local, mode, earning_allowed, earning_id) VALUES ('s1', 5, 1, '20:00', '23:00', 'no_access', 1, 'e1')`,
		"bank on unlimited":           `INSERT INTO schedule_window (schedule_id, position, days_mask, start_local, end_local, mode, allow_bank) VALUES ('s1', 5, 1, '20:00', '23:00', 'unlimited', 1)`,
		"earning without primitive":   `INSERT INTO schedule_window (schedule_id, position, days_mask, start_local, end_local, mode, limit_minutes, earning_allowed) VALUES ('s1', 5, 1, '20:00', '23:00', 'time_limited', 10, 1)`,
		"limit outside time limited":  `INSERT INTO schedule_window (schedule_id, position, days_mask, start_local, end_local, mode, limit_minutes) VALUES ('s1', 5, 1, '20:00', '23:00', 'unlimited', 10)`,
		"bad colour":                  `INSERT INTO schedule (id, name, color) VALUES ('s2', 'X', 'red')`,
		"empty name":                  `INSERT INTO schedule (id, name) VALUES ('s2', '')`,
		"old window mode":             `INSERT INTO schedule_window (schedule_id, position, days_mask, start_local, end_local, mode) VALUES ('s1', 5, 1, '20:00', '23:00', 'flexible')`,
		"delete a default policy":     `DELETE FROM policy WHERE is_default = 1 AND os = 'ios'`,
	}
	for name, q := range bad {
		if _, err := d.Exec(q); err == nil {
			t.Errorf("should fail: %s", name)
		}
	}
}
