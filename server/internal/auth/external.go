package auth

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"github.com/Cerothen/themis/server/internal/ids"
)

// ExternalIdentity is a user vouched for by OIDC or a forward-auth proxy.
type ExternalIdentity struct {
	Provider      string // oidc or forward
	Issuer        string
	Subject       string
	Name          string
	Username      string
	Email         string
	EmailVerified bool
	Groups        []string
}

// SignInExternal finds the user linked to an identity. A first sign-in is
// linked to the account with the same verified email when linkByEmail is on,
// or gets a new account (with no permissions) when autoCreate is on, and is
// refused otherwise. Every sign-in re-syncs the user's membership of the
// permission groups that name an IdP claim.
func (s *Service) SignInExternal(ctx context.Context, id ExternalIdentity, autoCreate, linkByEmail bool) (*Principal, error) {
	if id.Subject == "" {
		return nil, ErrNoAccount
	}
	email := strings.ToLower(strings.TrimSpace(id.Email))
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var uid string
	err = tx.QueryRowContext(ctx, `SELECT user_id FROM user_identity WHERE provider = ? AND issuer = ? AND subject = ?`, id.Provider, id.Issuer, id.Subject).Scan(&uid)
	switch {
	case err == nil:
	case !errors.Is(err, sql.ErrNoRows):
		return nil, err
	default:
		if linkByEmail && id.EmailVerified && email != "" {
			err := tx.QueryRowContext(ctx, `SELECT id FROM user WHERE lower(email) = ? AND (SELECT count(*) FROM user WHERE lower(email) = ?) = 1`, email, email).Scan(&uid)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
		}
		if uid == "" {
			if !autoCreate {
				return nil, ErrNoAccount
			}
			uid = ids.New()
			name := firstNonEmpty(id.Name, id.Username, email, id.Subject)
			if len([]rune(name)) > 120 {
				name = string([]rune(name)[:120])
			}
			var taken int
			username := normalUsername(id.Username)
			if username != "" {
				_ = tx.QueryRowContext(ctx, `SELECT count(*) FROM user WHERE username = ?`, username).Scan(&taken)
			}
			if taken > 0 {
				username = ""
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO user (id, name, username, email) VALUES (?, ?, ?, ?)`, uid, name, username, email); err != nil {
				return nil, err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO user_identity (user_id, provider, issuer, subject) VALUES (?, ?, ?, ?)`, uid, id.Provider, id.Issuer, id.Subject); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE user_identity SET email = ?, last_used_at = ? WHERE provider = ? AND issuer = ? AND subject = ?`,
		email, ts(s.Now()), id.Provider, id.Issuer, id.Subject); err != nil {
		return nil, err
	}
	if err := syncGroups(ctx, tx, uid, id.Groups); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	p, err := s.Load(ctx, uid)
	if err != nil {
		return nil, err
	}
	p.Provider = id.Provider
	return p, nil
}

// syncGroups adds the user to every group whose idp_claim is among claims
// (at the end of their order) and removes them from claim groups that no
// longer match. Groups without an idp_claim are left alone.
func syncGroups(ctx context.Context, tx *sql.Tx, uid string, claims []string) error {
	rows, err := tx.QueryContext(ctx, `SELECT g.id, g.idp_claim, ug.user_id IS NOT NULL FROM perm_group g
		LEFT JOIN user_group ug ON ug.group_id = g.id AND ug.user_id = ? WHERE g.idp_claim <> '' ORDER BY g.name, g.id`, uid)
	if err != nil {
		return err
	}
	type g struct {
		id, claim string
		member    bool
	}
	var gs []g
	for rows.Next() {
		var x g
		if err := rows.Scan(&x.id, &x.claim, &x.member); err != nil {
			rows.Close()
			return err
		}
		gs = append(gs, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, x := range gs {
		want := slices.Contains(claims, x.claim)
		switch {
		case want && !x.member:
			_, err = tx.ExecContext(ctx, `INSERT INTO user_group (user_id, group_id, position)
				VALUES (?, ?, (SELECT coalesce(max(position) + 1, 0) FROM user_group WHERE user_id = ?))`, uid, x.id, uid)
		case !want && x.member:
			_, err = tx.ExecContext(ctx, `DELETE FROM user_group WHERE user_id = ? AND group_id = ?`, uid, x.id)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}

// emailAllowed checks an address against allowed domains (none: any).
func emailAllowed(email string, domains []string) bool {
	if len(domains) == 0 {
		return true
	}
	at := strings.LastIndexByte(email, '@')
	if at < 0 {
		return false
	}
	d := strings.ToLower(email[at+1:])
	for _, a := range domains {
		if strings.EqualFold(strings.TrimPrefix(strings.TrimSpace(a), "@"), d) {
			return true
		}
	}
	return false
}
