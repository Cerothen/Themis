// Package auth resolves who is making a request and what they may do.
// Built-in accounts, OIDC, forward-auth headers and personal access tokens
// all resolve to one user. Permissions come from the user's permission
// groups, checked in order: the first allow or deny wins, no answer is deny,
// and application administrators bypass every check.
package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/alexedwards/scs/sqlite3store"
	"github.com/alexedwards/scs/v2"

	"github.com/Cerothen/themis/server/internal/config"
)

// Errors for the API layer to map to 401 and 403.
var (
	ErrUnauthenticated = errors.New("auth: sign in required")
	ErrForbidden       = errors.New("auth: permission denied")
)

type rule struct{ perm, effect string }

// Principal is the signed-in user behind a request.
type Principal struct {
	UserID   string
	Name     string
	Username string
	Email    string
	IsAdmin  bool
	// Provider is builtin, oidc, forward or token.
	Provider  string
	SessionID string // user_session id for cookie sessions
	TokenID   string // personal_token id for token requests

	rules      []rule
	tokenPerms []string // nil: everything the user may do
	children   map[string]bool
}

// Can reports whether the principal holds perm.
func (p *Principal) Can(perm string) bool {
	if p == nil {
		return false
	}
	if p.tokenPerms != nil && !slices.Contains(p.tokenPerms, perm) {
		return false
	}
	if p.IsAdmin {
		return true
	}
	for _, r := range p.rules {
		if r.perm == perm {
			return r.effect == "allow"
		}
	}
	return false
}

// Require returns ErrUnauthenticated or ErrForbidden unless p holds perm.
// An empty perm means any signed-in user.
func Require(p *Principal, perm string) error {
	if p == nil {
		return ErrUnauthenticated
	}
	if perm != "" && !p.Can(perm) {
		return ErrForbidden
	}
	return nil
}

// AllChildren reports whether the principal sees every child (administrators).
func (p *Principal) AllChildren() bool { return p != nil && p.IsAdmin }

// CanSeeChild reports whether a child is linked to one of the user's groups.
func (p *Principal) CanSeeChild(id string) bool {
	return p != nil && (p.IsAdmin || p.children[id])
}

// ChildIDs lists the children the user's groups link to (sorted); check
// AllChildren first for administrators.
func (p *Principal) ChildIDs() []string {
	out := make([]string, 0, len(p.children))
	for id := range p.children {
		out = append(out, id)
	}
	slices.Sort(out)
	return out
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

// Service holds the auth state.
type Service struct {
	DB       *sql.DB
	Cfg      config.Config
	Sessions *scs.SessionManager
	Client   *http.Client // for the identity provider
	Now      func() time.Time
	proxies  []netip.Prefix
	fwdCache sync.Map // forward-auth header tuple -> fwdEntry
	signIn   atomic.Pointer[signInState]

	oidcMu    sync.Mutex
	oidc      *OIDCProvider
	oidcErr   error
	oidcAgain time.Time
}

type fwdEntry struct {
	userID string
	until  time.Time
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
	s := &Service{DB: db, Cfg: cfg, Sessions: sm, Now: time.Now}
	var err error
	if s.proxies, err = ParseProxies(cfg.TrustedProxies); err != nil {
		return nil, fmt.Errorf("trustedProxies: %w", err)
	}
	if err := s.Configure(SignIn{OIDC: cfg.Auth.OIDC, Forward: cfg.Auth.ForwardAuth}); err != nil {
		return nil, fmt.Errorf("auth.forwardAuth.trustedProxies: %w", err)
	}
	return s, nil
}

func (s *Service) trusted(a netip.Addr) bool {
	a = a.Unmap()
	for _, p := range s.proxies {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

func remoteAddr(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	a, _ := netip.ParseAddr(host)
	return a.Unmap()
}

// FromTrustedProxy reports whether the direct peer is a configured proxy.
func (s *Service) FromTrustedProxy(r *http.Request) bool { return s.trusted(remoteAddr(r)) }

// ClientIP is the caller's address: X-Forwarded-For is honoured only through
// trusted proxies, taking the nearest address that is not one.
func (s *Service) ClientIP(r *http.Request) string {
	a := remoteAddr(r)
	if !s.trusted(a) {
		return a.String()
	}
	hops := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		h, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		if !s.trusted(h) {
			return h.Unmap().String()
		}
	}
	return a.String()
}

// Middleware loads the session, resolves the principal and refuses
// cross-site state-changing requests made with the session cookie.
func (s *Service) Middleware(next http.Handler) http.Handler {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bearer := strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !bearer && r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions &&
			r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "cross-site request refused", http.StatusForbidden)
			return
		}
		p, err := s.resolve(r)
		switch {
		case errors.Is(err, ErrUnauthenticated):
			http.Error(w, "invalid credentials", http.StatusUnauthorized)
			return
		case err != nil:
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

// Resolve finds out who sent a request, as Middleware does; for connections that stay open.
func (s *Service) Resolve(r *http.Request) (*Principal, error) { return s.resolve(r) }

func (s *Service) resolve(r *http.Request) (*Principal, error) {
	ctx := r.Context()
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return s.resolveToken(ctx, strings.TrimSpace(strings.TrimPrefix(h, "Bearer ")))
	}
	fa := s.SignInSettings().Forward
	if fa.Enabled && s.fromForwardProxy(r) {
		if user := strings.TrimSpace(r.Header.Get(fa.UserHeader)); user != "" {
			return s.resolveForward(ctx, ExternalIdentity{
				Provider: "forward", Subject: user, Username: user,
				Name: r.Header.Get(fa.NameHeader), Email: r.Header.Get(fa.EmailHeader), EmailVerified: true,
				Groups: splitGroups(r.Header.Get(fa.GroupsHeader)),
			})
		}
	}
	return s.resolveSession(ctx)
}

// resolveForward signs in forward-auth users (the proxy vouches for them, so
// accounts are created on first sight with no permissions) and re-syncs their
// groups at most once a minute.
func (s *Service) resolveForward(ctx context.Context, id ExternalIdentity) (*Principal, error) {
	b, _ := json.Marshal(id)
	key := string(b)
	if e, ok := s.fwdCache.Load(key); ok && s.Now().Before(e.(fwdEntry).until) {
		p, err := s.Load(ctx, e.(fwdEntry).userID)
		if errors.Is(err, ErrDisabled) || errors.Is(err, sql.ErrNoRows) {
			s.fwdCache.Delete(key)
			return nil, nil
		}
		if err == nil {
			p.Provider = "forward"
		}
		return p, err
	}
	p, err := s.SignInExternal(ctx, id, true, false)
	if errors.Is(err, ErrNoAccount) || errors.Is(err, ErrDisabled) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s.fwdCache.Store(key, fwdEntry{p.UserID, s.Now().Add(time.Minute)})
	return p, nil
}

func splitGroups(h string) []string {
	return strings.FieldsFunc(h, func(r rune) bool { return r == ',' || r == ' ' || r == ';' })
}

// Load builds the principal for a user: their groups' rules in order and the
// children those groups link to.
func (s *Service) Load(ctx context.Context, userID string) (*Principal, error) {
	p := &Principal{UserID: userID, children: map[string]bool{}}
	var disabled bool
	err := s.DB.QueryRowContext(ctx, `SELECT name, username, email, is_admin, disabled FROM user WHERE id = ?`, userID).
		Scan(&p.Name, &p.Username, &p.Email, &p.IsAdmin, &disabled)
	if err != nil {
		return nil, err
	}
	if disabled {
		return nil, ErrDisabled
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT r.permission, r.effect FROM user_group ug
		JOIN perm_group_rule r ON r.group_id = ug.group_id WHERE ug.user_id = ? ORDER BY ug.position, ug.group_id`, userID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var r rule
		if err := rows.Scan(&r.perm, &r.effect); err != nil {
			rows.Close()
			return nil, err
		}
		p.rules = append(p.rules, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = s.DB.QueryContext(ctx, `SELECT DISTINCT gc.child_id FROM user_group ug JOIN group_child gc ON gc.group_id = ug.group_id WHERE ug.user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		p.children[id] = true
	}
	return p, rows.Err()
}

func ts(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }
