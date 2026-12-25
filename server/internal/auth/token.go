package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/Cerothen/themis/server/internal/ids"
)

// TokenPrefix starts every personal access token, so leaked tokens are easy to spot.
const TokenPrefix = "thm_"

// CreateToken makes a personal access token. perms narrows it to those
// permissions (empty: everything the user may do); a nil expires never
// expires. The plain token is returned once and only its hash is kept.
func (s *Service) CreateToken(ctx context.Context, userID, name string, perms []string, expires *time.Time) (id, token string, err error) {
	if perms == nil {
		perms = []string{}
	}
	pj, _ := json.Marshal(perms)
	var exp any
	if expires != nil {
		exp = ts(*expires)
	}
	id, token = ids.New(), TokenPrefix+randomString()
	_, err = s.DB.ExecContext(ctx, `INSERT INTO personal_token (id, user_id, name, token_hash, permissions_json, expires_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, userID, name, hash(token), string(pj), exp, ts(s.Now()))
	return id, token, err
}

// RevokeToken revokes one of a user's tokens.
func (s *Service) RevokeToken(ctx context.Context, userID, id string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE personal_token SET revoked_at = ? WHERE id = ? AND user_id = ? AND revoked_at IS NULL`, ts(s.Now()), id, userID)
	return err
}

// RevokeTokens revokes all of a user's tokens.
func (s *Service) RevokeTokens(ctx context.Context, userID string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE personal_token SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, ts(s.Now()), userID)
	return err
}

func (s *Service) resolveToken(ctx context.Context, token string) (*Principal, error) {
	if !strings.HasPrefix(token, TokenPrefix) {
		return nil, ErrUnauthenticated
	}
	var id, uid, pj string
	var exp sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT id, user_id, permissions_json, expires_at FROM personal_token WHERE token_hash = ? AND revoked_at IS NULL`, hash(token)).
		Scan(&id, &uid, &pj, &exp)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUnauthenticated
	}
	if err != nil {
		return nil, err
	}
	now := s.Now()
	if exp.Valid {
		if t, err := time.Parse(time.RFC3339, exp.String); err != nil || !now.Before(t) {
			return nil, ErrUnauthenticated
		}
	}
	p, err := s.Load(ctx, uid)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, ErrDisabled) {
		return nil, ErrUnauthenticated
	}
	if err != nil {
		return nil, err
	}
	var perms []string
	if err := json.Unmarshal([]byte(pj), &perms); err != nil {
		return nil, err
	}
	if len(perms) > 0 {
		p.tokenPerms = perms
	}
	p.Provider, p.TokenID = "token", id
	_, _ = s.DB.ExecContext(ctx, `UPDATE personal_token SET last_used_at = ? WHERE id = ?`, ts(now), id)
	return p, nil
}
