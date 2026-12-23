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
	if err := s.Delete(ctx, first.ID, first.Versions[0].Version, true); err != ErrBuiltin {
		t.Errorf("deleted a built-in game: %v", err)
	}
	m, err := Active(ctx, s.DB, first.Key)
	if err != nil || m.ID != first.ID {
		t.Errorf("active of %s: %v %v", first.Key, m, err)
	}
	time.Sleep(5 * time.Millisecond)
	// An older server's version stays, with or without rounds, but isn't what devices get.
	if _, err := s.DB.Exec(`INSERT INTO custom_game_version (game_id, version, package_hash, size, unpacked_size, files, manifest_json, uploaded_at, own) SELECT game_id, 'old', package_hash, size, unpacked_size, files, manifest_json, ?, 1 FROM custom_game_version WHERE game_id = ?`, now(), first.ID); err != nil {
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
	if list, _ = s.List(ctx); len(list[0].Versions) != 2 {
		t.Errorf("a version nobody played went by itself: %+v", list[0].Versions)
	}
	if err := s.Delete(ctx, first.ID, "old", false); err != nil {
		t.Error(err)
	}
	if list, _ = s.List(ctx); len(list[0].Versions) != 1 || list[0].Versions[0].Version != first.Versions[0].Version {
		t.Errorf("versions left: %+v", list[0].Versions)
	}
}

// A server update keeps the version before it for replays. Deleting that one has to be confirmed,
// and what a device played with it still arrives afterwards.
func TestUpdateBuiltin(t *testing.T) {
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
	if _, err := s.DB.Exec(`INSERT INTO device (id, name, os, model, public_key) VALUES ('d', 'Tablet', 'android', '', x'01')`); err != nil {
		t.Fatal(err)
	}
	const id = "builtin-sums"
	pkg := func(version string) []byte {
		b, err := pack([]file{{"index.html", []byte("<p>" + version)}, {"manifest.json", []byte(`{"specVersion":"3.0","id":"` + id + `","name":"Sums","version":"` + version + `","kind":"LEARNING","supportedGrades":["G1"]}`)}})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	start := func(version string) *Version { // a server that brings this version starts
		t.Helper()
		v, err := s.add(ctx, pkg(version), "", true)
		if err == nil {
			err = s.renew(ctx, v)
		}
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	round := func(name string, v *Version) {
		t.Helper()
		if n, err := s.Record(ctx, "d", []Session{{ID: name, GameID: id, Version: v.Version, PackageHash: v.PackageHash, Grade: "G1", Seed: "1", PlayedAt: "2026-12-21T10:00:00.000Z"}}); err != nil || n != 1 {
			t.Errorf("round %s: %d stored, %v", name, n, err)
		}
	}
	check := func(active string, all int) {
		t.Helper()
		l, err := s.List(ctx)
		if err != nil || len(l) != 1 || len(l[0].Versions) != all || l[0].Versions[0].Version != active {
			t.Errorf("want %s of %d: %+v %v", active, all, l, err)
		}
	}
	one := start("1")
	round("a", one)
	start("2")
	check("2", 2)
	if !s.unpacked(id, "1") {
		t.Error("the files of version 1 are gone")
	}
	// Chosen by hand: a restart keeps it, the next update doesn't.
	if _, err := s.Activate(ctx, id, "1"); err != nil {
		t.Fatal(err)
	}
	start("2")
	check("1", 2)
	start("3")
	check("3", 3)

	if err := s.Delete(ctx, id, "3", true); err != ErrBuiltin {
		t.Errorf("deleted what the server brings: %v", err)
	}
	if err := s.Delete(ctx, id, "1", false); err != ErrReferenced {
		t.Errorf("deleted a played version without a word: %v", err)
	}
	check("3", 3)
	if err := s.Delete(ctx, id, "1", true); err != nil {
		t.Fatal(err)
	}
	check("3", 2)
	if s.unpacked(id, "1") {
		t.Error("its files stayed")
	}
	if _, err := s.Activate(ctx, id, "1"); err != ErrNotFound {
		t.Errorf("activated a deleted version: %v", err)
	}
	round("b", one)
	if l, err := s.Sessions(ctx, "", id, "", "", "", 10); err != nil || len(l) != 2 || l[0].Version != "1" {
		t.Errorf("rounds: %+v %v", l, err)
	}
	start("1") // back to the older server: its version is there again
	check("1", 3)
	if !s.unpacked(id, "1") {
		t.Error("version 1 came back without its files")
	}
}

// The last version of an uploaded game stays while it has rounds, and takes the game with it otherwise.
func TestDeleteLast(t *testing.T) {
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
	if _, err := s.DB.Exec(`INSERT INTO device (id, name, os, model, public_key) VALUES ('d', 'Tablet', 'android', '', x'01')`); err != nil {
		t.Fatal(err)
	}
	b, err := pack([]file{{"index.html", []byte("<p>")}, {"manifest.json", []byte(`{"specVersion":"3.0","id":"mine","name":"Mine","version":"1","kind":"LEARNING","supportedGrades":["G1"]}`)}})
	if err != nil {
		t.Fatal(err)
	}
	v, err := s.Add(ctx, b, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Record(ctx, "d", []Session{{ID: "a", GameID: "mine", Version: "1", PackageHash: v.PackageHash, Grade: "G1", Seed: "1", PlayedAt: "2026-12-21T10:00:00.000Z"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, "mine", "1", true); err != ErrLast {
		t.Errorf("deleted the last version with rounds: %v", err)
	}
	if _, err := s.DB.Exec(`DELETE FROM custom_game_session`); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, "mine", "1", false); err != nil {
		t.Error(err)
	}
	if l, err := s.List(ctx); err != nil || len(l) != 0 {
		t.Errorf("%+v %v", l, err)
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
	if err := s.Delete(ctx, g.ID, own, true); err != ErrBuiltin {
		t.Errorf("deleted the server's version: %v", err)
	}
	if err := s.Delete(ctx, g.ID, "mine-1", false); err != nil || now() != own {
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
