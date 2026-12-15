package games

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"time"
)

// ChildGame is one child's settings for one custom game.
type ChildGame struct {
	GameID              string         `json:"gameId"`
	Weight              int            `json:"weight" minimum:"0" maximum:"10" doc:"Deprecated and ignored: how often a custom game comes up is set in the child's earning question mix (custom: + game id), like every other game"`
	MinSecondsPerPuzzle int            `json:"minSecondsPerPuzzle" minimum:"3" maximum:"600" doc:"Puzzles solved faster than this after loading earn nothing"`
	Settings            map[string]any `json:"settings" doc:"The game's own settings (manifest settingsSchema), defaults filled in"`
}

// ChildGames returns a child's settings for every stored game; games without saved settings are off.
func (s *Store) ChildGames(ctx context.Context, childID string) ([]ChildGame, error) {
	games, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	saved := map[string]ChildGame{}
	rows, err := s.DB.QueryContext(ctx, `SELECT game_id, weight, min_seconds, settings_json FROM child_custom_game WHERE child_id = ?`, childID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var c ChildGame
		var sj string
		if err := rows.Scan(&c.GameID, &c.Weight, &c.MinSecondsPerPuzzle, &sj); err != nil {
			rows.Close()
			return nil, err
		}
		_ = json.Unmarshal([]byte(sj), &c.Settings)
		saved[c.GameID] = c
	}
	rows.Close()
	out := make([]ChildGame, 0, len(games))
	for _, g := range games {
		c, ok := saved[g.ID]
		if !ok {
			c = ChildGame{GameID: g.ID, Weight: 0, MinSecondsPerPuzzle: g.Versions[0].Manifest.DefaultMinSeconds()}
		}
		latest := g.Versions[0].Manifest
		if c.Settings, err = latest.Settings(c.Settings); err != nil {
			c.Settings, _ = latest.Settings(nil) // saved values no longer fit the newest version
		}
		out = append(out, c)
	}
	return out, nil
}

// SetChildGames replaces a child's settings for the games listed.
func (s *Store) SetChildGames(ctx context.Context, childID string, items []ChildGame) error {
	// Check everything before the transaction: the database has one connection.
	sets := make([]string, len(items))
	for i, c := range items {
		latest, err := s.Latest(ctx, c.GameID)
		if errors.Is(err, ErrNotFound) {
			return invalid("no custom game %q", c.GameID)
		}
		if err != nil {
			return err
		}
		set, err := latest.Manifest.Settings(c.Settings)
		if err != nil {
			return err
		}
		sj, _ := json.Marshal(set)
		sets[i] = string(sj)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for i, c := range items {
		if _, err := tx.ExecContext(ctx, `INSERT INTO child_custom_game (child_id, game_id, weight, min_seconds, settings_json) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (child_id, game_id) DO UPDATE SET weight = excluded.weight, min_seconds = excluded.min_seconds, settings_json = excluded.settings_json`,
			childID, c.GameID, c.Weight, c.MinSecondsPerPuzzle, sets[i]); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.changed(ctx)
	return nil
}

// BundlePackage is a package a tablet should have, in the rules bundle.
type BundlePackage struct {
	GameID          string   `json:"game_id"`
	Version         string   `json:"version"`
	PackageHash     string   `json:"package_hash"`
	Name            string   `json:"name"`
	SupportedGrades []string `json:"supported_grades"`
	TTSPolicy       string   `json:"tts_policy"`
	ViewportPolicy  string   `json:"viewport_policy"`
	SpecVersion     string   `json:"spec_version"`
	Orientation     string   `json:"orientation" doc:"LANDSCAPE, PORTRAIT or ANY (1.x: ANY)"`
	SeedMode        string   `json:"seed_mode" doc:"NONE, INITIAL_LAYOUT or FULL_DETERMINISTIC"`
	Locales         []string `json:"locales"`
	ShowSkip        bool     `json:"show_skip" doc:"The host draws Skip"`
	ShowMute        bool     `json:"show_mute" doc:"The host draws Mute"`
	ShowPause       bool     `json:"show_pause" doc:"The host draws Pause"`
	RequiresAudio   bool     `json:"requires_audio"`
	Arcade          bool     `json:"arcade" doc:"curriculumStrands ARCADE_REWARD: no learning goal"`
}

// BundlePackageOf describes one stored version for tablets.
func BundlePackageOf(v Version) BundlePackage {
	m := v.Manifest
	b := BundlePackage{GameID: v.GameID, Version: v.Version, PackageHash: v.PackageHash, Name: m.Name, SupportedGrades: m.SupportedGrades,
		TTSPolicy: m.TTSPolicy, ViewportPolicy: m.ViewportPolicy, SpecVersion: m.SpecVersion, Orientation: "ANY", SeedMode: m.SeedMode(),
		Locales: m.SupportedLocales, ShowSkip: true, Arcade: m.Arcade()}
	if m.V2() {
		b.Orientation = m.Orientation
		if m.HostChrome != nil {
			b.ShowSkip, b.ShowMute, b.ShowPause = m.HostChrome.ShowSkip, m.HostChrome.ShowMute, m.HostChrome.ShowPause
		}
		if m.Accessibility != nil {
			b.RequiresAudio = m.Accessibility.RequiresAudio
		}
	}
	if len(b.Locales) == 0 {
		b.Locales = []string{"en"}
	}
	return b
}

// BundleChildGame is a child's settings for one game, in the rules bundle (games with weight 0 are left out).
type BundleChildGame struct {
	GameID     string         `json:"game_id"`
	Weight     int            `json:"weight"`
	MinSeconds int            `json:"min_seconds"`
	Settings   map[string]any `json:"settings"`
}

// Bundle returns the newest version of every stored game (so tablets can offer each one, also in
// the game lab) and, per child, the games in their earning mix: weight(child, game) is the
// game's weight in the child's question mix (0 leaves it out); settings come from child_custom_game.
func (s *Store) Bundle(ctx context.Context, childIDs []string, weight func(childID, gameID string) int) ([]BundlePackage, map[string][]BundleChildGame, error) {
	pkgs := []BundlePackage{}
	per := map[string][]BundleChildGame{}
	for _, id := range childIDs {
		list, err := s.ChildGames(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		per[id] = []BundleChildGame{}
		for _, c := range list {
			if w := weight(id, c.GameID); w > 0 {
				per[id] = append(per[id], BundleChildGame{c.GameID, w, c.MinSecondsPerPuzzle, c.Settings})
			}
		}
	}
	all, err := s.List(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, g := range all {
		v := g.Versions[0]
		pkgs = append(pkgs, BundlePackageOf(v))
	}
	sortPkgs(pkgs)
	return pkgs, per, nil
}

func sortPkgs(p []BundlePackage) {
	for i := 1; i < len(p); i++ {
		for j := i; j > 0 && p[j].GameID < p[j-1].GameID; j-- {
			p[j], p[j-1] = p[j-1], p[j]
		}
	}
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
	AwardedSeconds  int            `json:"awardedSeconds" minimum:"0" maximum:"3600"`
	PlayedAt        string         `json:"playedAt" format:"date-time"`
	// Spec 2.0 graded results, reported by the game; never used for the reward.
	Score      *float64       `json:"score,omitempty" required:"false"`
	MaxScore   *float64       `json:"maxScore,omitempty" required:"false"`
	Stars      *int           `json:"stars,omitempty" required:"false" minimum:"0" maximum:"5"`
	DurationMs *int64         `json:"durationMs,omitempty" required:"false" minimum:"0"`
	Telemetry  map[string]any `json:"telemetry,omitempty" required:"false" doc:"The game's telemetryKeys values"`
}

const sessionCols = `id, coalesce(child_id, ''), coalesce(device_id, ''), game_id, version, package_hash, grade, seed, settings_json,
		replay_state_json, passed, awarded_seconds, played_at, score, max_score, stars, duration_ms, telemetry_json`

func scanSession(r interface{ Scan(...any) error }) (Session, error) {
	var x Session
	var sj, tj string
	err := r.Scan(&x.ID, &x.ChildID, &x.DeviceID, &x.GameID, &x.Version, &x.PackageHash, &x.Grade, &x.Seed, &sj, &x.ReplayStateJSON,
		&x.Passed, &x.AwardedSeconds, &x.PlayedAt, &x.Score, &x.MaxScore, &x.Stars, &x.DurationMs, &tj)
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
		v, err := s.Version(ctx, x.GameID, x.Version)
		if errors.Is(err, ErrNotFound) || (err == nil && v.PackageHash != x.PackageHash) {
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
			replay_state_json, passed, awarded_seconds, played_at, received_at, score, max_score, stars, duration_ms, telemetry_json)
			SELECT ?, (SELECT id FROM child WHERE id = ?), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ? ON CONFLICT (id) DO NOTHING`,
			x.ID, x.ChildID, deviceID, x.GameID, x.Version, x.PackageHash, x.Grade, x.Seed, string(sj), x.ReplayStateJSON, x.Passed, x.AwardedSeconds, x.PlayedAt, now(),
			x.Score, x.MaxScore, x.Stars, x.DurationMs, tj)
		if err != nil {
			return stored, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			stored++
		}
	}
	return stored, nil
}

// Sessions lists sessions, newest first, optionally for one child and game.
func (s *Store) Sessions(ctx context.Context, childID, gameID string, limit int) ([]Session, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+sessionCols+` FROM custom_game_session
		WHERE (? = '' OR child_id = ?) AND (? = '' OR game_id = ?) ORDER BY played_at DESC LIMIT ?`, childID, childID, gameID, gameID, limit)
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

// Session returns one session.
func (s *Store) Session(ctx context.Context, id string) (*Session, error) {
	x, err := scanSession(s.DB.QueryRowContext(ctx, `SELECT `+sessionCols+` FROM custom_game_session WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &x, err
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
