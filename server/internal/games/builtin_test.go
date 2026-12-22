package games

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Cerothen/themis/server/internal/store"
)

// The packages games/ made for this build, installed twice as after a restart, and once more as
// another version.
func TestInstallBuiltin(t *testing.T) {
	entries, _ := builtin.ReadDir("builtin")
	if len(entries) < 2 {
		t.Skip("built without its games")
	}
	ctx := context.Background()
	d, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	s, err := New(d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := s.InstallBuiltin(ctx); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range list {
		if !g.Builtin || len(g.Versions) != 1 || len(g.Undecided) > 0 || strings.Contains(g.Key, "-") {
			t.Errorf("%+v", g)
		}
		if m := g.Versions[0].Manifest; m.EcmaVersion != OldestEcma || m.MinChrome != 0 {
			t.Errorf("%s needs ES%d: the built-in games must run everywhere", g.ID, m.EcmaVersion)
		}
		if n := g.Versions[0].Manifest.Notes; len(n) > 0 {
			t.Errorf("%s: %v", g.ID, n)
		}
	}
	first := list[0]
	if err := s.Delete(ctx, first.ID, first.Versions[0].Version); err != ErrBuiltin {
		t.Errorf("deleted a built-in game: %v", err)
	}
	m, err := Newest(ctx, s.DB, first.Key)
	if err != nil || m.ID != first.ID {
		t.Errorf("newest of %s: %v %v", first.Key, m, err)
	}
	time.Sleep(5 * time.Millisecond)
	// An older server's version, still referred to by a round, stays but isn't what devices get.
	if _, err := s.DB.Exec(`INSERT INTO custom_game_version SELECT game_id, 'old', package_hash, size, unpacked_size, files, manifest_json, ?, NULL FROM custom_game_version WHERE game_id = ?`, now(), first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`INSERT INTO custom_game_session (id, game_id, version, package_hash, grade, seed, settings_json, played_at, received_at) VALUES ('a', ?, 'old', '', 'G1', '1', '{}', '', '')`, first.ID); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if err := s.InstallBuiltin(ctx); err != nil {
		t.Fatal(err)
	}
	if list, _ = s.List(ctx); len(list[0].Versions) != 2 || list[0].Versions[1].Version != "old" {
		t.Errorf("versions: %+v", list[0].Versions)
	}
	if _, err := s.DB.Exec(`DELETE FROM custom_game_session`); err != nil {
		t.Fatal(err)
	}
	if err := s.InstallBuiltin(ctx); err != nil {
		t.Fatal(err)
	}
	if list, _ = s.List(ctx); len(list[0].Versions) != 1 || list[0].Versions[0].Version != first.Versions[0].Version {
		t.Errorf("versions left: %+v", list[0].Versions)
	}
}
