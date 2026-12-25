package auth

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/pressly/goose/v3"

	"github.com/Cerothen/themis/server/internal/config"
	"github.com/Cerothen/themis/server/internal/db"
	"github.com/Cerothen/themis/server/internal/policyspec"
	"github.com/Cerothen/themis/server/migrations"
)

// The update that ties permissions to a group's own children and devices leaves everyone the
// access they had, however their groups were put together. Only with a group that follows the
// identity provider may somebody have less.
func TestUpdateKeepsAccess(t *testing.T) {
	spec, err := policyspec.Load()
	if err != nil {
		t.Fatal(err)
	}
	perms := []string{"children.view", "children.edit", "reports.view", "devices.view", "devices.pin", "devices.enroll", "screenshots.delete", "users.manage"}
	own := 0
	for seed := range uint64(40) {
		r := rand.New(rand.NewPCG(seed, 1))
		ctx := context.Background()
		d, err := db.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		up, err := goose.NewProvider(goose.DialectSQLite3, d, migrations.FS)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := up.UpTo(ctx, 16); err != nil {
			t.Fatal(err)
		}
		synced := map[string]bool{}
		for i := range 4 {
			exec(t, d, `INSERT INTO child (id, name) VALUES (?1, ?1)`, fmt.Sprint("c", i))
			exec(t, d, `INSERT INTO device (id, name, os, public_key) VALUES (?1, ?1, 'android', x'')`, fmt.Sprint("d", i))
			exec(t, d, `INSERT INTO device_assignment (device_id) VALUES (?)`, fmt.Sprint("d", i))
			exec(t, d, `INSERT INTO user (id, name) VALUES (?1, ?1)`, fmt.Sprint("u", i))
			exec(t, d, `INSERT INTO perm_group (id, name, idp_claim) VALUES (?1, ?1, ?2)`, fmt.Sprint("g", i), map[bool]string{true: "claim"}[r.IntN(8) == 0])
		}
		for i := range 4 {
			for j := range 4 {
				if r.IntN(3) == 0 {
					exec(t, d, `INSERT INTO device_assignment_child VALUES (?, ?)`, fmt.Sprint("d", i), fmt.Sprint("c", j))
				}
				if r.IntN(3) == 0 {
					exec(t, d, `INSERT INTO group_child VALUES (?, ?)`, fmt.Sprint("g", i), fmt.Sprint("c", j))
				}
				if r.IntN(2) == 0 {
					exec(t, d, `INSERT INTO user_group VALUES (?, ?, ?)`, fmt.Sprint("u", i), fmt.Sprint("g", j), r.IntN(3))
				}
			}
			for _, p := range perms {
				if n := r.IntN(4); n < 2 {
					exec(t, d, `INSERT INTO perm_group_rule VALUES (?, ?, ?)`, fmt.Sprint("g", i), p, []string{"allow", "deny"}[n])
				}
			}
		}
		// What the server answered before: the first rule in any group, for the children of all
		// groups and the devices that those use.
		before := map[string]bool{}
		for i := range 4 {
			u := fmt.Sprint("u", i)
			for _, p := range perms {
				var effect string
				if err := d.QueryRow(`SELECT effect FROM user_group ug JOIN perm_group_rule r USING (group_id) WHERE user_id = ? AND permission = ? ORDER BY position, group_id LIMIT 1`, u, p).Scan(&effect); err != nil && err != sql.ErrNoRows {
					t.Fatal(err)
				}
				before[u+p] = effect == "allow"
				for j := range 4 {
					var child, device bool
					if err := d.QueryRow(`WITH mine AS (SELECT child_id FROM user_group JOIN group_child USING (group_id) WHERE user_id = ?1)
						SELECT ?2 IN mine, EXISTS (SELECT 1 FROM device_assignment_child WHERE device_id = ?3 AND child_id IN mine)`, u, fmt.Sprint("c", j), fmt.Sprint("d", j)).Scan(&child, &device); err != nil {
						t.Fatal(err)
					}
					before[fmt.Sprint(u, p, "c", j)] = child && effect == "allow"
					before[fmt.Sprint(u, p, "d", j)] = device && effect == "allow"
				}
			}
			var n int
			if err := d.QueryRow(`SELECT count(*) FROM user_group JOIN perm_group g ON g.id = group_id WHERE user_id = ? AND idp_claim <> ''`, u).Scan(&n); err != nil {
				t.Fatal(err)
			}
			synced[u] = n > 0
		}
		if _, err := up.Up(ctx); err != nil {
			t.Fatal(err)
		}
		s, err := New(d, config.Config{}, false)
		if err != nil {
			t.Fatal(err)
		}
		s.Now = time.Now
		for i := range 4 {
			u := fmt.Sprint("u", i)
			p, err := s.Load(ctx, u)
			if err != nil {
				t.Fatal(err)
			}
			same := func(key string, now bool) {
				if was := before[key]; now != was && (now || !synced[u]) {
					t.Errorf("seed %d: %s was %v and is %v", seed, key, was, now)
				}
			}
			for _, x := range spec.Permissions {
				if _, ok := before[u+x.ID]; !ok {
					continue
				}
				if x.Applies == "server" {
					same(u+x.ID, p.Can(x.ID))
				}
				for j := range 4 {
					if x.Applies == "child" {
						same(fmt.Sprint(u, x.ID, "c", j), p.CanChild(x.ID, fmt.Sprint("c", j)))
					}
					if x.Applies == "device" {
						same(fmt.Sprint(u, x.ID, "d", j), p.CanDevice(x.ID, fmt.Sprint("d", j)))
					}
				}
			}
		}
		var n int
		if err := d.QueryRow(`SELECT count(*) FROM perm_group WHERE name LIKE 'Access of %'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		own += n
		if _, err := up.DownTo(ctx, 16); err != nil {
			t.Fatal(err)
		}
		d.Close()
	}
	if own == 0 {
		t.Error("no group of one's own was needed; the cases are too simple")
	}
}
