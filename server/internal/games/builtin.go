package games

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"strings"
)

// The games of this release, one package per game, made by games/ ("npm run build" there).
//
//go:embed all:builtin
var builtin embed.FS

// builtinPrefix starts the package id of every game the server brings itself; uploads can't use it.
const builtinPrefix = "builtin-"

// IsBuiltin tells the server's own games from uploaded ones.
func IsBuiltin(id string) bool { return strings.HasPrefix(id, builtinPrefix) }

// KeyOf is the key of a package in the game list: custom:<id>, or the plain name of a built-in game.
func KeyOf(id string) string {
	if own, ok := strings.CutPrefix(id, builtinPrefix); ok {
		return strings.ReplaceAll(own, "-", "_")
	}
	return KeyPrefix + id
}

// InstallBuiltin stores the games this server brings. Another version than before becomes the
// newest; earlier ones stay as long as a played round refers to them.
func (s *Store) InstallBuiltin(ctx context.Context) error {
	entries, err := fs.ReadDir(builtin, "builtin")
	if err != nil {
		return err
	}
	n := 0
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".tar") {
			continue
		}
		b, err := builtin.ReadFile("builtin/" + e.Name())
		if err != nil {
			return err
		}
		v, err := s.add(ctx, b, "", true)
		if err != nil {
			return err
		}
		if err := s.onlyNewest(ctx, v); err != nil {
			return err
		}
		n++
	}
	if n == 0 {
		slog.Warn("this server was built without its games; run \"make games\" before building it")
	}
	return nil
}

// onlyNewest makes v the version devices get, and removes others that no round refers to.
func (s *Store) onlyNewest(ctx context.Context, v *Version) error {
	if _, err := s.DB.ExecContext(ctx, `UPDATE custom_game_version SET uploaded_at = ? WHERE game_id = ? AND version = ?
		AND EXISTS (SELECT 1 FROM custom_game_version o WHERE o.game_id = custom_game_version.game_id AND o.uploaded_at > custom_game_version.uploaded_at)`,
		now(), v.GameID, v.Version); err != nil {
		return err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT version FROM custom_game_version WHERE game_id = ? AND version <> ?`, v.GameID, v.Version)
	if err != nil {
		return err
	}
	var old []string
	for rows.Next() {
		var o string
		if err := rows.Scan(&o); err != nil {
			rows.Close()
			return err
		}
		old = append(old, o)
	}
	rows.Close()
	for _, o := range old {
		if err := s.remove(ctx, v.GameID, o); err != nil && !errors.Is(err, ErrReferenced) {
			return err
		}
	}
	return nil
}

// unpacked reports whether the files of a version are there; after restoring a backup they may not be.
func (s *Store) unpacked(id, version string) bool {
	_, err := os.Stat(s.unpackedDir(id, version) + "/index.html")
	return err == nil
}
