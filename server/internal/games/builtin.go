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

// builtinPrefix starts the package id of every game the server brings itself.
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

// InstallBuiltin stores the games this server brings. A new version takes the place of the
// server's earlier one, which stays as long as a played round refers to it.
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
		if err := s.renew(ctx, v); err != nil {
			return err
		}
		n++
	}
	if n == 0 {
		slog.Warn("this server was built without its games; run \"make games\" before building it")
	}
	return nil
}

// renew makes v the version devices get, unless an uploaded one has taken the game's place, and
// removes the server's earlier ones that no round refers to.
func (s *Store) renew(ctx context.Context, v *Version) error {
	now, err := active(ctx, s.DB, v.GameID)
	if err != nil {
		return err
	}
	if now.Own && now.Version != v.Version {
		if _, err := s.Activate(ctx, v.GameID, v.Version); err != nil {
			return err
		}
	} else if now.Own {
		// Pinned, so that the next release is told apart from a choice.
		if _, err := s.DB.ExecContext(ctx, `UPDATE custom_game SET active_version = ? WHERE id = ?`, v.Version, v.GameID); err != nil {
			return err
		}
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT version FROM custom_game_version WHERE game_id = ? AND version <> ? AND own`, v.GameID, v.Version)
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
