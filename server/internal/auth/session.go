package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"time"

	"github.com/Cerothen/themis/server/internal/ids"
)

const (
	sessUser   = "uid"
	sessSecret = "sk"
)

func randomString() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func hash(s string) []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}

// StartSession signs the user in on this browser: it renews the cookie token
// (no fixation) and records a user_session row for the Sessions list.
func (s *Service) StartSession(r *http.Request, userID, provider string) error {
	ctx := r.Context()
	if err := s.Sessions.RenewToken(ctx); err != nil {
		return err
	}
	secret, now := randomString(), s.Now()
	ua := r.UserAgent()
	if len(ua) > 300 {
		ua = ua[:300]
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO user_session (id, user_id, token_hash, provider, user_agent, address, created_at, last_seen_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		ids.New(), userID, hash(secret), provider, ua, s.ClientIP(r), ts(now), ts(now)); err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE user SET last_login_at = ? WHERE id = ?`, ts(now), userID); err != nil {
		return err
	}
	s.Sessions.Remove(ctx, sessPending)
	s.Sessions.Remove(ctx, sessConfirmed)
	s.Sessions.Put(ctx, sessUser, userID)
	s.Sessions.Put(ctx, sessSecret, secret)
	return nil
}

func (s *Service) resolveSession(ctx context.Context) (*Principal, error) {
	uid, secret := s.Sessions.GetString(ctx, sessUser), s.Sessions.GetString(ctx, sessSecret)
	if uid == "" || secret == "" {
		return nil, nil
	}
	var id, provider, seen string
	err := s.DB.QueryRowContext(ctx, `SELECT id, provider, last_seen_at FROM user_session WHERE token_hash = ? AND user_id = ?`, hash(secret), uid).
		Scan(&id, &provider, &seen)
	if errors.Is(err, sql.ErrNoRows) { // signed out from the Sessions list
		_ = s.Sessions.Destroy(ctx)
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p, err := s.Load(ctx, uid)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, ErrDisabled) {
		_ = s.Sessions.Destroy(ctx)
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.Provider, p.SessionID = provider, id
	if t, err := time.Parse(time.RFC3339, seen); err != nil || s.Now().Sub(t) > time.Minute {
		_, _ = s.DB.ExecContext(ctx, `UPDATE user_session SET last_seen_at = ? WHERE id = ?`, ts(s.Now()), id)
	}
	return p, nil
}

// Logout ends this browser's session.
func (s *Service) Logout(ctx context.Context) error {
	if secret := s.Sessions.GetString(ctx, sessSecret); secret != "" {
		if _, err := s.DB.ExecContext(ctx, `DELETE FROM user_session WHERE token_hash = ?`, hash(secret)); err != nil {
			return err
		}
	}
	return s.Sessions.Destroy(ctx)
}

// SessionInfo is one row of the Sessions list.
type SessionInfo struct {
	ID         string `json:"id"`
	Provider   string `json:"provider"`
	UserAgent  string `json:"userAgent"`
	Address    string `json:"address"`
	CreatedAt  string `json:"createdAt"`
	LastSeenAt string `json:"lastSeenAt"`
	Current    bool   `json:"current"`
}

// ListSessions lists a user's signed-in sessions, newest first; current marks
// the caller's own.
func (s *Service) ListSessions(ctx context.Context, userID, current string) ([]SessionInfo, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, provider, user_agent, address, created_at, last_seen_at FROM user_session WHERE user_id = ? ORDER BY last_seen_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SessionInfo{}
	for rows.Next() {
		var i SessionInfo
		if err := rows.Scan(&i.ID, &i.Provider, &i.UserAgent, &i.Address, &i.CreatedAt, &i.LastSeenAt); err != nil {
			return nil, err
		}
		i.Current = i.ID == current
		out = append(out, i)
	}
	return out, rows.Err()
}

// RevokeSessions signs a user out of the given sessions, or of every session
// but keep when ids is empty.
func (s *Service) RevokeSessions(ctx context.Context, userID, keep string, ids ...string) error {
	if len(ids) == 0 {
		_, err := s.DB.ExecContext(ctx, `DELETE FROM user_session WHERE user_id = ? AND id <> ?`, userID, keep)
		return err
	}
	for _, id := range ids {
		if _, err := s.DB.ExecContext(ctx, `DELETE FROM user_session WHERE user_id = ? AND id = ?`, userID, id); err != nil {
			return err
		}
	}
	return nil
}
