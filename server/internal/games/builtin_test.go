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
	m, err := Active(ctx, s.DB, first.Key)
	if err != nil || m.ID != first.ID {
		t.Errorf("active of %s: %v %v", first.Key, m, err)
	}
	time.Sleep(5 * time.Millisecond)
	// An older server's version, still referred to by a round, stays but isn't what devices get.
	if _, err := s.DB.Exec(`INSERT INTO custom_game_version SELECT game_id, 'old', package_hash, size, unpacked_size, files, manifest_json, ?, NULL, 1 FROM custom_game_version WHERE game_id = ?`, now(), first.ID); err != nil {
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

// A changed copy of a built-in game takes its place, through a restart, until another version is chosen.
func TestReplaceBuiltin(t *testing.T) {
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
	if err := s.InstallBuiltin(ctx); err != nil {
		t.Fatal(err)
	}
	list, _ := s.List(ctx)
	g := list[0]
	own := g.Versions[0].Version
	_, b, err := s.Export(ctx, g.ID, own)
	if err != nil {
		t.Fatal(err)
	}
	files, err := readArchive(b)
	if err != nil {
		t.Fatal(err)
	}
	change := func(version string) []byte {
		out := make([]file, len(files))
		for i, f := range files {
			if f.name == "manifest.json" {
				f.data = []byte(strings.Replace(string(f.data), own, version, 1))
			}
			out[i] = f
		}
		b, err := pack(out)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	now := func() string {
		t.Helper()
		games, err := BundleGames(ctx, s.DB)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range games {
			if x.ID == g.ID {
				return x.Version
			}
		}
		return ""
	}
	for _, v := range []string{"mine-1", "mine-2"} {
		if _, err := s.Add(ctx, change(v), ""); err != nil {
			t.Fatal(err)
		}
		if err := s.InstallBuiltin(ctx); err != nil {
			t.Fatal(err)
		}
		if now() != v {
			t.Errorf("devices get %s, not %s", now(), v)
		}
	}
	if _, err := s.Activate(ctx, g.ID, "mine-1"); err != nil || now() != "mine-1" {
		t.Errorf("%v: devices get %s", err, now())
	}
	if err := s.Delete(ctx, g.ID, own); err != ErrBuiltin {
		t.Errorf("deleted the server's version: %v", err)
	}
	if err := s.Delete(ctx, g.ID, "mine-1"); err != nil || now() != own {
		t.Errorf("%v: devices get %s", err, now())
	}
	if list, _ = s.List(ctx); len(list[0].Versions) != 2 || !list[0].Versions[0].Own || !list[0].Versions[0].Active || list[0].Versions[1].Active {
		t.Errorf("%+v", list[0].Versions)
	}
	if _, err := s.Activate(ctx, g.ID, "none"); err != ErrNotFound {
		t.Error(err)
	}
	if _, err := s.Add(ctx, []byte(strings.ReplaceAll(string(change("x")), g.ID, g.ID[:len(g.ID)-1]+"_")), ""); err == nil {
		t.Error("took an unknown built-in id")
	}
}
