// Package auth resolves who is making a request and what they may do.
// Built-in accounts, OIDC, forward-auth headers and personal access tokens
// all resolve to one user. Permissions come from the user's permission
// groups, checked in order: the first allow or deny wins, no answer is deny,
// and application administrators bypass every check. A permission about children
// or devices counts only for those linked to the group that has the rule.
package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/alexedwards/scs/sqlite3store"
	"github.com/alexedwards/scs/v2"

	"github.com/Cerothen/themis/server/internal/config"
	"github.com/Cerothen/themis/server/internal/policyspec"
	"github.com/Cerothen/themis/server/internal/seal"
)

// Errors for the API layer to map to 401 and 403.
var (
	ErrUnauthenticated = errors.New("auth: sign in required")
	ErrForbidden       = errors.New("auth: permission denied")
)

// group is one of a person's permission groups.
type group struct {
	rules             map[string]bool // permission: allowed; missing when unset
	children, devices map[string]bool // what its child and device permissions are about
}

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

	groups     []group  // in order
	tokenPerms []string // nil: everything the user may do
}

// applies is what each permission is about: child, device or server.
var applies = sync.OnceValue(func() map[string]string {
	spec, err := policyspec.Load()
	if err != nil {
		panic(err) // embedded in the program
	}
	m := map[string]string{}
	for _, p := range spec.Permissions {
		m[p.ID] = p.Applies
	}
	return m
})

// check gives the answer of the first group that is about the subject and has a rule for perm.
func (p *Principal) check(perm string, about func(group) bool) bool {
	if p == nil || (p.tokenPerms != nil && !slices.Contains(p.tokenPerms, perm)) {
		return false
	}
	if p.IsAdmin {
		return true
	}
	for _, g := range p.groups {
		if allow, ok := g.rules[perm]; ok && about(g) {
			return allow
		}
	}
	return false
}

// Can reports whether the principal holds perm. For a permission about children or devices that
// means for at least one of them, or by a group that has none yet; ask CanChild or CanDevice
// before touching a particular one.
func (p *Principal) Can(perm string) bool {
	if p.check(perm, func(group) bool { return true }) {
		return true
	}
	if p == nil || p.IsAdmin {
		return false
	}
	switch applies()[perm] {
	case "child":
		return len(p.ChildrenWith(perm)) > 0
	case "device":
		return len(p.DevicesWith(perm)) > 0
	}
	return false
}

// CanChild reports whether the principal holds perm for a child.
func (p *Principal) CanChild(perm, id string) bool {
	return p.check(perm, func(g group) bool { return g.children[id] })
}

// CanDevice reports whether the principal holds perm for a device.
func (p *Principal) CanDevice(perm, id string) bool {
	return p.check(perm, func(g group) bool { return g.devices[id] })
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

// Admin reports whether the principal may do what only application administrators can. An access
// token that was narrowed to some permissions never may, whoever made it.
func (p *Principal) Admin() bool { return p != nil && p.IsAdmin && p.tokenPerms == nil }

// Narrowed reports whether the request came with a token that holds only some permissions.
func (p *Principal) Narrowed() bool { return p != nil && p.tokenPerms != nil }

// AllChildren reports whether the principal sees every child and device (administrators).
func (p *Principal) AllChildren() bool { return p != nil && p.IsAdmin }

// CanSeeChild reports whether a child is linked to one of the user's groups.
func (p *Principal) CanSeeChild(id string) bool {
	return p != nil && (p.IsAdmin || slices.ContainsFunc(p.groups, func(g group) bool { return g.children[id] }))
}

// CanSeeDevice reports whether a device is linked to one of the user's groups.
func (p *Principal) CanSeeDevice(id string) bool {
	return p != nil && (p.IsAdmin || slices.ContainsFunc(p.groups, func(g group) bool { return g.devices[id] }))
}

// ChildIDs lists the children the user's groups link to (sorted); check
// AllChildren first for administrators.
func (p *Principal) ChildIDs() []string {
	return p.linked(func(g group) map[string]bool { return g.children })
}

// DeviceIDs lists the devices the user's groups link to (sorted), with the user accounts on
// them; check AllChildren first for administrators.
func (p *Principal) DeviceIDs() []string {
	return p.linked(func(g group) map[string]bool { return g.devices })
}

// ChildrenWith lists the children the user holds perm for; check AllChildren first.
func (p *Principal) ChildrenWith(perm string) []string {
	return slices.DeleteFunc(p.ChildIDs(), func(id string) bool { return !p.CanChild(perm, id) })
}

// DevicesWith lists the devices the user holds perm for; check AllChildren first.
func (p *Principal) DevicesWith(perm string) []string {
	return slices.DeleteFunc(p.DeviceIDs(), func(id string) bool { return !p.CanDevice(perm, id) })
}

func (p *Principal) linked(of func(group) map[string]bool) []string {
	all := map[string]bool{}
	for _, g := range p.groups {
		maps.Copy(all, of(g))
	}
	out := slices.AppendSeq(make([]string, 0, len(all)), maps.Keys(all))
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
	DB          *sql.DB
	Cfg         config.Config
	Sessions    *scs.SessionManager
	Client      *http.Client // for the identity provider
	Now         func() time.Time
	Sealer      *seal.Sealer // for the secrets of authenticator apps
	proxies     []netip.Prefix
	crossOrigin *http.CrossOriginProtection
	fwdCache    sync.Map // forward-auth header tuple -> fwdEntry
	signIn      atomic.Pointer[signInState]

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
	s := &Service{DB: db, Cfg: cfg, Sessions: sm, Now: time.Now, crossOrigin: http.NewCrossOriginProtection()}
	if u, err := url.Parse(cfg.PublicURL); err == nil && u.Scheme != "" && u.Host != "" {
		if err := s.crossOrigin.AddTrustedOrigin(u.Scheme + "://" + u.Host); err != nil {
			return nil, fmt.Errorf("publicUrl: %w", err)
		}
	}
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
		if !bearer && !s.sameSite(r) {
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

// sameSite reports whether a request that changes something comes from the web app itself. Other
// pages of the same machine or domain count as strangers too: browsers send them the cookie's
// site, not its origin. Scripts, which send neither header, pass.
func (s *Service) sameSite(r *http.Request) bool {
	if s.crossOrigin.Check(r) == nil {
		return true
	}
	// Over plain HTTP browsers only send Origin, and a proxy may have changed the host it is
	// compared with. A foreign page can't set this header.
	o, err := url.Parse(r.Header.Get("Origin"))
	return err == nil && o.Host != "" && r.Header.Get("Sec-Fetch-Site") == "" && strings.EqualFold(o.Host, r.Header.Get("X-Forwarded-Host"))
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

// Load builds the principal for a user: their groups in order, each with its rules and the
// children and devices it links to. The user accounts on a device go with the device.
func (s *Service) Load(ctx context.Context, userID string) (*Principal, error) {
	return Load(ctx, s.DB, userID)
}

// Querier is a database or a transaction.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Load is Service.Load, also inside a transaction.
func Load(ctx context.Context, q Querier, userID string) (*Principal, error) {
	p := &Principal{UserID: userID}
	var disabled bool
	err := q.QueryRowContext(ctx, `SELECT name, username, email, is_admin, disabled FROM user WHERE id = ?`, userID).
		Scan(&p.Name, &p.Username, &p.Email, &p.IsAdmin, &disabled)
	if err != nil {
		return nil, err
	}
	if disabled {
		return nil, ErrDisabled
	}
	p.groups, err = userGroups(ctx, q, userID)
	return p, err
}

// loadGroups reads the groups that mine names, numbered from 0.
func loadGroups(ctx context.Context, q Querier, mine string, args ...any) ([]group, error) {
	rows, err := q.QueryContext(ctx, `WITH mine AS (`+mine+`)
		SELECT n, 'group', '', '' FROM mine
		UNION ALL SELECT n, 'rule', r.permission, r.effect FROM mine JOIN perm_group_rule r USING (group_id)
		UNION ALL SELECT n, 'child', c.child_id, '' FROM mine JOIN group_child c USING (group_id)
		UNION ALL SELECT n, 'device', d.id, '' FROM mine JOIN group_device g USING (group_id) JOIN device d ON g.device_id IN (d.id, d.parent_id)
		ORDER BY n`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []group
	for rows.Next() {
		var n int
		var what, id, effect string
		if err := rows.Scan(&n, &what, &id, &effect); err != nil {
			return nil, err
		}
		if n == len(out) {
			out = append(out, group{map[string]bool{}, map[string]bool{}, map[string]bool{}})
		}
		switch what {
		case "rule":
			out[n].rules[id] = effect == "allow"
		case "child":
			out[n].children[id] = true
		case "device":
			out[n].devices[id] = true
		}
	}
	return out, rows.Err()
}

func ts(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }
