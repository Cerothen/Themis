package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	jose "github.com/go-jose/go-jose/v4"

	"github.com/Cerothen/themis/server/internal/config"
	"github.com/Cerothen/themis/server/internal/entity"
)

// openWith starts a server with other settings and signs the first parent in.
func openWith(t *testing.T, change func(*config.Config)) (*App, *client) {
	t.Helper()
	cfg := config.Defaults()
	cfg.DataDir = t.TempDir()
	cfg.Security.AllowPrivateFetch = true // everything these tests talk to is on localhost
	change(&cfg)
	a, err := Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(a.Handler)
	t.Cleanup(func() { srv.Close(); a.Close() })
	c := &client{t: t, base: srv.URL, http: srv.Client()}
	c.http.Jar, _ = cookiejar.New(nil)
	c.do("POST", "/api/v1/auth/first-run", obj{"username": "parent", "password": "correct horse", "name": "Parent"}, 200, nil)
	return a, c
}

// inbox is a notification target that remembers what it was sent.
type inbox struct {
	mu  sync.Mutex
	got []string
}

func newInbox(t *testing.T, c *client, language string) *inbox {
	t.Helper()
	in := &inbox{}
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		in.mu.Lock()
		defer in.mu.Unlock()
		in.got = append(in.got, string(b))
	}))
	t.Cleanup(srv.Close)
	c.do("POST", "/api/v1/notify/targets", obj{"name": "Hook", "service": "http", "config": obj{"url": srv.URL}, "language": language,
		"events": []string{"device.quiet", "device.lockout_expiring", "device.lockout_released"}, "enabled": true, "minUrgency": "low"}, 201, nil)
	return in
}

// take waits until everything is sent, then returns it and starts over.
func (in *inbox) take(a *App) []string {
	a.notify.Wait()
	in.mu.Lock()
	defer in.mu.Unlock()
	got := in.got
	in.got = nil
	return got
}

func dialWS(t *testing.T, c *client, path string) *websocket.Conn {
	t.Helper()
	h := http.Header{}
	if c.token != "" {
		h.Set("Authorization", "Bearer "+c.token)
	}
	ws, _, err := websocket.Dial(t.Context(), c.base+path, &websocket.DialOptions{HTTPClient: c.http, HTTPHeader: h})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.CloseNow() })
	return ws
}

// next reads until a message of this type arrives.
func next(t *testing.T, ws *websocket.Conn, typ string) obj {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for {
		var m obj
		if err := wsjson.Read(ctx, ws, &m); err != nil {
			t.Fatalf("waiting for %s: %v", typ, err)
		}
		if m["type"] == typ {
			return m
		}
	}
}

// eventually polls for something another goroutine does.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 200 {
		if ok() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("never happened: " + what)
}

// Commands reach a connected device at once, a device that comes back gets what it missed, and
// the web app hears about both.
func TestLiveConnections(t *testing.T) {
	a, c := startWithAdmin(t)
	d := enrolTablet(t, c)
	web := dialWS(t, c, "/api/v1/ws")
	online := func(want bool) func() bool {
		return func() bool {
			var st obj
			c.do("GET", "/api/v1/devices/"+d.id+"/status", nil, 200, &st)
			return st["online"] == want
		}
	}

	// What waited is fetched in the order it was sent: a pause and its end must not swap.
	for _, kind := range []string{"pause_restrictions", "resume_restrictions"} {
		c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": kind, "payload": obj{"minutes": 5}}, 201, nil)
	}
	var waiting []obj
	d.do("GET", "/api/device/v1/commands", nil, 200, &waiting)
	if len(waiting) != 2 || waiting[0]["kind"] != "pause_restrictions" {
		t.Fatalf("order: %v", waiting)
	}
	for _, w := range waiting {
		d.do("POST", "/api/device/v1/commands/"+w["id"].(string)+"/result", obj{"ok": true, "result": obj{}}, 204, nil)
	}

	c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": "sync", "payload": obj{}}, 201, nil)
	ws := dialWS(t, d.client, "/api/device/v1/ws")
	if m := next(t, ws, "command"); m["data"].(obj)["kind"] != "sync" {
		t.Fatalf("the waiting command did not come: %v", m)
	}
	eventually(t, "online", online(true))
	c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": "ring", "payload": obj{}}, 201, nil)
	if m := next(t, ws, "command"); m["data"].(obj)["kind"] != "ring" {
		t.Fatalf("got %v", m)
	}

	// A status over the socket is a check-in.
	_ = wsjson.Write(t.Context(), ws, obj{"type": "status", "data": obj{"controlTier": "accessibility", "timezone": "America/Toronto", "agentVersion": "d26.12.210000", "battery": 42}})
	for {
		if m := next(t, web, "device.status"); m["data"].(obj)["controlTier"] == "accessibility" {
			break
		}
	}

	// A second connection of the same device replaces the first.
	ws2 := dialWS(t, d.client, "/api/device/v1/ws")
	if err := wsjson.Read(t.Context(), ws, &obj{}); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("the old connection stayed: %v", err)
	}
	eventually(t, "still online", online(true))
	newChild(c, "Sam")
	a.Deps.Changed(t.Context(), "child", "")
	ws2.Close(websocket.StatusNormalClosure, "")
	eventually(t, "offline", online(false))

	// Nobody listens in without signing in.
	stranger := &http.Client{Transport: c.http.Transport}
	for _, p := range []string{"/api/v1/ws", "/api/device/v1/ws"} {
		if _, res, err := websocket.Dial(t.Context(), c.base+p, &websocket.DialOptions{HTTPClient: stranger}); err == nil || res == nil || res.StatusCode != 401 {
			t.Errorf("%s open to a stranger: %v", p, err)
		}
	}
}

// Parents hear once when a device goes quiet, in their language, and the warnings before
// anti-lockout expiry come once per step.
func TestQuietDevicesAndLockoutWarnings(t *testing.T) {
	a, c := openWith(t, func(*config.Config) {})
	in := newInbox(t, c, "de")
	d := enrolTablet(t, c)
	seen := func(ago time.Duration) {
		if _, err := a.DB.Exec(`UPDATE device SET last_seen_at = ? WHERE id = ?`, entity.Timestamp(time.Now().Add(-ago)), d.id); err != nil {
			t.Fatal(err)
		}
	}
	sweep := func() []string {
		if err := a.SweepSilent(t.Context()); err != nil {
			t.Fatal(err)
		}
		return in.take(a)
	}
	seen(3 * time.Hour)
	got := sweep()
	if len(got) != 1 || !strings.Contains(got[0], "3 Stunden") || !strings.Contains(got[0], "Tablet") {
		t.Fatalf("quiet message: %q", got)
	}
	if got = sweep(); len(got) != 0 {
		t.Fatalf("told twice: %q", got)
	}
	seen(0)
	sweep()
	seen(5 * time.Hour)
	if got = sweep(); len(got) != 1 {
		t.Fatalf("a device that came back and left again was not reported: %q", got)
	}

	// A sleeping device announces its next check-in; until that is overdue, silence is normal.
	seen(0)
	sweep()
	next := func(in time.Duration, connection string, messages int) {
		t.Helper()
		if _, err := a.DB.Exec(`UPDATE device SET next_checkin_at = ? WHERE id = ?`, entity.Timestamp(time.Now().Add(in)), d.id); err != nil {
			t.Fatal(err)
		}
		var st obj
		c.do("GET", "/api/v1/devices/"+d.id+"/status", nil, 200, &st)
		if got := sweep(); len(got) != messages || st["connection"] != connection {
			t.Fatalf("next check-in in %v: %v, messages %q", in, st["connection"], got)
		}
	}
	d.do("POST", "/api/device/v1/checkin", obj{"controlTier": "device_owner", "nextCheckinMinutes": 160}, 200, nil)
	var planned string
	if err := a.DB.QueryRow(`SELECT next_checkin_at FROM device WHERE id = ?`, d.id).Scan(&planned); err != nil {
		t.Fatal(err)
	}
	if at, err := time.Parse(time.RFC3339, planned); err != nil || time.Until(at).Round(time.Minute) != 160*time.Minute {
		t.Fatalf("next check-in: %v %v", planned, err)
	}
	seen(150 * time.Minute)
	next(10*time.Minute, "asleep", 0)
	next(-50*time.Minute, "asleep", 0)
	next(-70*time.Minute, "offline", 1)
	seen(0)
	sweep()

	warn := func(days int) []string {
		seen(time.Duration(days)*24*time.Hour + time.Hour)
		if err := a.Deps.WarnLockout(t.Context()); err != nil {
			t.Fatal(err)
		}
		return in.take(a)
	}
	for _, x := range []struct{ days, want int }{{2, 0}, {59, 0}, {60, 1}, {61, 0}, {76, 1}, {83, 1}, {89, 1}, {90, 1}, {95, 0}, {1, 0}, {60, 1}} {
		if got := warn(x.days); len(got) != x.want {
			t.Errorf("after %d days: %d messages, want %d: %q", x.days, len(got), x.want, got)
		}
	}
}

// A log goes device → server → Logs tab; an app from before release builds kept one has none.
func TestDeviceLogs(t *testing.T) {
	_, c := startWithAdmin(t)
	old, d := enrolTablet(t, c), enrolTablet(t, c, "logs", true)
	enrolTablet(t, c, "debug", true) // debug builds always kept one
	c.do("GET", "/api/v1/devices/"+old.id+"/logs", nil, 409, nil)
	old.do("POST", "/api/device/v1/logs", obj{"lines": []string{"x"}}, 409, nil)

	var page struct {
		Epoch, Next int
		Lines       []string
	}
	var keep struct{ KeepSending bool }
	// The tab asks the device to send when nothing comes.
	c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": "start_logs", "payload": obj{}}, 201, nil)
	c.do("POST", "/api/v1/devices/"+old.id+"/commands", obj{"kind": "start_logs", "payload": obj{}}, 409, nil)
	c.do("GET", "/api/v1/devices/"+d.id+"/logs", nil, 200, &page)
	var cmds []obj
	d.do("GET", "/api/device/v1/commands", nil, 200, &cmds)
	if len(cmds) != 1 || cmds[0]["kind"] != "start_logs" {
		t.Fatalf("the device was not asked for its log: %v", cmds)
	}
	d.do("POST", "/api/device/v1/logs", obj{"restart": true, "lines": []string{"one", "two"}}, 200, &keep)
	if !keep.KeepSending {
		t.Fatal("told to stop while somebody reads")
	}
	c.do("GET", "/api/v1/devices/"+d.id+"/logs", nil, 200, &page)
	if len(page.Lines) != 2 {
		t.Fatalf("got %v", page)
	}
	d.do("POST", "/api/device/v1/logs", obj{"lines": []string{"three"}}, 200, &keep)
	c.do("GET", "/api/v1/devices/"+d.id+"/logs?epoch="+itoa(page.Epoch)+"&after="+itoa(page.Next), nil, 200, &page)
	if len(page.Lines) != 1 || page.Lines[0] != "three" {
		t.Fatalf("only the new line should come: %v", page)
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// A browser is a target like any other: once per person, and it moves to whoever set it up last.
func TestBrowserAsTarget(t *testing.T) {
	_, c := startWithAdmin(t)
	var key struct{ PublicKey string }
	c.do("GET", "/api/v1/notify/push", nil, 200, &key)
	if len(key.PublicKey) < 80 {
		t.Fatalf("no push key: %q", key.PublicKey)
	}
	target := func(endpoint string) obj {
		return obj{"name": "Laptop", "service": "browser", "events": []string{"device.quiet"}, "enabled": true, "minUrgency": "low",
			"config": obj{"browser": "Firefox, Linux", "endpoint": endpoint, "p256dh": "BPub", "auth": "c2VjcmV0"}}
	}
	c.do("POST", "/api/v1/notify/targets", target("http://push.example/1"), 422, nil)
	var made obj
	c.do("POST", "/api/v1/notify/targets", target("https://push.example/1"), 201, &made)
	if h := c.do("GET", "/api/v1/notify/targets", nil, 200, nil); strings.Contains(h.Get("X-Body"), "c2VjcmV0") {
		t.Error("the list shows the browser's secret")
	}
	c.do("POST", "/api/v1/notify/targets", target("https://push.example/1"), 409, nil)
	c.do("PUT", "/api/v1/notify/targets/"+made["id"].(string), target("https://push.example/1"), 200, nil) // itself is no duplicate
	c.do("POST", "/api/v1/notify/targets", target("https://push.example/2"), 201, nil)

	c.do("POST", "/api/v1/users/builtin", obj{"username": "other", "name": "Other", "email": "", "password": "correct horse", "isAdmin": false, "groups": []string{}}, 201, nil)
	other := &client{t: t, base: c.base, http: &http.Client{Transport: c.http.Transport}}
	other.http.Jar, _ = cookiejar.New(nil)
	other.do("POST", "/api/v1/auth/login", obj{"username": "other", "password": "correct horse"}, 200, nil)
	other.do("POST", "/api/v1/notify/targets", target("https://push.example/1"), 201, nil)
	var mine []obj
	c.do("GET", "/api/v1/notify/targets", nil, 200, &mine)
	if len(mine) != 1 {
		t.Errorf("the first person still gets messages in the other's browser: %v", mine)
	}
	// Nobody manages somebody else's target.
	other.do("DELETE", "/api/v1/notify/targets/"+mine[0]["id"].(string), nil, 404, nil)
	c.do("DELETE", "/api/v1/notify/targets/"+mine[0]["id"].(string), nil, 204, nil)
}

// provider is a small OpenID Connect server.
func provider(t *testing.T, claims map[string]any) *httptest.Server {
	t.Helper()
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: "k"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	nonces := map[string]string{}
	reply := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, obj{"issuer": srv.URL, "authorization_endpoint": srv.URL + "/auth", "token_endpoint": srv.URL + "/token", "jwks_uri": srv.URL + "/keys",
			"end_session_endpoint": srv.URL + "/end", "id_token_signing_alg_values_supported": []string{"RS256"}})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: key.Public(), KeyID: "k", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("/auth", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("code_challenge_method") != "S256" {
			http.Error(w, "PKCE missing", 400)
			return
		}
		nonces["code"] = q.Get("nonce")
		http.Redirect(w, r, q.Get("redirect_uri")+"?code=code&state="+url.QueryEscape(q.Get("state")), http.StatusFound)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("code_verifier") == "" {
			http.Error(w, "PKCE missing", 400)
			return
		}
		c := map[string]any{"iss": srv.URL, "aud": "themis", "sub": "42", "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(), "nonce": nonces["code"]}
		for k, v := range claims {
			c[k] = v
		}
		b, _ := json.Marshal(c)
		s, _ := signer.Sign(b)
		tok, _ := s.CompactSerialize()
		reply(w, obj{"access_token": "a", "token_type": "Bearer", "id_token": tok})
	})
	return srv
}

// Signing in through an identity provider: account made on first use, groups from the claim,
// back to the page asked for, and every tampered step refused.
func TestSignInWithProvider(t *testing.T) {
	claims := map[string]any{"preferred_username": "sam", "name": "Sam", "email": "sam@example.org", "email_verified": true, "groups": []string{"parents"}}
	idp := provider(t, claims)
	front := httptest.NewUnstartedServer(nil) // its address must be known before the app opens
	front.StartTLS()
	t.Cleanup(front.Close)
	a, admin := openWith(t, func(c *config.Config) {
		c.PublicURL = front.URL
		c.Auth.OIDC.Enabled, c.Auth.OIDC.Issuer, c.Auth.OIDC.ClientID, c.Auth.OIDC.ClientSecret = true, idp.URL, "themis", "s3cret"
		c.Auth.OIDC.AutoCreateUsers, c.Auth.OIDC.EndSessionLogout = true, true
	})
	front.Config.Handler = a.Handler
	admin.do("POST", "/api/v1/groups", obj{"name": "Parents", "idpClaim": "parents", "rules": []obj{{"permission": "children.view", "effect": "allow"}}, "children": []obj{}, "devices": []obj{}}, 201, nil)

	person := func() *client {
		c := &client{t: t, base: front.URL, http: &http.Client{Transport: front.Client().Transport}}
		c.http.Jar, _ = cookiejar.New(nil)
		return c
	}
	sam := person()
	var landed, query string
	sam.http.CheckRedirect = func(r *http.Request, _ []*http.Request) error {
		if !strings.HasPrefix(r.URL.String(), idp.URL) && !strings.HasPrefix(r.URL.Path, "/api/") {
			landed, query = r.URL.Path, r.URL.RawQuery
			return http.ErrUseLastResponse
		}
		return nil
	}
	sam.do("GET", "/api/v1/auth/oidc/start?returnTo=%2Freports", nil, 302, nil)
	if landed != "/reports" {
		t.Fatalf("landed on %q", landed)
	}
	var me obj
	sam.do("GET", "/api/v1/me", nil, 200, &me)
	sam.do("GET", "/api/v1/children", nil, 200, nil) // through the group of the claim
	sam.do("GET", "/api/v1/users", nil, 403, nil)

	// Proving it again takes a sign-in that is new, and by the same person.
	a.mustExec(t, `UPDATE user SET is_admin = 1 WHERE username = 'sam'`)
	var app obj
	sam.do("GET", "/api/v1/app-id", nil, 200, &app)
	if app["confirm"] != "oidc" || app["confirmed"] != false {
		t.Fatalf("app-id: %v", app)
	}
	sam.do("POST", "/api/v1/app-id", obj{"uuid": app["uuid"]}, 403, nil)
	confirm := func(with map[string]any, want string) {
		t.Helper()
		for k, v := range with {
			claims[k] = v
		}
		landed, query = "", ""
		sam.do("GET", "/api/v1/auth/oidc/start?confirm=true&returnTo=%2Fsettings%3Ftab%3Dserver", nil, 302, nil)
		if landed != "/settings" || query != "confirm="+want+"&tab=server" {
			t.Fatalf("%v: landed on %q with %q", with, landed, query)
		}
	}
	confirm(nil, "not_fresh")
	confirm(map[string]any{"auth_time": time.Now().Add(-time.Hour).Unix()}, "not_fresh")
	confirm(map[string]any{"auth_time": time.Now().Unix(), "sub": "43"}, "failed")
	sam.do("POST", "/api/v1/app-id", obj{"uuid": app["uuid"]}, 403, nil)
	confirm(map[string]any{"sub": "42"}, "done")
	sam.do("POST", "/api/v1/app-id", obj{"uuid": app["uuid"]}, 200, nil)
	stranger := person()
	stranger.do("GET", "/api/v1/auth/oidc/start?confirm=true", nil, 401, nil)

	// A callback that this browser did not start is refused, and lands on the sign-in page.
	other := person()
	other.http.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	other.do("GET", "/api/v1/auth/oidc/callback?state=made-up&code=code", nil, 302, nil)
	other.do("GET", "/api/v1/me", nil, 401, nil)
	if h := other.do("GET", "/api/v1/auth/oidc/start?returnTo=%2F%2Fevil.example", nil, 302, nil); !strings.HasPrefix(h.Get("Location"), idp.URL+"/auth?") {
		t.Fatalf("start sends to %q", h.Get("Location"))
	}

	h := sam.do("POST", "/api/v1/auth/logout", nil, 200, nil)
	if !strings.Contains(h.Get("X-Body"), idp.URL+"/end") {
		t.Errorf("logout does not end the provider's session: %s", h.Get("X-Body"))
	}
	sam.do("GET", "/api/v1/me", nil, 401, nil)
}

// Settings made in the web app: used without a restart, the secret never sent back, and a
// provider that is down reported instead of stopping the server.
func TestSignInSettings(t *testing.T) {
	idp := provider(t, map[string]any{"preferred_username": "sam", "name": "Sam"})
	a, admin := openWith(t, func(c *config.Config) { c.TrustedProxies = nil })
	var s obj
	admin.do("GET", "/api/v1/settings/sign-in", nil, 200, &s)
	if s["oidcLocked"] != false || !strings.HasSuffix(s["redirectUrl"].(string), "/api/v1/auth/oidc/callback") {
		t.Fatalf("start: %v", s)
	}
	o := s["oidc"].(obj)
	o["enabled"] = true
	admin.do("PUT", "/api/v1/settings/sign-in/oidc", o, 422, nil) // no issuer yet
	o["issuer"], o["clientId"], o["clientSecret"] = "http://127.0.0.1:1", "themis", "s3cret"
	admin.do("PUT", "/api/v1/settings/sign-in/oidc", o, 200, &s)
	if s["oidcProblem"] == nil {
		t.Fatal("a provider that is down is not reported")
	}
	var res obj
	o["issuer"] = idp.URL + "/" // one slash too many is put right
	admin.do("POST", "/api/v1/settings/sign-in/oidc/test", o, 200, &res)
	if res["ok"] != true {
		t.Fatalf("test: %v", res)
	}
	delete(o, "clientSecret")
	s = nil
	h := admin.do("PUT", "/api/v1/settings/sign-in/oidc", o, 200, &s)
	if s["oidcProblem"] != nil || s["oidc"].(obj)["hasSecret"] != true || strings.Contains(h.Get("X-Body"), "s3cret") {
		t.Fatalf("saved: %v", s)
	}
	var cfg obj
	admin.do("GET", "/api/v1/auth/config", nil, 200, &cfg)
	if cfg["oidc"] != true {
		t.Fatalf("sign-in page: %v", cfg)
	}
	if got := a.Auth.SignInSettings().OIDC.ClientSecret; got != "s3cret" {
		t.Fatalf("secret %q", got)
	}
	f := s["forwardAuth"].(obj)
	f["enabled"] = true
	admin.do("PUT", "/api/v1/settings/sign-in/forward-auth", f, 422, nil) // nobody may set the headers
	f["trustedProxies"] = []string{"10.0.0.0/8"}
	// Only one of the two is on, whichever was turned on last.
	on := func(what string, oidc, forward bool) {
		t.Helper()
		s = nil
		admin.do("GET", "/api/v1/settings/sign-in", nil, 200, &s)
		if s["oidc"].(obj)["enabled"] != oidc || s["forwardAuth"].(obj)["enabled"] != forward {
			t.Fatalf("%s: %v", what, s)
		}
	}
	admin.do("PUT", "/api/v1/settings/sign-in/forward-auth", f, 200, nil)
	on("forward auth turned on", false, true)
	o["enabled"] = false
	admin.do("PUT", "/api/v1/settings/sign-in/oidc", o, 200, nil)
	on("saved while off", false, true)
	o["enabled"] = true
	admin.do("PUT", "/api/v1/settings/sign-in/oidc", o, 200, nil)
	on("single sign-on turned on", true, false)
	// A database from before that rule has both.
	if _, err := a.Deps.DB.Exec(`UPDATE setting SET value_json = json_set(value_json, '$.enabled', json('true')) WHERE key = 'signin.forward'`); err != nil {
		t.Fatal(err)
	}
	if err := a.Deps.LoadSignIn(t.Context()); err != nil {
		t.Fatal(err)
	}
	on("both stored", true, false)
	o["enabled"] = false
	admin.do("PUT", "/api/v1/settings/sign-in/oidc", o, 200, nil)
	on("turned off after that", false, false)
	o["enabled"] = true

	_, admin = openWith(t, func(c *config.Config) {
		c.Locked = config.Locked{ForwardAuth: true}
		c.Auth.ForwardAuth.Enabled = true
	})
	admin.do("PUT", "/api/v1/settings/sign-in/oidc", o, 409, nil)

	_, admin = openWith(t, func(c *config.Config) {
		c.Locked = config.Locked{OIDC: true, ForwardAuth: true}
		c.Auth.OIDC.Enabled, c.Auth.OIDC.Issuer, c.Auth.OIDC.ClientID = true, "http://127.0.0.1:1", "themis"
	})
	s = nil
	admin.do("GET", "/api/v1/settings/sign-in", nil, 200, &s)
	if s["oidcLocked"] != true || s["oidcProblem"] == nil {
		t.Fatalf("from the file: %v", s)
	}
	admin.do("PUT", "/api/v1/settings/sign-in/oidc", o, 409, nil)
	admin.do("PUT", "/api/v1/settings/sign-in/forward-auth", f, 409, nil)
}

// The real listener with a self-signed certificate: a client that only knows the authority from
// the setup code must be able to connect, because the server sends the whole chain.
func TestServeSelfSigned(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	l.Close()
	cfg := config.Defaults()
	cfg.DataDir, cfg.Listen.Address, cfg.Listen.TLS, cfg.PublicURL = t.TempDir(), addr, config.TLSSelfSigned, "https://"+addr
	a, err := Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- a.Serve(ctx) }()

	pool := x509.NewCertPool()
	files, _ := filepath.Glob(filepath.Join(cfg.DataDir, "tls", "*ca*"))
	for _, f := range files {
		b, _ := os.ReadFile(f)
		if p, _ := pem.Decode(b); p != nil && p.Type == "CERTIFICATE" {
			pool.AppendCertsFromPEM(b)
		}
	}
	hc := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}
	eventually(t, "answers over TLS", func() bool {
		res, err := hc.Get("https://" + addr + "/healthz")
		if err != nil {
			return false
		}
		res.Body.Close()
		return res.StatusCode == 200 && len(res.TLS.PeerCertificates) == 2
	})
	hc.CloseIdleConnections()
	stop()
	if err := <-done; err != nil {
		t.Errorf("shutdown: %v", err)
	}
}

// Searching an address goes through the server, is remembered, and tells the search service
// nothing about the household.
func TestAddressSearch(t *testing.T) {
	var asked []*http.Request
	geo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r)
		_, _ = w.Write([]byte(`[{"display_name": "Main Street 1", "lat": "43.6", "lon": "-79.4"}, {"display_name": "broken", "lat": "x", "lon": "y"}]`))
	}))
	defer geo.Close()
	_, c := openWith(t, func(cfg *config.Config) { cfg.Maps.SearchURL = geo.URL + "/search" })
	var got []obj
	for range 2 {
		c.do("GET", "/api/v1/maps/search?q=main+street", nil, 200, &got)
	}
	if len(got) != 1 || got[0]["name"] != "Main Street 1" || got[0]["lat"] != 43.6 {
		t.Errorf("got %v", got)
	}
	if len(asked) != 1 || asked[0].Header.Get("Cookie") != "" || asked[0].Header.Get("Referer") != "" {
		t.Errorf("asked %d times: %v", len(asked), asked[0].Header)
	}
}

// A live picture goes to whoever watches, and the device is told when nobody does any more.
func TestLiveView(t *testing.T) {
	_, c := startWithAdmin(t)
	d := enrolTablet(t, c)
	jpeg := append([]byte{0xff, 0xd8, 0xff}, make([]byte, 100)...)
	d.raw("POST", "/api/device/v1/live/frame", "image/jpeg", jpeg, 200)
	if got := c.raw("GET", "/api/v1/devices/"+d.id+"/live", "", nil, 200); base64.StdEncoding.EncodeToString(got) != base64.StdEncoding.EncodeToString(jpeg) {
		t.Errorf("got %d bytes", len(got))
	}
	// What changed can also come as a request. It is refused when it builds on another picture.
	var answer obj
	if err := json.Unmarshal(d.raw("POST", "/api/device/v1/live/frame", "application/octet-stream", append([]byte("TIL1"), 1, 2, 3, 4, 1, 0, 0, 0, 0, 5, 0, 3), 200), &answer); err != nil || answer["keepSharing"] != true || answer["whole"] != true {
		t.Errorf("answer to changes: %v, %v", answer, err)
	}
	// Whoever waits gets the next picture as soon as it comes, and never the same one twice.
	next := func(after string) (string, []byte) {
		req, _ := http.NewRequest("GET", c.base+"/api/v1/devices/"+d.id+"/live?wait=true&after="+after, nil)
		res, err := c.http.Do(req)
		if err != nil {
			t.Error(err)
			return "", nil
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.Header.Get("X-Frame"), b
	}
	first, _ := next("0")
	came := make(chan string)
	go func() { n, b := next(first); came <- n + " " + strconv.Itoa(len(b)) }()
	time.Sleep(100 * time.Millisecond)
	d.raw("POST", "/api/device/v1/live/frame", "image/jpeg", jpeg[:50], 200)
	if got := <-came; first == "" || !strings.HasSuffix(got, " 50") || strings.HasPrefix(got, first+" ") {
		t.Errorf("after %q came %q", first, got)
	}
	c.do("POST", "/api/v1/devices/"+d.id+"/live/input", obj{"kind": "home"}, 409, nil) // no connection to send it over
}

// The web app and the device each keep one WebSocket for a live view, instead of a request per picture.
func TestLiveViewOverSockets(t *testing.T) {
	_, c := startWithAdmin(t)
	d := enrolTablet(t, c)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	dial := func(path string, by *client) *websocket.Conn {
		h := http.Header{}
		if by.token != "" {
			h.Set("Authorization", "Bearer "+by.token)
		}
		ws, _, err := websocket.Dial(ctx, "wss"+strings.TrimPrefix(c.base, "https")+path, &websocket.DialOptions{HTTPClient: by.http, HTTPHeader: h})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = ws.CloseNow() })
		return ws
	}
	// message reads until one of a kind comes; the device also hears of commands and rules.
	message := func(ws *websocket.Conn, kind string) (m struct {
		Type, Error string
		Data        obj
	}) {
		t.Helper()
		for m.Type != kind {
			if err := wsjson.Read(ctx, ws, &m); err != nil {
				t.Fatal(kind, err)
			}
		}
		return m
	}
	jpeg := func(n int) []byte { return append([]byte{0xff, 0xd8, 0xff}, make([]byte, n)...) }
	picture := func(ws *websocket.Conn, want int) {
		t.Helper()
		kind, b, err := ws.Read(ctx)
		for err == nil && kind == websocket.MessageText && bytes.Contains(b, []byte(`"type":"state"`)) { // who watches
			kind, b, err = ws.Read(ctx)
		}
		if err != nil || kind != websocket.MessageBinary || len(b) != want+3 {
			t.Fatalf("got %v, %d bytes, %v; want %d", kind, len(b), err, want+3)
		}
	}
	var first obj
	if err := json.Unmarshal(d.raw("POST", "/api/device/v1/live/frame", "image/jpeg", jpeg(1), 200), &first); err != nil || first["socket"] != true {
		t.Fatalf("got %v, %v", first, err)
	}
	dev := dial("/api/device/v1/ws", d.client)
	view := dial("/api/v1/devices/"+d.id+"/live/ws", c)
	picture(view, 1)
	send := func(n int) {
		t.Helper()
		if err := dev.Write(ctx, websocket.MessageBinary, jpeg(n)); err != nil {
			t.Fatal(err)
		}
		if a := message(dev, "live_ack"); a.Data["keepSharing"] != true {
			t.Errorf("answer to a picture: %v", a)
		}
	}
	send(2)
	picture(view, 2)
	// Two are on their way. Whoever is slow gets the newest next, not every one in between.
	for n := 3; n < 6; n++ {
		send(n)
	}
	if err := wsjson.Write(ctx, view, obj{"type": "next"}); err != nil {
		t.Fatal(err)
	}
	picture(view, 5)

	// A device learns that it can send only what changed, and that it has to begin with a whole picture.
	if first["tiles"] != true {
		t.Errorf("no tiles: %v", first)
	}
	nothing := append([]byte("TIL1"), 1, 2, 3, 4, 1, 0, 0, 0, 0, 5, 0, 3)
	if err := dev.Write(ctx, websocket.MessageBinary, nothing); err != nil {
		t.Fatal(err)
	}
	if a := message(dev, "live_ack"); a.Data["keepSharing"] != true || a.Data["whole"] != true {
		t.Errorf("answer to changes in an unknown picture: %v", a)
	}
	// A viewer that lost its picture gets a whole one, though nothing new came.
	_ = wsjson.Write(ctx, view, obj{"type": "next", "whole": true})
	picture(view, 5)

	_ = wsjson.Write(ctx, view, obj{"type": "input", "data": obj{"kind": "tap", "x": 0.5, "y": 0.25}})
	if m := message(dev, "live_input"); m.Data["kind"] != "tap" || m.Data["y"] != 0.25 {
		t.Errorf("input: %v", m)
	}
	for _, bad := range []obj{{"kind": "explode"}, {"kind": "tap", "x": 7}, {"kind": "text"}} {
		_ = wsjson.Write(ctx, view, obj{"type": "input", "data": bad})
		if m := message(view, "input_failed"); m.Error == "" {
			t.Errorf("%v: %v", bad, m)
		}
	}

	// Sound goes only to a viewer that asked for it, and the device gets no answer to it.
	sound := func(n byte) []byte { return []byte{'S', 'N', 'D', '1', 0xc0, 0x5d, 0, 0, n, 0} }
	noise := func(n byte) {
		t.Helper()
		if err := dev.Write(ctx, websocket.MessageBinary, sound(n)); err != nil {
			t.Fatal(err)
		}
	}
	noise(1)
	send(6)
	_ = wsjson.Write(ctx, view, obj{"type": "next"})
	picture(view, 6)
	_ = wsjson.Write(ctx, view, obj{"type": "sound", "on": true})
	// When it arrives there isn't known here, so it is made until some comes back.
	heard := make(chan []byte)
	go func() {
		for {
			kind, b, err := view.Read(ctx)
			if err != nil {
				return
			}
			if kind == websocket.MessageBinary {
				heard <- b
			}
		}
	}()
	var got []byte
	for n := byte(2); got == nil && n < 100; n++ {
		noise(n)
		select {
		case got = <-heard:
		case <-time.After(50 * time.Millisecond):
		}
	}
	if len(got) != 10 || !bytes.HasPrefix(got, sound(0)[:8]) || got[8] < 2 {
		t.Errorf("sound: %v", got)
	}

	// Without the permission there is no connection.
	c.do("POST", "/api/v1/users/builtin", obj{"username": "guest", "name": "Guest", "email": "", "password": "correct horse", "isAdmin": false, "groups": []string{}}, 201, nil)
	jar, _ := cookiejar.New(nil)
	guest := &client{t: t, base: c.base, http: &http.Client{Transport: c.http.Transport, Jar: jar}}
	guest.do("POST", "/api/v1/auth/login", obj{"username": "guest", "password": "correct horse"}, 200, nil)
	if _, res, err := websocket.Dial(ctx, "wss"+strings.TrimPrefix(c.base, "https")+"/api/v1/devices/"+d.id+"/live/ws", &websocket.DialOptions{HTTPClient: guest.http}); err == nil || res.StatusCode != 403 {
		t.Errorf("guest: %v, %v", res, err)
	}
}

// One person at most is in control of a device, and what they ask of it is put together with what
// everybody else who watches needs.
func TestOneControlsOthersWatch(t *testing.T) {
	srv, c := startWithAdmin(t)
	srv.Deps.LiveRecheck = 100 * time.Millisecond
	d := enrolTablet(t, c)
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	dial := func(path string, by *client) *websocket.Conn {
		h := http.Header{}
		if by.token != "" {
			h.Set("Authorization", "Bearer "+by.token)
		}
		ws, _, err := websocket.Dial(ctx, "wss"+strings.TrimPrefix(c.base, "https")+path, &websocket.DialOptions{HTTPClient: by.http, HTTPHeader: h})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = ws.CloseNow() })
		return ws
	}
	path := "/api/v1/devices/" + d.id
	send := func(by *client, code int, kind string, payload obj) obj {
		t.Helper()
		var out obj
		by.do("POST", path+"/commands", obj{"kind": kind, "payload": payload}, code, &out)
		return out
	}
	dev := dial("/api/device/v1/ws", d.client)
	// told is the next command that the device gets.
	told := func(kind string, want obj) {
		t.Helper()
		for {
			var m struct {
				Type string
				Data struct {
					Kind    string
					Payload obj
				}
			}
			if err := wsjson.Read(ctx, dev, &m); err != nil {
				t.Fatal(kind, err)
			}
			if m.Type != "command" {
				continue
			}
			if got := m.Data; got.Kind != kind || !maps.Equal(got.Payload, want) {
				t.Fatalf("the device was told %s %v, want %s %v", got.Kind, got.Payload, kind, want)
			}
			return
		}
	}
	state := func(ws *websocket.Conn, want string) {
		t.Helper()
		var got string
		for got != want {
			var m struct {
				Type, Controller string
				Viewers          int
				Mine, Paused     bool
			}
			if err := wsjson.Read(ctx, ws, &m); err != nil {
				t.Fatalf("%v; last %q, want %q", err, got, want)
			}
			if m.Type == "state" {
				got = fmt.Sprint(m.Viewers, " ", m.Controller, " ", m.Mine, " ", m.Paused)
			}
		}
	}
	groups := map[string]obj{}
	member := func(name string, rules ...obj) *client {
		var g obj
		defer func() { groups[name] = g }()
		c.do("POST", "/api/v1/groups", obj{"name": name, "idpClaim": "", "rules": rules, "children": []obj{}, "devices": []obj{{"deviceId": d.id}}}, 201, &g)
		c.do("POST", "/api/v1/users/builtin", obj{"username": name, "name": name, "email": "", "password": "correct horse", "isAdmin": false, "groups": []any{g["id"]}}, 201, nil)
		jar, _ := cookiejar.New(nil)
		m := &client{t: t, base: c.base, http: &http.Client{Transport: c.http.Transport, Jar: jar}}
		m.do("POST", "/api/v1/auth/login", obj{"username": name, "password": "correct horse"}, 200, nil)
		return m
	}
	allow := func(p string) obj { return obj{"permission": p, "effect": "allow"} }
	bob := member("Bob", allow("devices.view"), allow("devices.screen"), allow("devices.control"))
	eve := member("Eve", allow("devices.view"), allow("devices.screen"))

	a := dial(path+"/live/ws?viewer=a", c)
	state(a, "1  false false")
	send(c, 201, "start_live_share", obj{"control": true, "viewer": "a"})
	told("start_live_share", obj{"control": true, "pause": false})
	b := dial(path+"/live/ws?viewer=b", bob)
	// Watching takes nothing away from whoever is in control.
	send(bob, 201, "start_live_share", obj{"control": false, "viewer": "b"})
	told("start_live_share", obj{"control": true, "pause": false})
	if e := send(bob, 409, "start_live_share", obj{"control": true, "viewer": "b"}); e["detail"] != "in_control" {
		t.Errorf("a second one in control: %v", e)
	}
	_ = wsjson.Write(ctx, b, obj{"type": "input", "data": obj{"kind": "home"}})
	for {
		var m struct{ Type, Error string }
		if err := wsjson.Read(ctx, b, &m); err != nil {
			t.Fatal(err)
		}
		if m.Type == "input_failed" {
			if m.Error != "not_in_control" {
				t.Error(m)
			}
			break
		}
	}
	bob.do("POST", path+"/live/input", obj{"kind": "home"}, 409, nil)
	// Pausing the rules needs control and the permission for it.
	send(c, 422, "start_live_share", obj{"control": false, "pause": true, "viewer": "a"})
	send(eve, 403, "start_live_share", obj{"control": true, "viewer": "e", "takeOver": true})
	send(c, 201, "start_live_share", obj{"control": true, "pause": true, "viewer": "a"})
	told("start_live_share", obj{"control": true, "pause": true})
	send(bob, 201, "start_live_share", obj{"control": true, "viewer": "b", "takeOver": true})
	// Bob couldn't have paused the rules, so they don't stay paused for him.
	told("start_live_share", obj{"control": true, "pause": false})
	state(a, "2 Bob false false")
	state(b, "2 Bob true false")
	send(bob, 403, "start_live_share", obj{"control": true, "pause": true, "viewer": "b"})
	c.do("POST", path+"/commands", obj{"kind": "resume_restrictions"}, 201, nil)
	told("resume_restrictions", nil)
	// Closing one window doesn't end what the other one sees, but it ends its own control.
	send(bob, 201, "stop_live_share", obj{"viewer": "b"})
	told("start_live_share", obj{"control": false, "pause": false})
	_ = b.CloseNow()
	state(a, "1  false false")
	// Whoever vanishes while in control loses it, and the rules come back.
	b = dial(path+"/live/ws?viewer=b", c)
	send(c, 201, "start_live_share", obj{"control": true, "pause": true, "viewer": "b"})
	told("start_live_share", obj{"control": true, "pause": true})
	_ = b.CloseNow()
	told("start_live_share", obj{"control": false, "pause": false})
	state(a, "1  false false")
	// Whoever loses the permission while in control loses the pause, or control.
	ann := member("Ann", allow("devices.view"), allow("devices.screen"), allow("devices.control"), allow("devices.command"))
	may := func(rules ...obj) {
		if code, got := c.edit("group", "/api/v1/groups", groups["Ann"]["id"].(string), obj{"rules": rules}); code != 200 {
			t.Fatal(code, got)
		}
	}
	n := dial(path+"/live/ws?viewer=n", ann)
	send(ann, 201, "start_live_share", obj{"control": true, "pause": true, "viewer": "n"})
	told("start_live_share", obj{"control": true, "pause": true})
	state(n, "2 Ann true true")
	may(allow("devices.view"), allow("devices.screen"), allow("devices.control"))
	told("start_live_share", obj{"control": true, "pause": false})
	state(n, "2 Ann true false")
	may(allow("devices.view"), allow("devices.screen"))
	told("start_live_share", obj{"control": false, "pause": false})
	state(n, "2  false false")
	_ = n.CloseNow()
	state(a, "1  false false")
	send(c, 201, "stop_live_share", obj{"viewer": "a"})
	told("stop_live_share", nil)
}
