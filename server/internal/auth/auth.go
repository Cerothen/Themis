// Package auth resolves who is making a request. Built-in accounts, OIDC and
// forward-auth headers all map to one guardian with one role.
package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/alexedwards/argon2id"
	"github.com/alexedwards/scs/sqlite3store"
	"github.com/alexedwards/scs/v2"

	"github.com/Cerothen/themis/server/internal/config"
	"github.com/Cerothen/themis/server/internal/ids"
)

// Role names, lowest to highest privilege.
const (
	RoleNone     = "none"
	RoleViewer   = "viewer"
	RoleApprover = "approver"
	RoleAdmin    = "admin"
)

var roleRank = map[string]int{RoleNone: 0, RoleViewer: 1, RoleApprover: 2, RoleAdmin: 3}

// ValidRole reports whether r is a known role.
func ValidRole(r string) bool { _, ok := roleRank[r]; return ok }

// AtLeast reports whether role has at least the privileges of min.
func AtLeast(role, min string) bool { return roleRank[role] >= roleRank[min] }

// Principal is the authenticated guardian behind a request.
type Principal struct {
	GuardianID  string
	DisplayName string
	Email       string
	Role        string
	Provider    string
}

type ctxKey struct{}

// FromContext returns the request's principal, or nil.
func FromContext(ctx context.Context) *Principal {
	p, _ := ctx.Value(ctxKey{}).(*Principal)
	return p
}

// WithPrincipal stores p in ctx.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

const sessionGuardianKey = "guardianID"

// Service holds the auth state.
type Service struct {
	DB       *sql.DB
	Cfg      config.Config
	Sessions *scs.SessionManager
	OIDC     *OIDCProvider // nil when OIDC is disabled
	proxies  []*net.IPNet
}

// New builds the service. secureCookies should be true unless the server is
// reached over plain HTTP during local testing.
func New(db *sql.DB, cfg config.Config, secureCookies bool) (*Service, error) {
	sm := scs.New()
	sm.Store = sqlite3store.New(db)
	sm.Lifetime = 30 * 24 * time.Hour
	sm.IdleTimeout = 7 * 24 * time.Hour
	sm.Cookie.Name = "session"
	sm.Cookie.HttpOnly = true
	sm.Cookie.SameSite = http.SameSiteLaxMode
	sm.Cookie.Secure = secureCookies
	sm.Cookie.Path = "/"

	s := &Service{DB: db, Cfg: cfg, Sessions: sm}
	for _, c := range cfg.TrustedProxies {
		if !strings.Contains(c, "/") {
			if strings.Contains(c, ":") {
				c += "/128"
			} else {
				c += "/32"
			}
		}
		_, n, err := net.ParseCIDR(c)
		if err != nil {
			return nil, fmt.Errorf("trustedProxies: %w", err)
		}
		s.proxies = append(s.proxies, n)
	}
	return s, nil
}

// FromTrustedProxy reports whether the direct peer is a configured proxy.
func (s *Service) FromTrustedProxy(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	for _, n := range s.proxies {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// Middleware loads the session, resolves the principal and blocks
// cross-site state-changing requests. Wrap it around guardian routes.
func (s *Service) Middleware(next http.Handler) http.Handler {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				http.Error(w, "cross-site request refused", http.StatusForbidden)
				return
			}
		}
		p, err := s.resolve(r)
		if err != nil {
			http.Error(w, "authentication error", http.StatusInternalServerError)
			return
		}
		if p != nil {
			r = r.WithContext(WithPrincipal(r.Context(), p))
		}
		next.ServeHTTP(w, r)
	})
	return s.Sessions.LoadAndSave(inner)
}

func (s *Service) resolve(r *http.Request) (*Principal, error) {
	fa := s.Cfg.Auth.ForwardAuth
	if fa.Enabled && s.FromTrustedProxy(r) {
		if user := strings.TrimSpace(r.Header.Get(fa.UserHeader)); user != "" {
			groups := splitGroups(r.Header.Get(fa.GroupsHeader))
			return s.upsertExternal(r.Context(), "forward", user,
				r.Header.Get(fa.NameHeader), r.Header.Get(fa.EmailHeader), groups)
		}
	}
	id := s.Sessions.GetString(r.Context(), sessionGuardianKey)
	if id == "" {
		return nil, nil
	}
	p, err := s.loadGuardian(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return p, err
}

func splitGroups(h string) []string {
	var out []string
	for _, g := range strings.FieldsFunc(h, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		out = append(out, g)
	}
	return out
}

// RoleForGroups maps IdP groups to the highest configured role, or "" if none match.
func (s *Service) RoleForGroups(groups []string) string {
	best := ""
	for role, mapped := range s.Cfg.Auth.Roles {
		if !ValidRole(role) {
			continue
		}
		for _, g := range groups {
			for _, m := range mapped {
				if g == m && (best == "" || roleRank[role] > roleRank[best]) {
					best = role
				}
			}
		}
	}
	return best
}

func (s *Service) loadGuardian(ctx context.Context, id string) (*Principal, error) {
	p := &Principal{GuardianID: id}
	var disabled bool
	err := s.DB.QueryRowContext(ctx,
		`SELECT display_name, email, role, disabled FROM guardian WHERE id = ?`, id).
		Scan(&p.DisplayName, &p.Email, &p.Role, &disabled)
	if err != nil {
		return nil, err
	}
	if disabled {
		return nil, sql.ErrNoRows
	}
	return p, nil
}

// upsertExternal finds or creates the guardian for an OIDC or forward-auth
// identity. A role from group mapping replaces the stored role on each login;
// with no mapping match the stored role is kept (new users get "none").
func (s *Service) upsertExternal(ctx context.Context, provider, subject, name, email string, groups []string) (*Principal, error) {
	mapped := s.RoleForGroups(groups)
	var id string
	err := s.DB.QueryRowContext(ctx,
		`SELECT guardian_id FROM guardian_identity WHERE provider = ? AND subject = ?`, provider, subject).Scan(&id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		id = ids.New()
		role := mapped
		if role == "" {
			role = RoleNone
		}
		if name == "" {
			name = subject
		}
		tx, err := s.DB.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, `INSERT INTO guardian (id, display_name, email, role) VALUES (?, ?, ?, ?)`, id, name, email, role); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO guardian_identity (guardian_id, provider, subject) VALUES (?, ?, ?)`, id, provider, subject); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	default:
		if mapped != "" {
			if _, err := s.DB.ExecContext(ctx, `UPDATE guardian SET role = ? WHERE id = ?`, mapped, id); err != nil {
				return nil, err
			}
		}
		if email != "" {
			if _, err := s.DB.ExecContext(ctx, `UPDATE guardian SET email = ? WHERE id = ?`, email, id); err != nil {
				return nil, err
			}
		}
	}
	p, err := s.loadGuardian(ctx, id)
	if err != nil {
		return nil, err
	}
	p.Provider = provider
	return p, nil
}

// ErrBadCredentials is returned for any failed built-in login.
var ErrBadCredentials = errors.New("invalid username or password")

// LoginBuiltin checks a username and password and starts a session.
func (s *Service) LoginBuiltin(ctx context.Context, username, password string) (*Principal, error) {
	var id, hash string
	err := s.DB.QueryRowContext(ctx,
		`SELECT guardian_id, password_hash FROM guardian_identity WHERE provider = 'builtin' AND subject = ?`,
		strings.ToLower(strings.TrimSpace(username))).Scan(&id, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		// Spend similar time as a real check so usernames can't be probed by timing.
		_, _ = argon2id.ComparePasswordAndHash(password, dummyHash)
		return nil, ErrBadCredentials
	}
	if err != nil {
		return nil, err
	}
	ok, err := argon2id.ComparePasswordAndHash(password, hash)
	if err != nil || !ok {
		return nil, ErrBadCredentials
	}
	p, err := s.loadGuardian(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrBadCredentials
	}
	if err != nil {
		return nil, err
	}
	p.Provider = "builtin"
	return p, s.StartSession(ctx, id)
}

var dummyHash, _ = argon2id.CreateHash("not-a-real-password", argon2id.DefaultParams)

// StartSession binds the current session to a guardian.
func (s *Service) StartSession(ctx context.Context, guardianID string) error {
	if err := s.Sessions.RenewToken(ctx); err != nil {
		return err
	}
	s.Sessions.Put(ctx, sessionGuardianKey, guardianID)
	return nil
}

// Logout ends the current session.
func (s *Service) Logout(ctx context.Context) error { return s.Sessions.Destroy(ctx) }

// CreateBuiltinUser creates a guardian with a username and password.
func (s *Service) CreateBuiltinUser(ctx context.Context, username, displayName, password, role string) (string, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	if username == "" {
		return "", errors.New("username is required")
	}
	if len(password) < 10 {
		return "", errors.New("password must be at least 10 characters")
	}
	if !ValidRole(role) {
		return "", fmt.Errorf("unknown role %q", role)
	}
	if displayName == "" {
		displayName = username
	}
	hash, err := argon2id.CreateHash(password, argon2id.DefaultParams)
	if err != nil {
		return "", err
	}
	id := ids.New()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO guardian (id, display_name, role) VALUES (?, ?, ?)`, id, displayName, role); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO guardian_identity (guardian_id, provider, subject, password_hash) VALUES (?, 'builtin', ?, ?)`, id, username, hash); err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return "", fmt.Errorf("username %q is taken", username)
		}
		return "", err
	}
	return id, tx.Commit()
}

// SetPassword replaces a built-in user's password.
func (s *Service) SetPassword(ctx context.Context, username, password string) error {
	if len(password) < 10 {
		return errors.New("password must be at least 10 characters")
	}
	hash, err := argon2id.CreateHash(password, argon2id.DefaultParams)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE guardian_identity SET password_hash = ? WHERE provider = 'builtin' AND subject = ?`,
		hash, strings.ToLower(strings.TrimSpace(username)))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("no built-in user %q", username)
	}
	return nil
}

// GuardianCount returns how many guardians exist (0 means first-run setup).
func (s *Service) GuardianCount(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM guardian`).Scan(&n)
	return n, err
}
