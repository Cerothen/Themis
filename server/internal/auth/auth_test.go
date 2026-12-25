package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Cerothen/themis/server/internal/config"
	"github.com/Cerothen/themis/server/internal/store"
)

func newService(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	d, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	cfg := config.Defaults()
	cfg.TrustedProxies = []string{"10.0.0.1"}
	cfg.Auth.ForwardAuth.Enabled = true
	s, err := New(d, cfg, false)
	if err != nil {
		t.Fatal(err)
	}
	return s, d
}

func exec(t *testing.T, d *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := d.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func TestPermissionsFirstMatchAndChildScope(t *testing.T) {
	ctx := context.Background()
	s, d := newService(t)
	uid, err := s.CreateBuiltinUser(ctx, "Parent", "", "password1", false)
	if err != nil {
		t.Fatal(err)
	}
	exec(t, d, `INSERT INTO child (id, name) VALUES ('c1', 'A'), ('c2', 'B')`)
	exec(t, d, `INSERT INTO perm_group (id, name) VALUES ('g1', 'Deny edits'), ('g2', 'Parents')`)
	exec(t, d, `INSERT INTO perm_group_rule VALUES ('g1', 'children.edit', 'deny'), ('g2', 'children.edit', 'allow'), ('g2', 'children.view', 'allow')`)
	exec(t, d, `INSERT INTO user_group VALUES (?, 'g1', 0), (?, 'g2', 1)`, uid, uid)
	exec(t, d, `INSERT INTO group_child VALUES ('g2', 'c1')`)
	p, err := s.Load(ctx, uid)
	if err != nil {
		t.Fatal(err)
	}
	// The first group isn't linked to the child, so its rule isn't about it.
	if !p.CanChild("children.edit", "c1") || !p.Can("children.edit") || !p.Can("children.view") || p.Can("users.manage") {
		t.Fatal("a rule reached a child that its group isn't linked to")
	}
	exec(t, d, `INSERT INTO group_child VALUES ('g1', 'c1')`)
	if p, _ = s.Load(ctx, uid); p.Can("children.edit") || p.CanChild("children.edit", "c1") || !p.CanChild("children.view", "c1") || p.CanChild("children.view", "c2") {
		t.Fatal("first match wrong")
	}
	if !p.CanSeeChild("c1") || p.CanSeeChild("c2") || p.AllChildren() {
		t.Fatal("child scope wrong")
	}
	exec(t, d, `UPDATE user_group SET position = 2 WHERE group_id = 'g1'`)
	if p, _ = s.Load(ctx, uid); !p.Can("children.edit") {
		t.Fatal("reorder ignored")
	}
	// Device permissions are about the linked devices and the accounts on them; the rest about neither.
	exec(t, d, `INSERT INTO device (id, name, os, public_key, parent_id, user_key) VALUES ('d1', 'D', 'android', x'', NULL, ''), ('d1a', 'D a', 'android', x'', 'd1', '10'), ('d2', 'E', 'android', x'', NULL, '')`)
	exec(t, d, `INSERT INTO device_assignment (device_id) VALUES ('d2')`)
	exec(t, d, `INSERT INTO device_assignment_child VALUES ('d2', 'c1')`)
	exec(t, d, `INSERT INTO group_device VALUES ('g1', 'd1')`)
	exec(t, d, `INSERT INTO perm_group_rule VALUES ('g1', 'devices.view', 'allow'), ('g1', 'audit.view', 'deny'), ('g2', 'audit.view', 'allow')`)
	p, _ = s.Load(ctx, uid)
	if !p.CanDevice("devices.view", "d1") || !p.CanDevice("devices.view", "d1a") || p.CanDevice("devices.view", "d2") || p.CanDevice("devices.edit", "d1") {
		t.Fatal("device scope wrong")
	}
	if !p.Can("audit.view") {
		t.Fatal("g2 comes first and allows audit.view")
	}
	exec(t, d, `UPDATE user_group SET position = 0 WHERE group_id = 'g1'`)
	exec(t, d, `UPDATE user_group SET position = 1 WHERE group_id = 'g2'`)
	if p, _ = s.Load(ctx, uid); p.Can("audit.view") {
		t.Fatal("links don't matter for a permission about the server")
	}
	if Require(nil, "") != ErrUnauthenticated || Require(p, "users.manage") != ErrForbidden || Require(p, "children.view") != nil {
		t.Fatal("Require")
	}
}

func TestBuiltinLoginThrottle(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t)
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	if _, err := s.CreateBuiltinUser(ctx, "admin", "Admin", "short", true); !errors.Is(err, ErrWeakPassword) {
		t.Fatal("weak password accepted")
	}
	if _, err := s.CreateBuiltinUser(ctx, "admin", "Admin", "correct horse", true); err != nil {
		t.Fatal(err)
	}
	if p, err := s.LoginBuiltin(ctx, " ADMIN ", "correct horse", "1.2.3.4"); err != nil || !p.IsAdmin || !p.Can("anything") {
		t.Fatal("login:", err)
	}
	for i := 0; i < 5; i++ {
		if _, err := s.LoginBuiltin(ctx, "admin", "wrong", "1.2.3.4"); !errors.Is(err, ErrBadLogin) {
			t.Fatal(i, err)
		}
	}
	var le *LockedError
	if _, err := s.LoginBuiltin(ctx, "admin", "correct horse", "5.6.7.8"); !errors.As(err, &le) || le.Until != now.Add(time.Minute) {
		t.Fatal("not locked:", err)
	}
	now = now.Add(2 * time.Minute)
	if _, err := s.LoginBuiltin(ctx, "admin", "correct horse", "5.6.7.8"); err != nil {
		t.Fatal("lock did not expire:", err)
	}
	if _, err := s.LoginBuiltin(ctx, "nobody", "x", "9.9.9.9"); !errors.Is(err, ErrBadLogin) {
		t.Fatal(err)
	}
}

func TestExternalLinkCreateAndGroupSync(t *testing.T) {
	ctx := context.Background()
	s, d := newService(t)
	exec(t, d, `INSERT INTO perm_group (id, name, idp_claim) VALUES ('gp', 'Parents', 'parents'), ('ga', 'Aunts', 'aunts')`)
	exec(t, d, `INSERT INTO perm_group (id, name) VALUES ('gm', 'Manual')`)
	exec(t, d, `INSERT INTO perm_group_rule VALUES ('gp', 'children.view', 'allow')`)
	id := ExternalIdentity{Provider: "oidc", Issuer: "https://idp", Subject: "s1", Name: "Pat", Username: "pat", Email: "Pat@Example.org", EmailVerified: true, Groups: []string{"parents"}}
	if _, err := s.SignInExternal(ctx, id, false, false); !errors.Is(err, ErrNoAccount) {
		t.Fatal("created without autoCreate:", err)
	}
	// Link by verified email to an existing account.
	uid, _ := s.CreateBuiltinUser(ctx, "pat", "Pat", "password1", false)
	exec(t, d, `UPDATE user SET email = 'pat@example.org' WHERE id = ?`, uid)
	exec(t, d, `INSERT INTO user_group VALUES (?, 'gm', 0), (?, 'ga', 1)`, uid, uid)
	p, err := s.SignInExternal(ctx, id, false, true)
	if err != nil || p.UserID != uid || !p.Can("children.view") {
		t.Fatal("link:", err)
	}
	var groups string
	_ = d.QueryRow(`SELECT group_concat(group_id, ',') FROM (SELECT group_id FROM user_group WHERE user_id = ? ORDER BY position)`, uid).Scan(&groups)
	if groups != "gm,gp" {
		t.Fatal("group sync:", groups)
	}
	// Unverified email never links; autoCreate makes a user without permissions.
	id2 := ExternalIdentity{Provider: "oidc", Issuer: "https://idp", Subject: "s2", Username: "pat", Email: "pat@example.org"}
	p2, err := s.SignInExternal(ctx, id2, true, true)
	if err != nil || p2.UserID == uid || p2.Can("children.view") || p2.Username != "" {
		t.Fatalf("autocreate: %v %+v", err, p2)
	}
	if !emailAllowed("a@Example.org", []string{"@example.org"}) || emailAllowed("a@evil.org", []string{"example.org"}) {
		t.Fatal("emailAllowed")
	}
}

func TestSessionsTokensAndForwardAuth(t *testing.T) {
	ctx := context.Background()
	s, d := newService(t)
	uid, _ := s.CreateBuiltinUser(ctx, "admin", "Admin", "password1", true)
	var got *Principal
	var sessionID string
	h := s.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = FromContext(r.Context())
		if r.URL.Path == "/login" {
			if err := s.StartSession(r, uid, "builtin"); err != nil {
				t.Fatal(err)
			}
		}
	}))
	do := func(path string, mod func(*http.Request)) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.RemoteAddr = "192.0.2.9:1234"
		if mod != nil {
			mod(r)
		}
		w := httptest.NewRecorder()
		got = nil
		h.ServeHTTP(w, r)
		return w
	}
	w := do("/login", nil)
	cookie := w.Result().Cookies()[0]
	withCookie := func(r *http.Request) { r.AddCookie(cookie) }
	if do("/", withCookie); got == nil || got.UserID != uid || got.SessionID == "" {
		t.Fatal("session not resolved")
	}
	sessionID = got.SessionID
	list, _ := s.ListSessions(ctx, uid, sessionID)
	if len(list) != 1 || !list[0].Current || list[0].Address != "192.0.2.9" {
		t.Fatalf("list: %+v", list)
	}
	_ = s.RevokeSessions(ctx, uid, "", sessionID)
	if do("/", withCookie); got != nil {
		t.Fatal("revoked session still signed in")
	}

	// Personal tokens narrow permissions and can be revoked.
	tid, tok, err := s.CreateToken(ctx, uid, "script", []string{"reports.view"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	bearer := func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+tok) }
	if do("/", bearer); got == nil || !got.Can("reports.view") || got.Can("users.manage") {
		t.Fatal("token permissions")
	}
	_ = s.RevokeToken(ctx, uid, tid)
	if w := do("/", bearer); w.Code != http.StatusUnauthorized {
		t.Fatal("revoked token accepted", w.Code)
	}

	// Forward-auth headers count only from trusted proxies.
	fwd := func(addr string) func(*http.Request) {
		return func(r *http.Request) {
			r.RemoteAddr = addr
			r.Header.Set("Remote-User", "sam")
			r.Header.Set("Remote-Groups", "parents, x")
			r.Header.Set("X-Forwarded-For", "198.51.100.7")
		}
	}
	if do("/", fwd("192.0.2.1:1")); got != nil {
		t.Fatal("untrusted forward-auth accepted")
	}
	if do("/", fwd("10.0.0.1:1")); got == nil || got.Provider != "forward" || got.Username != "sam" {
		t.Fatalf("forward-auth: %+v", got)
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:1"
	r.Header.Set("X-Forwarded-For", "198.51.100.7, 10.0.0.1")
	if ip := s.ClientIP(r); ip != "198.51.100.7" {
		t.Fatal("client ip", ip)
	}

	// Cross-site cookie writes are refused.
	w = do("/", func(r *http.Request) { r.Method = "POST"; r.Header.Set("Sec-Fetch-Site", "cross-site") })
	if w.Code != http.StatusForbidden {
		t.Fatal("cross-site write allowed")
	}
	var n int
	_ = d.QueryRow(`SELECT count(*) FROM user WHERE username = 'sam'`).Scan(&n)
	if n != 1 || !strings.HasPrefix(tok, TokenPrefix) {
		t.Fatal("forward user not created once")
	}
}

func TestClaims(t *testing.T) {
	c := config.Defaults().Auth.OIDC
	id := identityFromClaims(c, "https://i", "sub", map[string]any{"preferred_username": "kim", "email": "k@x.org", "email_verified": true, "groups": []any{"a", "b"}})
	if id.Username != "kim" || id.Name != "kim" || !id.EmailVerified || len(id.Groups) != 2 {
		t.Fatalf("%+v", id)
	}
}
