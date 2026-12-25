package games

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/Cerothen/themis/server/internal/policy"
)

// KeyPrefix starts the game key of every uploaded game, e.g. custom:<id>.
const KeyPrefix = "custom:"

// BundleGameOf describes one stored version for devices, with the settings and permissions a parent chose.
func BundleGameOf(v Version, chosen map[string]any, allowed Allowed) policy.CustomGame {
	m := v.Manifest
	names, hosts := m.Granted(allowed)
	return policy.CustomGame{Key: KeyOf(v.GameID), ID: v.GameID, Version: v.Version, PackageHash: v.PackageHash, Name: m.Name,
		SupportedGrades: m.SupportedGrades, Orientation: m.Orientation, Permissions: names, Hosts: hosts, Locales: m.SupportedLocales,
		ShowSkip: m.HostChrome.ShowSkip, ShowMute: m.HostChrome.ShowMute, ShowPause: m.HostChrome.ShowPause,
		RequiresAudio: m.RequiresAudio, Arcade: m.Arcade(), MinSeconds: m.MinSeconds, MinChrome: m.MinChrome, Settings: m.Settled(chosen)}
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Active is the manifest of the version devices get for the game behind a key in the list of games.
func Active(ctx context.Context, q querier, key string) (*Manifest, error) {
	v, err := scanVersion(q.QueryRowContext(ctx, `SELECT `+versionCols+versionFrom+` WHERE v.game_id = (SELECT custom_game_id FROM game WHERE key = ?)`+versionOrder+` LIMIT 1`, key))
	if errors.Is(err, sql.ErrNoRows) {
		return &Manifest{}, nil // every version was deleted
	}
	return &v.Manifest, err
}

// BundleGames is the active version of every stored game, by id.
func BundleGames(ctx context.Context, q querier) ([]policy.CustomGame, error) {
	chosen := map[string]map[string]any{}
	allowed := map[string]Allowed{}
	free := map[string]bool{}
	rows, err := q.QueryContext(ctx, `SELECT c.id, coalesce(g.settings_json, '{}'), c.allowed_json, coalesce(g.free_skips, 0) FROM custom_game c LEFT JOIN game g ON g.custom_game_id = c.id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, sj, aj string
		var f bool
		if err := rows.Scan(&id, &sj, &aj, &f); err != nil {
			rows.Close()
			return nil, err
		}
		var v map[string]any
		var a Allowed
		free[id] = f
		_, _ = json.Unmarshal([]byte(sj), &v), json.Unmarshal([]byte(aj), &a)
		chosen[id], allowed[id] = v, a
	}
	rows.Close()
	previews, err := ownPreviews(ctx, q)
	if err != nil {
		return nil, err
	}
	if rows, err = q.QueryContext(ctx, `SELECT `+versionCols+versionFrom+versionOrder); err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []policy.CustomGame{}
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].ID != v.GameID {
			g := BundleGameOf(v, chosen[v.GameID], allowed[v.GameID])
			g.FreeSkips = free[v.GameID]
			g.Preview = previewMark(previews[v.GameID], v)
			out = append(out, g)
		}
	}
	return out, rows.Err()
}

// Session is one played puzzle with everything needed to replay it.
type Session struct {
	ID              string         `json:"id" minLength:"1" maxLength:"64" doc:"Made by the tablet; uploading the same id again is ignored"`
	ChildID         string         `json:"childId"`
	DeviceID        string         `json:"deviceId,omitempty" required:"false" readOnly:"true"`
	GameID          string         `json:"gameId"`
	Version         string         `json:"version"`
	PackageHash     string         `json:"packageHash"`
	Grade           string         `json:"grade"`
	Seed            string         `json:"seed" pattern:"^[0-9]{1,20}$" doc:"Full 64-bit seed as an unsigned decimal string"`
	Settings        map[string]any `json:"settings"`
	ReplayStateJSON string         `json:"replayStateJson" maxLength:"65536"`
	Passed          bool           `json:"passed"`
	Skipped         bool           `json:"skipped,omitempty" required:"false" doc:"The child asked for another puzzle instead"`
	Arcade          bool           `json:"arcade,omitempty" required:"false" doc:"Played in free time, for fun"`
	Revoked         bool           `json:"revoked,omitempty" readOnly:"true" doc:"The child only clicked through: the time was taken back and no summary counts the round"`
	AwardedSeconds  int            `json:"awardedSeconds" minimum:"0" maximum:"3600"`
	PlayedAt        string         `json:"playedAt" format:"date-time"`
	// Graded results, reported by the game; never used for the reward.
	Score      *float64       `json:"score,omitempty" required:"false"`
	MaxScore   *float64       `json:"maxScore,omitempty" required:"false"`
	Stars      *int           `json:"stars,omitempty" required:"false" minimum:"0" maximum:"5"`
	DurationMs *int64         `json:"durationMs,omitempty" required:"false" minimum:"0"`
	Telemetry  map[string]any `json:"telemetry,omitempty" required:"false" doc:"Whatever else the game reported"`
}

const sessionCols = `id, coalesce(child_id, ''), coalesce(device_id, ''), game_id, version, package_hash, grade, seed, settings_json,
		replay_state_json, passed, awarded_seconds, played_at, score, max_score, stars, duration_ms, telemetry_json, skipped, arcade, revoked`

func scanSession(r interface{ Scan(...any) error }) (Session, error) {
	var x Session
	var sj, tj string
	err := r.Scan(&x.ID, &x.ChildID, &x.DeviceID, &x.GameID, &x.Version, &x.PackageHash, &x.Grade, &x.Seed, &sj, &x.ReplayStateJSON,
		&x.Passed, &x.AwardedSeconds, &x.PlayedAt, &x.Score, &x.MaxScore, &x.Stars, &x.DurationMs, &tj, &x.Skipped, &x.Arcade, &x.Revoked)
	if err == nil {
		_ = json.Unmarshal([]byte(sj), &x.Settings)
		if tj != "" {
			_ = json.Unmarshal([]byte(tj), &x.Telemetry)
		}
	}
	return x, err
}

// Record stores sessions from a tablet. Sessions for unknown versions or another package hash are dropped.
func (s *Store) Record(ctx context.Context, deviceID string, items []Session) (stored int, err error) {
	for _, x := range items {
		if _, err := strconv.ParseUint(x.Seed, 10, 64); err != nil {
			continue
		}
		// A deleted version counts: a device that was offline may have played it.
		var hash string
		err := s.DB.QueryRowContext(ctx, `SELECT package_hash FROM custom_game_version WHERE game_id = ? AND version = ?`, x.GameID, x.Version).Scan(&hash)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && hash != x.PackageHash) {
			continue
		}
		if err != nil {
			return stored, err
		}
		sj, _ := json.Marshal(x.Settings)
		tj := ""
		if len(x.Telemetry) > 0 {
			if b, _ := json.Marshal(x.Telemetry); len(b) <= 16384 {
				tj = string(b)
			}
		}
		res, err := s.DB.ExecContext(ctx, `INSERT INTO custom_game_session (id, child_id, device_id, game_id, version, package_hash, grade, seed, settings_json,
			replay_state_json, passed, awarded_seconds, played_at, received_at, score, max_score, stars, duration_ms, telemetry_json, skipped, arcade)
			SELECT ?, (SELECT id FROM child WHERE id = ?), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ? ON CONFLICT (id) DO NOTHING`,
			x.ID, x.ChildID, deviceID, x.GameID, x.Version, x.PackageHash, x.Grade, x.Seed, string(sj), x.ReplayStateJSON, x.Passed, x.AwardedSeconds, x.PlayedAt, now(),
			x.Score, x.MaxScore, x.Stars, x.DurationMs, tj, x.Skipped, x.Arcade)
		if err != nil {
			return stored, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			stored++
		}
	}
	return stored, nil
}

// Revoke marks rounds a device played as clicked through. Unknown ids are ignored.
func (s *Store) Revoke(ctx context.Context, deviceID string, ids []string) error {
	list, _ := json.Marshal(ids)
	_, err := s.DB.ExecContext(ctx, `UPDATE custom_game_session SET revoked = 1 WHERE device_id = ? AND id IN (SELECT value FROM json_each(?))`, deviceID, string(list))
	return err
}

// Sessions lists sessions, newest first, optionally for one child and game.
func (s *Store) Sessions(ctx context.Context, childID, gameID, rounds, since, before string, limit int) ([]Session, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+sessionCols+` FROM custom_game_session
		WHERE (? = '' OR child_id = ?) AND (? = '' OR game_id = ?) AND (? NOT IN ('earning', 'free') OR arcade = (? = 'free')) AND played_at >= ? AND (? = '' OR played_at < ?)
		ORDER BY played_at DESC LIMIT ?`, childID, childID, gameID, gameID, rounds, rounds, since, before, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		x, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// SavedState is a game's saved state for one child (spec 2.0 saveState), shared by their devices.
type SavedState struct {
	State     string `json:"state" maxLength:"65536" doc:"The JSON text the game saved"`
	UpdatedAt string `json:"updatedAt" format:"date-time"`
}

// State returns a child's saved state for a game.
func (s *Store) State(ctx context.Context, childID, gameID string) (*SavedState, error) {
	var st SavedState
	err := s.DB.QueryRowContext(ctx, `SELECT state_json, updated_at FROM custom_game_state WHERE child_id = ? AND game_id = ?`, childID, gameID).Scan(&st.State, &st.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &st, err
}

// GameState is the saved state of one game.
type GameState struct {
	GameID string `json:"gameId"`
	SavedState
}

// States returns a child's saved states of all games.
func (s *Store) States(ctx context.Context, childID string) ([]GameState, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT game_id, state_json, updated_at FROM custom_game_state WHERE child_id = ? ORDER BY game_id`, childID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GameState{}
	for rows.Next() {
		var g GameState
		if err := rows.Scan(&g.GameID, &g.State, &g.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// SetState stores a child's saved state unless a newer one is already stored (the newest save wins).
func (s *Store) SetState(ctx context.Context, deviceID, childID, gameID string, st SavedState) error {
	if len(st.State) > 65536 || !json.Valid([]byte(st.State)) {
		return invalid("state must be JSON text of at most 64 KB")
	}
	t, err := time.Parse(time.RFC3339Nano, st.UpdatedAt)
	if err != nil {
		return invalid("updatedAt %q", st.UpdatedAt)
	}
	var ok bool
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM child WHERE id = ?) AND EXISTS (SELECT 1 FROM custom_game WHERE id = ?)`, childID, gameID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO custom_game_state (child_id, game_id, state_json, updated_at, device_id) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (child_id, game_id) DO UPDATE SET state_json = excluded.state_json, updated_at = excluded.updated_at, device_id = excluded.device_id
		WHERE excluded.updated_at > custom_game_state.updated_at`,
		childID, gameID, st.State, t.UTC().Format("2006-01-02T15:04:05.000Z"), deviceID)
	return err
}

// ResetState forgets a child's saved state for a game.
func (s *Store) ResetState(ctx context.Context, childID, gameID string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM custom_game_state WHERE child_id = ? AND game_id = ?`, childID, gameID)
	return err
}
