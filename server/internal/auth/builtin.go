package auth

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/alexedwards/argon2id"

	"github.com/Cerothen/themis/server/internal/ids"
)

// Sign-in errors.
var (
	ErrBadLogin     = errors.New("auth: wrong username or password")
	ErrNoAccount    = errors.New("auth: no account for this identity")
	ErrDisabled     = errors.New("auth: account disabled")
	ErrWeakPassword = errors.New("auth: password must be at least 8 characters")
	ErrDomain       = errors.New("auth: email domain not allowed")
)

// LockedError says sign-in is throttled until Until.
type LockedError struct{ Until time.Time }

func (e *LockedError) Error() string { return "auth: too many failed sign-ins, try again later" }

// MaxLock is the longest a throttled account or address waits.
const MaxLock = 15 * time.Minute

// dummyHash keeps the time of a sign-in for an unknown user close to a real one.
var dummyHash, _ = argon2id.CreateHash("not-a-password", argon2id.DefaultParams)

func normalUsername(u string) string { return strings.ToLower(strings.TrimSpace(u)) }

// hashing bounds how many passwords are checked at once: each takes 64 MB, and anybody may ask.
var hashing = make(chan struct{}, 4)

func checkPassword(ctx context.Context, password, hashed string) (bool, error) {
	select {
	case hashing <- struct{}{}:
	case <-ctx.Done():
		return false, ctx.Err()
	}
	defer func() { <-hashing }()
	return argon2id.ComparePasswordAndHash(password, hashed)
}

// LoginBuiltin checks a username and password. Failures count against the
// account and the address; after Security.LoginMaxFailures (default 5) each
// further failure locks both for twice as long, from one minute up to MaxLock.
func (s *Service) LoginBuiltin(ctx context.Context, username, password, addr string) (*Principal, error) {
	if !s.Cfg.Auth.Builtin.Enabled {
		return nil, ErrBadLogin
	}
	username = normalUsername(username)
	keys := []string{"user:" + username, "addr:" + addr}
	if err := s.attempt(ctx, keys); err != nil {
		return nil, err
	}
	var uid, hashed string
	err := s.DB.QueryRowContext(ctx, `SELECT user_id, password_hash FROM user_identity WHERE provider = 'builtin' AND issuer = '' AND subject = ?`, username).Scan(&uid, &hashed)
	if errors.Is(err, sql.ErrNoRows) {
		_, _ = checkPassword(ctx, password, dummyHash)
		return nil, ErrBadLogin
	}
	if err != nil {
		return nil, err
	}
	ok, err := checkPassword(ctx, password, hashed)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrBadLogin
	}
	if err := s.succeeded(ctx, keys); err != nil {
		return nil, err
	}
	p, err := s.Load(ctx, uid)
	if err != nil {
		return nil, err
	}
	_, _ = s.DB.ExecContext(ctx, `UPDATE user_identity SET last_used_at = ? WHERE provider = 'builtin' AND subject = ?`, ts(s.Now()), username)
	p.Provider = "builtin"
	return p, nil
}

// attempt counts a try before it is checked, so that many at the same time can't slip past the
// limit together. succeeded takes it back.
func (s *Service) attempt(ctx context.Context, keys []string) error {
	max := s.Cfg.Security.LoginMaxFailures
	if max <= 0 {
		max = 5
	}
	now := s.Now()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, k := range keys {
		var until sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT locked_until FROM login_attempt WHERE key = ?`, k).Scan(&until)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if until.Valid {
			if t, err := time.Parse(time.RFC3339, until.String); err == nil && now.Before(t) {
				return &LockedError{Until: t}
			}
		}
	}
	// Names that nobody has would pile up otherwise.
	if _, err := tx.ExecContext(ctx, `DELETE FROM login_attempt WHERE updated_at < ?`, ts(now.Add(-24*time.Hour))); err != nil {
		return err
	}
	for _, k := range keys {
		var n int
		if err := tx.QueryRowContext(ctx, `INSERT INTO login_attempt (key, failures, updated_at) VALUES (?, 1, ?)
			ON CONFLICT (key) DO UPDATE SET failures = failures + 1, updated_at = excluded.updated_at RETURNING failures`, k, ts(now)).Scan(&n); err != nil {
			return err
		}
		if n >= max {
			d := min(time.Minute<<min(n-max, 4), MaxLock)
			if _, err := tx.ExecContext(ctx, `UPDATE login_attempt SET locked_until = ? WHERE key = ?`, ts(now.Add(d)), k); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *Service) succeeded(ctx context.Context, keys []string) error {
	for _, k := range keys {
		if _, err := s.DB.ExecContext(ctx, `DELETE FROM login_attempt WHERE key = ?`, k); err != nil {
			return err
		}
	}
	return nil
}

// CreateBuiltinUser adds a user with a username and password. isAdmin makes
// an application administrator; everyone else starts with no permissions.
func (s *Service) CreateBuiltinUser(ctx context.Context, username, name, password string, isAdmin bool) (string, error) {
	return s.CreateBuiltinUserWith(ctx, username, name, password, isAdmin, nil)
}

// ErrSetUp means that the server has an administrator already.
var ErrSetUp = errors.New("auth: already set up")

// CreateFirstUser makes the first administrator, and only ever the first: of two requests at the
// same time one is refused.
func (s *Service) CreateFirstUser(ctx context.Context, username, name, password string) (string, error) {
	return s.CreateBuiltinUserWith(ctx, username, name, password, true, func(tx *sql.Tx, id string) error {
		var others int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM user WHERE id <> ?`, id).Scan(&others); err != nil {
			return err
		}
		if others > 0 {
			return ErrSetUp
		}
		return nil
	})
}

// CreateBuiltinUserWith is CreateBuiltinUser with more to do in the same transaction.
func (s *Service) CreateBuiltinUserWith(ctx context.Context, username, name, password string, isAdmin bool, also func(tx *sql.Tx, id string) error) (string, error) {
	username = normalUsername(username)
	if username == "" {
		return "", errors.New("auth: username required")
	}
	if utf8.RuneCountInString(password) < 8 {
		return "", ErrWeakPassword
	}
	h, err := argon2id.CreateHash(password, argon2id.DefaultParams)
	if err != nil {
		return "", err
	}
	if name == "" {
		name = username
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	id := ids.New()
	if _, err := tx.ExecContext(ctx, `INSERT INTO user (id, name, username, is_admin) VALUES (?, ?, ?, ?)`, id, name, username, isAdmin); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO user_identity (user_id, provider, subject, password_hash) VALUES (?, 'builtin', ?, ?)`, id, username, h); err != nil {
		return "", err
	}
	if also != nil {
		if err := also(tx, id); err != nil {
			return "", err
		}
	}
	return id, tx.Commit()
}

// SetPassword sets (or adds) a user's built-in password and signs out their
// other sessions; keep is the session to leave signed in ("" for none).
func (s *Service) SetPassword(ctx context.Context, userID, password, keep string) error {
	if utf8.RuneCountInString(password) < 8 {
		return ErrWeakPassword
	}
	h, err := argon2id.CreateHash(password, argon2id.DefaultParams)
	if err != nil {
		return err
	}
	var username string
	if err := s.DB.QueryRowContext(ctx, `SELECT username FROM user WHERE id = ?`, userID).Scan(&username); err != nil {
		return err
	}
	if username == "" {
		return errors.New("auth: set a username first")
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO user_identity (user_id, provider, subject, password_hash) VALUES (?, 'builtin', ?, ?)
		ON CONFLICT (provider, issuer, subject) DO UPDATE SET password_hash = excluded.password_hash WHERE user_id = excluded.user_id`, userID, username, h); err != nil {
		return err
	}
	return s.RevokeSessions(ctx, userID, keep)
}

// UserCount is the number of users (the first-run wizard runs at zero).
func (s *Service) UserCount(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM user`).Scan(&n)
	return n, err
}
