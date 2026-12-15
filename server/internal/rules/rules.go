// Package rules stores children, schedules, app groups, device assignments and override PINs,
// and builds the rules bundle a device enforces offline (docs/spec/rules-and-time.md).
//
// The bundle uses snake_case field names, matching the data model and the Android domain
// module; the guardian API uses camelCase like the rest of /api/v1.
package rules

import (
	"github.com/Cerothen/themis/server/internal/games"

	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Cerothen/themis/server/internal/ids"
)

// Errors returned to callers.
var (
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("invalid")
)

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, a...)...)
}

// Child is a person whose time is limited.
type Child struct {
	ID        string `json:"id"`
	Name      string `json:"name" minLength:"1" maxLength:"100"`
	Grade     string `json:"grade" enum:",JK,SK,1,2,3,4,5,6,7,8" doc:"School grade, used by the earning questions"`
	BirthYear *int   `json:"birthYear,omitempty"`
	Color     string `json:"color" doc:"#rrggbb, or empty for an automatic colour"`
	CreatedAt string `json:"createdAt,omitempty" format:"date-time"`
	// CredentialKind is what the child enters on a shared tablet: nothing, a PIN or a password.
	CredentialKind string `json:"credentialKind,omitempty" enum:"none,pin,password" readOnly:"true"`
	// Avatar is the profile picture's hash, to tell when it changed; empty when there is none.
	Avatar string `json:"avatar,omitempty" readOnly:"true" doc:"Profile picture hash; GET /children/{id}/avatar serves it"`
	// Accessibility preferences, passed to games (custom game spec 2.0 accessibilityPrefs).
	ReducedMotion  bool `json:"reducedMotion,omitempty" required:"false" doc:"No screen shake, flashes or strobing in games"`
	ColorblindMode bool `json:"colorblindMode,omitempty" required:"false" doc:"Games pair colours with shapes, icons or labels"`
	HighContrast   bool `json:"highContrast,omitempty" required:"false"`
}

// Window is one recurring time window of a schedule.
type Window struct {
	Days          int    `json:"days" minimum:"0" maximum:"127" doc:"Bit mask of start days: 1 = Monday ... 64 = Sunday"`
	Start         string `json:"start" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$" doc:"Local time HH:MM"`
	End           string `json:"end" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$" doc:"Local time HH:MM; at or before start runs past midnight"`
	Mode          string `json:"mode" enum:"unlimited,fixed,flexible,no_access"`
	LimitMinutes  int    `json:"limitMinutes,omitempty" minimum:"0" maximum:"1440"`
	Scope         string `json:"scope,omitempty" enum:"device,group" doc:"Whether the limit counts all apps or one app group"`
	GroupID       string `json:"groupId,omitempty"`
	AllowEarning  bool   `json:"allowEarning,omitempty"`
	AllowBank     bool   `json:"allowBank,omitempty"`
	LockStatusBar bool   `json:"lockStatusBar,omitempty" doc:"No access windows only: lock the status bar and Quick Settings"`
}

// Schedule is a named set of windows for one or more children.
type Schedule struct {
	ID       string   `json:"id"`
	ChildIDs []string `json:"childIds" doc:"The children it applies to"`
	Name     string   `json:"name" maxLength:"100"`
	Priority int      `json:"priority" doc:"Higher wins where windows overlap"`
	Enabled  bool     `json:"enabled"`
	Windows  []Window `json:"windows"`
}

// AppGroup is a named list of packages, for one child or (ChildID empty) shared.
type AppGroup struct {
	ID       string   `json:"id"`
	ChildID  string   `json:"childId,omitempty"`
	Name     string   `json:"name" minLength:"1" maxLength:"100"`
	Packages []string `json:"packages"`
}

// Assignment says which children use a device.
type Assignment struct {
	LoginMode      string   `json:"loginMode" enum:"default_child,ask"`
	DefaultChildID string   `json:"defaultChildId,omitempty"`
	ChildIDs       []string `json:"childIds" doc:"Children who may use the device; empty means every child"`
}

// Service is safe for concurrent use.
type Service struct {
	DB  *sql.DB
	key []byte // AES-256 key for override PINs at rest
	// Changed is called after every change that alters bundles.
	Changed func()
	// Games adds custom game packages and settings to bundles; nil leaves them out.
	Games *games.Store
}

// New loads (or creates) the PIN encryption key in dataDir/secret.key.
func New(db *sql.DB, dataDir string) (*Service, error) {
	path := filepath.Join(dataDir, "secret.key")
	key, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		key = make([]byte, 32)
		rand.Read(key)
		err = os.WriteFile(path, key, 0o600)
	}
	if err != nil {
		return nil, fmt.Errorf("secret key: %w", err)
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("secret key %s must be 32 bytes", path)
	}
	return &Service{DB: db, key: key}, nil
}

func (s *Service) bump(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE rules_revision SET revision = revision + 1 WHERE id = 1`)
	if err == nil && s.Changed != nil {
		s.Changed()
	}
	return err
}

// Bump raises the rules revision so tablets fetch new rules.
func (s *Service) Bump(ctx context.Context) error { return s.bump(ctx) }

// Revision is the current rules revision.
func (s *Service) Revision(ctx context.Context) (int64, error) {
	var r int64
	err := s.DB.QueryRowContext(ctx, `SELECT revision FROM rules_revision WHERE id = 1`).Scan(&r)
	return r, err
}

func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// --- Children ------------------------------------------------------------------------------

func (s *Service) Children(ctx context.Context) ([]Child, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.name, c.grade, c.birth_year, c.color, c.created_at, coalesce(k.kind, 'none'), coalesce(a.sha256, ''),
		c.reduced_motion, c.colorblind_mode, c.high_contrast
		FROM child c LEFT JOIN child_credential k ON k.child_id = c.id LEFT JOIN child_avatar a ON a.child_id = c.id ORDER BY c.name, c.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Child{}
	for rows.Next() {
		var c Child
		var by sql.NullInt64
		if err := rows.Scan(&c.ID, &c.Name, &c.Grade, &by, &c.Color, &c.CreatedAt, &c.CredentialKind, &c.Avatar, &c.ReducedMotion, &c.ColorblindMode, &c.HighContrast); err != nil {
			return nil, err
		}
		if by.Valid {
			v := int(by.Int64)
			c.BirthYear = &v
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) Child(ctx context.Context, id string) (*Child, error) {
	list, err := s.Children(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range list {
		if c.ID == id {
			return &c, nil
		}
	}
	return nil, ErrNotFound
}

func (s *Service) SaveChild(ctx context.Context, c *Child) error {
	if c.ID == "" {
		c.ID = ids.New()
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO child (id, name, grade, birth_year, color, reduced_motion, colorblind_mode, high_contrast) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			c.ID, c.Name, c.Grade, c.BirthYear, c.Color, c.ReducedMotion, c.ColorblindMode, c.HighContrast); err != nil {
			return err
		}
	} else if err := affected(s.DB.ExecContext(ctx, `UPDATE child SET name = ?, grade = ?, birth_year = ?, color = ?, reduced_motion = ?, colorblind_mode = ?, high_contrast = ? WHERE id = ?`,
		c.Name, c.Grade, c.BirthYear, c.Color, c.ReducedMotion, c.ColorblindMode, c.HighContrast, c.ID)); err != nil {
		return err
	}
	return s.bump(ctx)
}

func (s *Service) DeleteChild(ctx context.Context, id string) error {
	if err := affected(s.DB.ExecContext(ctx, `DELETE FROM child WHERE id = ?`, id)); err != nil {
		return err
	}
	return s.bump(ctx)
}

// SetCredential sets how a child identifies on a shared tablet. A PIN is 4 to 12 digits; a
// password at least 4 characters. The secret is stored as a PBKDF2 hash the device can check.
func (s *Service) SetCredential(ctx context.Context, childID, kind, secret string) error {
	if _, err := s.Child(ctx, childID); err != nil {
		return err
	}
	hash := ""
	switch kind {
	case "none":
	case "pin":
		if len(secret) < 4 || len(secret) > 12 || strings.Trim(secret, "0123456789") != "" {
			return invalid("a PIN is 4 to 12 digits")
		}
	case "password":
		if len([]rune(secret)) < 4 {
			return invalid("a password needs at least 4 characters")
		}
	default:
		return invalid("unknown credential kind %q", kind)
	}
	if kind != "none" {
		salt := make([]byte, 16)
		rand.Read(salt)
		var err error
		if hash, err = HashPIN(secret, salt, PinIterations); err != nil {
			return err
		}
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO child_credential (child_id, kind, secret_hash) VALUES (?, ?, ?)
		ON CONFLICT (child_id) DO UPDATE SET kind = excluded.kind, secret_hash = excluded.secret_hash`, childID, kind, hash); err != nil {
		return err
	}
	return s.bump(ctx)
}

func (s *Service) credentialHashes(ctx context.Context) (map[string]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT child_id, secret_hash FROM child_credential WHERE kind <> 'none'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, h string
		if err := rows.Scan(&id, &h); err != nil {
			return nil, err
		}
		out[id] = h
	}
	return out, rows.Err()
}

// --- Schedules -----------------------------------------------------------------------------

func validateWindows(ws []Window, groups map[string]bool) error {
	for i, w := range ws {
		if _, err := time.Parse("15:04", w.Start); err != nil {
			return invalid("window %d: start %q", i, w.Start)
		}
		if _, err := time.Parse("15:04", w.End); err != nil {
			return invalid("window %d: end %q", i, w.End)
		}
		if w.Days < 0 || w.Days > 127 {
			return invalid("window %d: days out of range", i)
		}
		if !slices.Contains([]string{"unlimited", "fixed", "flexible", "no_access"}, w.Mode) {
			return invalid("window %d: mode %q", i, w.Mode)
		}
		if w.Scope == "group" && !groups[w.GroupID] {
			return invalid("window %d: unknown app group %q", i, w.GroupID)
		}
		if w.LockStatusBar && w.Mode != "no_access" {
			return invalid("window %d: lockStatusBar applies to no_access windows only", i)
		}
	}
	return nil
}

func (s *Service) groupIDs(ctx context.Context) (map[string]bool, error) {
	gs, err := s.Groups(ctx)
	if err != nil {
		return nil, err
	}
	m := map[string]bool{}
	for _, g := range gs {
		m[g.ID] = true
	}
	return m, nil
}

// Schedules lists schedules with their windows, all of them when childID is empty.
func (s *Service) Schedules(ctx context.Context, childID string) ([]Schedule, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, priority, enabled FROM schedule
		WHERE ? = '' OR id IN (SELECT schedule_id FROM schedule_child WHERE child_id = ?) ORDER BY priority DESC, name, id`, childID, childID)
	if err != nil {
		return nil, err
	}
	out := []Schedule{}
	index := map[string]int{}
	for rows.Next() {
		sc := Schedule{Windows: []Window{}, ChildIDs: []string{}}
		if err := rows.Scan(&sc.ID, &sc.Name, &sc.Priority, &sc.Enabled); err != nil {
			rows.Close()
			return nil, err
		}
		index[sc.ID] = len(out)
		out = append(out, sc)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// One connection: read children and windows after the schedule rows are closed.
	crows, err := s.DB.QueryContext(ctx, `SELECT sc.schedule_id, sc.child_id FROM schedule_child sc JOIN child c ON c.id = sc.child_id ORDER BY c.name, c.id`)
	if err != nil {
		return nil, err
	}
	for crows.Next() {
		var sid, cid string
		if err := crows.Scan(&sid, &cid); err != nil {
			crows.Close()
			return nil, err
		}
		if i, ok := index[sid]; ok {
			out[i].ChildIDs = append(out[i].ChildIDs, cid)
		}
	}
	crows.Close()
	if err := crows.Err(); err != nil {
		return nil, err
	}
	wrows, err := s.DB.QueryContext(ctx, `SELECT w.schedule_id, w.days_mask, w.start_local, w.end_local, w.mode, w.limit_minutes, w.scope,
		coalesce(w.group_id, ''), w.allow_earning, w.allow_bank, w.lock_status_bar
		FROM schedule_window w
		WHERE ? = '' OR w.schedule_id IN (SELECT schedule_id FROM schedule_child WHERE child_id = ?) ORDER BY w.schedule_id, w.position`, childID, childID)
	if err != nil {
		return nil, err
	}
	defer wrows.Close()
	for wrows.Next() {
		var id string
		var w Window
		if err := wrows.Scan(&id, &w.Days, &w.Start, &w.End, &w.Mode, &w.LimitMinutes, &w.Scope, &w.GroupID, &w.AllowEarning, &w.AllowBank, &w.LockStatusBar); err != nil {
			return nil, err
		}
		if i, ok := index[id]; ok {
			out[i].Windows = append(out[i].Windows, w)
		}
	}
	return out, wrows.Err()
}

func (s *Service) Schedule(ctx context.Context, id string) (*Schedule, error) {
	all, err := s.Schedules(ctx, "")
	if err != nil {
		return nil, err
	}
	for _, sc := range all {
		if sc.ID == id {
			return &sc, nil
		}
	}
	return nil, ErrNotFound
}

func (s *Service) SaveSchedule(ctx context.Context, sc *Schedule) error {
	groups, err := s.groupIDs(ctx)
	if err != nil {
		return err
	}
	if err := validateWindows(sc.Windows, groups); err != nil {
		return err
	}
	if len(sc.ChildIDs) == 0 {
		return invalid("choose at least one child")
	}
	for _, c := range sc.ChildIDs {
		if _, err := s.Child(ctx, c); err != nil {
			return invalid("unknown child %q", c)
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if sc.ID == "" {
		sc.ID = ids.New()
		_, err = tx.ExecContext(ctx, `INSERT INTO schedule (id, name, priority, enabled) VALUES (?, ?, ?, ?)`,
			sc.ID, sc.Name, sc.Priority, sc.Enabled)
	} else {
		err = affected(tx.ExecContext(ctx, `UPDATE schedule SET name = ?, priority = ?, enabled = ? WHERE id = ?`, sc.Name, sc.Priority, sc.Enabled, sc.ID))
	}
	if err != nil {
		return err
	}
	// Add the new children before removing old ones: a schedule left with none is deleted.
	keep := map[string]bool{}
	for _, c := range sc.ChildIDs {
		keep[c] = true
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO schedule_child (schedule_id, child_id) VALUES (?, ?)`, sc.ID, c); err != nil {
			return err
		}
	}
	crows, err := tx.QueryContext(ctx, `SELECT child_id FROM schedule_child WHERE schedule_id = ?`, sc.ID)
	if err != nil {
		return err
	}
	var drop []string
	for crows.Next() {
		var c string
		if err := crows.Scan(&c); err != nil {
			crows.Close()
			return err
		}
		if !keep[c] {
			drop = append(drop, c)
		}
	}
	crows.Close()
	for _, c := range drop {
		if _, err := tx.ExecContext(ctx, `DELETE FROM schedule_child WHERE schedule_id = ? AND child_id = ?`, sc.ID, c); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM schedule_window WHERE schedule_id = ?`, sc.ID); err != nil {
		return err
	}
	for i, w := range sc.Windows {
		b := fromAPI(w)
		if _, err := tx.ExecContext(ctx, `INSERT INTO schedule_window (schedule_id, position, days_mask, start_local, end_local, mode,
			limit_minutes, scope, group_id, allow_earning, allow_bank, lock_status_bar) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			sc.ID, i, b.Days, b.Start, b.End, b.Mode, b.LimitMinutes, b.Scope, nullable(b.GroupID), b.AllowEarning, b.AllowBank, b.LockStatusBar); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.bump(ctx)
}

func (s *Service) DeleteSchedule(ctx context.Context, id string) error {
	if err := affected(s.DB.ExecContext(ctx, `DELETE FROM schedule WHERE id = ?`, id)); err != nil {
		return err
	}
	return s.bump(ctx)
}

// --- App groups and always-allowed ------------------------------------------------------------

func (s *Service) Groups(ctx context.Context) ([]AppGroup, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, coalesce(child_id, ''), name FROM app_group ORDER BY name, id`)
	if err != nil {
		return nil, err
	}
	out := []AppGroup{}
	index := map[string]int{}
	for rows.Next() {
		g := AppGroup{Packages: []string{}}
		if err := rows.Scan(&g.ID, &g.ChildID, &g.Name); err != nil {
			rows.Close()
			return nil, err
		}
		index[g.ID] = len(out)
		out = append(out, g)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	mrows, err := s.DB.QueryContext(ctx, `SELECT group_id, package_name FROM app_group_member ORDER BY group_id, package_name`)
	if err != nil {
		return nil, err
	}
	defer mrows.Close()
	for mrows.Next() {
		var id, p string
		if err := mrows.Scan(&id, &p); err != nil {
			return nil, err
		}
		if i, ok := index[id]; ok {
			out[i].Packages = append(out[i].Packages, p)
		}
	}
	return out, mrows.Err()
}

func cleanPackages(p []string) []string {
	out := []string{}
	for _, x := range p {
		if x = strings.TrimSpace(x); x != "" && !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	slices.Sort(out)
	return out
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (s *Service) SaveGroup(ctx context.Context, g *AppGroup) error {
	g.Packages = cleanPackages(g.Packages)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if g.ID == "" {
		g.ID = ids.New()
		_, err = tx.ExecContext(ctx, `INSERT INTO app_group (id, child_id, name) VALUES (?, ?, ?)`, g.ID, nullable(g.ChildID), g.Name)
	} else {
		err = affected(tx.ExecContext(ctx, `UPDATE app_group SET child_id = ?, name = ? WHERE id = ?`, nullable(g.ChildID), g.Name, g.ID))
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM app_group_member WHERE group_id = ?`, g.ID); err != nil {
		return err
	}
	for _, p := range g.Packages {
		if _, err := tx.ExecContext(ctx, `INSERT INTO app_group_member (group_id, package_name) VALUES (?, ?)`, g.ID, p); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.bump(ctx)
}

func (s *Service) DeleteGroup(ctx context.Context, id string) error {
	used, err := s.Schedules(ctx, "")
	if err != nil {
		return err
	}
	for _, sc := range used {
		for _, w := range sc.Windows {
			if w.GroupID == id {
				return invalid("app group is used by schedule %q", sc.Name)
			}
		}
	}
	if err := affected(s.DB.ExecContext(ctx, `DELETE FROM app_group WHERE id = ?`, id)); err != nil {
		return err
	}
	return s.bump(ctx)
}

// AlwaysAllowed lists packages never blocked for childID ("" = every child, stored as NULL).
func (s *Service) AlwaysAllowed(ctx context.Context, childID string) ([]string, error) {
	return s.packageList(ctx, "always_allowed", childID)
}

func (s *Service) SetAlwaysAllowed(ctx context.Context, childID string, pkgs []string) error {
	return s.setPackageList(ctx, "always_allowed", childID, pkgs)
}

// AlwaysBlocked lists packages never allowed for childID ("" = every child, stored as NULL).
func (s *Service) AlwaysBlocked(ctx context.Context, childID string) ([]string, error) {
	return s.packageList(ctx, "always_blocked", childID)
}

func (s *Service) SetAlwaysBlocked(ctx context.Context, childID string, pkgs []string) error {
	return s.setPackageList(ctx, "always_blocked", childID, pkgs)
}

// packageList reads one of the package tables (always_allowed, always_blocked); table is a constant.
func (s *Service) packageList(ctx context.Context, table, childID string) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT package_name FROM `+table+` WHERE child_id IS ? ORDER BY package_name`, nullable(childID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Service) setPackageList(ctx context.Context, table, childID string, pkgs []string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE child_id IS ?`, nullable(childID)); err != nil {
		return err
	}
	for _, p := range cleanPackages(pkgs) {
		if _, err := tx.ExecContext(ctx, `INSERT INTO `+table+` (child_id, package_name) VALUES (?, ?)`, nullable(childID), p); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.bump(ctx)
}

// --- Device assignment ---------------------------------------------------------------------

func (s *Service) Assignment(ctx context.Context, deviceID string) (*Assignment, error) {
	a := &Assignment{LoginMode: "default_child", ChildIDs: []string{}}
	var def sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT login_mode, default_child_id FROM device_assignment WHERE device_id = ?`, deviceID).Scan(&a.LoginMode, &def)
	if errors.Is(err, sql.ErrNoRows) {
		return a, nil
	}
	if err != nil {
		return nil, err
	}
	a.DefaultChildID = def.String
	rows, err := s.DB.QueryContext(ctx, `SELECT child_id FROM device_assignment_child WHERE device_id = ? ORDER BY child_id`, deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		a.ChildIDs = append(a.ChildIDs, id)
	}
	return a, rows.Err()
}

func (s *Service) SetAssignment(ctx context.Context, deviceID string, a *Assignment) error {
	known, err := s.Children(ctx)
	if err != nil {
		return err
	}
	has := func(id string) bool { return slices.ContainsFunc(known, func(c Child) bool { return c.ID == id }) }
	for _, id := range a.ChildIDs {
		if !has(id) {
			return invalid("unknown child %q", id)
		}
	}
	if a.DefaultChildID != "" && !has(a.DefaultChildID) {
		return invalid("unknown default child")
	}
	if a.ChildIDs == nil {
		a.ChildIDs = []string{}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO device_assignment (device_id, login_mode, default_child_id) VALUES (?, ?, ?)
		ON CONFLICT (device_id) DO UPDATE SET login_mode = excluded.login_mode, default_child_id = excluded.default_child_id`,
		deviceID, a.LoginMode, nullable(a.DefaultChildID)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM device_assignment_child WHERE device_id = ?`, deviceID); err != nil {
		return err
	}
	for _, id := range a.ChildIDs {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO device_assignment_child (device_id, child_id) VALUES (?, ?)`, deviceID, id); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.bump(ctx)
}

// --- Override PIN --------------------------------------------------------------------------

// PinIterations matches the Android PinHash default.
const PinIterations = 120_000

// HashPIN encodes a PIN the way the Android domain module's PinHash.decode reads it.
func HashPIN(pin string, salt []byte, iterations int) (string, error) {
	h, err := pbkdf2.Key(sha256.New, pin, salt, iterations, 32)
	if err != nil {
		return "", err
	}
	b := base64.RawStdEncoding
	return fmt.Sprintf("pbkdf2$%d$%s$%s", iterations, b.EncodeToString(salt), b.EncodeToString(h)), nil
}

func (s *Service) seal(plain []byte) []byte {
	block, _ := aes.NewCipher(s.key)
	g, _ := cipher.NewGCM(block)
	nonce := make([]byte, g.NonceSize())
	rand.Read(nonce)
	return g.Seal(nonce, nonce, plain, nil)
}

func (s *Service) open(sealed []byte) ([]byte, error) {
	block, _ := aes.NewCipher(s.key)
	g, _ := cipher.NewGCM(block)
	if len(sealed) < g.NonceSize() {
		return nil, errors.New("short ciphertext")
	}
	return g.Open(nil, sealed[:g.NonceSize()], sealed[g.NonceSize():], nil)
}

// RotatePIN sets a new random 6-digit PIN for a device and returns it.
func (s *Service) RotatePIN(ctx context.Context, deviceID string) (string, error) {
	n, _ := rand.Int(rand.Reader, big.NewInt(1_000_000))
	pin := fmt.Sprintf("%06d", n.Int64())
	salt := make([]byte, 16)
	rand.Read(salt)
	hash, err := HashPIN(pin, salt, PinIterations)
	if err != nil {
		return "", err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO device_override_pin (device_id, pin_encrypted, pin_hash) VALUES (?, ?, ?)
		ON CONFLICT (device_id) DO UPDATE SET pin_encrypted = excluded.pin_encrypted, pin_hash = excluded.pin_hash,
		rotated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')`, deviceID, s.seal([]byte(pin)), hash)
	if err != nil {
		return "", err
	}
	return pin, s.bump(ctx)
}

// PIN returns a device's override PIN and when it was set, creating one on first use.
func (s *Service) PIN(ctx context.Context, deviceID string) (string, string, error) {
	var sealed []byte
	var at string
	err := s.DB.QueryRowContext(ctx, `SELECT pin_encrypted, rotated_at FROM device_override_pin WHERE device_id = ?`, deviceID).Scan(&sealed, &at)
	if errors.Is(err, sql.ErrNoRows) {
		if _, err := s.RotatePIN(ctx, deviceID); err != nil {
			return "", "", err
		}
		return s.PIN(ctx, deviceID)
	}
	if err != nil {
		return "", "", err
	}
	pin, err := s.open(sealed)
	return string(pin), at, err
}

func (s *Service) pinHash(ctx context.Context, deviceID string) (string, error) {
	var h string
	err := s.DB.QueryRowContext(ctx, `SELECT pin_hash FROM device_override_pin WHERE device_id = ?`, deviceID).Scan(&h)
	if errors.Is(err, sql.ErrNoRows) {
		if _, err := s.RotatePIN(ctx, deviceID); err != nil {
			return "", err
		}
		return s.pinHash(ctx, deviceID)
	}
	return h, err
}
