package games

import (
	"context"
	"embed"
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
// server's earlier one, which stays until a parent deletes it: rounds are replayed with the version
// they were played with, and a device that was offline may still report some.
func (s *Store) InstallBuiltin(ctx context.Context) error {
	entries, err := fs.ReadDir(builtin, "builtin")
	if err != nil {
		return err
	}
	// Deleted versions whose last round has gone too.
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM custom_game_version WHERE deleted_at <> '' AND NOT EXISTS
		(SELECT 1 FROM custom_game_session x WHERE x.game_id = custom_game_version.game_id AND x.version = custom_game_version.version)`); err != nil {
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

// renew marks v as the version this server brings. When it is new here, devices get it from now on,
// unless an uploaded one has taken the game's place. A choice made since then holds through restarts.
func (s *Store) renew(ctx context.Context, v *Version) error {
	if v.Shipped {
		return nil
	}
	now, err := active(ctx, s.DB, v.GameID)
	if err != nil {
		return err
	}
	if now.Own {
		// Pinned even when it is v already, so that the next release is told apart from a choice.
		if _, err := s.Activate(ctx, v.GameID, v.Version); err != nil {
			return err
		}
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE custom_game_version SET shipped = (version = ?) WHERE game_id = ?`, v.Version, v.GameID)
	return err
}

// unpacked reports whether the files of a version are there; after restoring a backup they may not be.
func (s *Store) unpacked(id, version string) bool {
	_, err := os.Stat(s.unpackedDir(id, version) + "/index.html")
	return err == nil
}
