package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/Cerothen/themis/server/internal/ca"
	"github.com/Cerothen/themis/server/internal/config"
	"github.com/Cerothen/themis/server/internal/hub"
)

// These tests attack the server the way somebody with an account, a stolen token or a page of
// their own would. docs/spec/security.md lists what they defend.

// code sends a request and returns the status and the answer, whatever they are.
func (c *client) code(method, path string, body any, header ...string) (int, string) {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.base+path, rd)
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	for i := 0; i < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// refused expects a 403.
func (c *client) refused(what, method, path string, body any) {
	c.t.Helper()
	if code, got := c.code(method, path, body); code != 403 {
		c.t.Errorf("%s: %s %s answered %d %s", what, method, path, code, got)
	}
}

// notDone expects a bulk change that did nothing.
func (c *client) notDone(what, path string, body any) {
	c.t.Helper()
	var r struct{ Done int }
	code, got := c.code("PATCH", path, body)
	_ = json.Unmarshal([]byte(got), &r)
	if code == 200 && r.Done > 0 || code >= 500 {
		c.t.Errorf("%s: PATCH %s answered %d %s", what, path, code, got)
	}
}

// edit reads an item, changes it and sends it back with the edit lock.
func (c *client) edit(kind, path, id string, change obj) (int, string) {
	c.t.Helper()
	var item obj
	c.do("GET", path+"/"+id, nil, 200, &item)
	for k, v := range change {
		item[k] = v
	}
	c.do("POST", "/api/v1/locks", obj{"kind": kind, "id": id}, 200, nil)
	defer c.do("DELETE", "/api/v1/locks/"+kind+"/"+id, nil, 204, nil)
	return c.code("PUT", path+"/"+id, item)
}

func allow(perms ...string) []obj {
	out := []obj{}
	for _, p := range perms {
		out = append(out, obj{"permission": p, "effect": "allow"})
	}
	return out
}

func permGroup(admin *client, name string, rules []obj, children, devices []string) string {
	kids, devs := []obj{}, []obj{}
	for _, id := range children {
		kids = append(kids, obj{"childId": id})
	}
	for _, id := range devices {
		devs = append(devs, obj{"deviceId": id})
	}
	return createdID(admin, "/api/v1/groups", obj{"name": name, "idpClaim": "", "rules": rules, "children": kids, "devices": devs})
}

func asToken(c *client, perms ...string) *client {
	var made struct{ Token string }
	c.do("POST", "/api/v1/me/tokens", obj{"name": "script", "permissions": append([]string{}, perms...)}, 201, &made)
	return &client{t: c.t, base: c.base, http: &http.Client{Transport: c.http.Transport}, token: made.Token}
}

// Somebody who manages users can't get, or hand out, more than they have themselves.
func TestUserManagerCantGainRights(t *testing.T) {
	_, admin, ids := household(t)
	child, device := ids("/children/"), ids("/devices/")
	kim := newChild(admin, "Kim")
	own := permGroup(admin, "Managers", allow("users.manage", "children.view"), []string{kim}, nil)
	strong := permGroup(admin, "Strong", allow("devices.terminal", "devices.view", "children.view", "children.edit"), []string{child}, []string{device})
	held := permGroup(admin, "Held back", []obj{{"permission": "settings.server", "effect": "deny"}}, nil, nil)
	server := permGroup(admin, "Server", allow("settings.server"), nil, nil)
	mallory, me := signInAs(admin, "mallory", own, held)
	_, boss := signInAs(admin, "boss", strong)
	_, limited := signInAs(admin, "limited", held, server)
	var adminMe obj
	admin.do("GET", "/api/v1/me", nil, 200, &adminMe)
	root := adminMe["id"].(string)

	groups := func(l ...string) []obj {
		out := []obj{}
		for _, g := range l {
			out = append(out, obj{"groupId": g})
		}
		return out
	}
	const users, perms = "/api/v1/users", "/api/v1/groups"
	refused := func(what string, code int, body string) {
		t.Helper()
		if code != 403 {
			t.Errorf("%s: %d %s", what, code, body)
		}
	}
	mallory.notDone("making oneself administrator in bulk", users+"?ids="+me, obj{"isAdmin": true})
	mallory.notDone("disabling the administrator in bulk", users+"?ids="+root, obj{"disabled": true})
	mallory.notDone("another address for the administrator", users+"?ids="+root, obj{"email": "mallory@example.org"})
	mallory.notDone("another address for somebody stronger", users+"?ids="+boss, obj{"email": "mallory@example.org"})
	try := func(what, kind, path, id string, change obj) {
		t.Helper()
		code, body := mallory.edit(kind, path, id, change)
		refused(what, code, body)
	}
	try("making oneself administrator", "user", users, me, obj{"isAdmin": true})
	try("joining a stronger group", "user", users, me, obj{"groups": groups(own, strong)})
	try("putting the group that allows before the one that denies", "user", users, limited, obj{"groups": groups(server, held)})
	try("more rules for one's own group", "group", perms, own, obj{"rules": allow("users.manage", "children.view", "devices.terminal")})
	try("more rights for a child one has", "group", perms, own, obj{"rules": allow("users.manage", "children.view", "children.edit")})
	try("another child for one's own group", "group", perms, own, obj{"children": []obj{{"childId": kim}, {"childId": child}}})
	try("another device for one's own group", "group", perms, own, obj{"devices": []obj{{"deviceId": device}}})
	try("a stronger group for everybody of an identity provider", "group", perms, strong, obj{"idpClaim": "everyone"})
	try("lifting what a group denies", "group", perms, held, obj{"rules": []obj{}})
	try("changing the administrator", "user", users, root, obj{"name": "Nobody"})
	mallory.refused("deleting a group that denies", "DELETE", perms+"/"+held, nil)
	mallory.refused("deleting the administrator", "DELETE", users+"/"+root, nil)
	mallory.refused("the administrator's password", "PUT", users+"/"+root+"/password", obj{"password": "mallory was here"})
	mallory.refused("a stronger person's password", "PUT", users+"/"+boss+"/password", obj{"password": "mallory was here"})
	mallory.refused("a new group with more", "POST", perms, obj{"name": "x", "idpClaim": "", "rules": allow("devices.terminal"), "children": []obj{}, "devices": []obj{}})
	mallory.refused("a new administrator", "POST", users+"/builtin", obj{"username": "x", "name": "x", "email": "", "password": "correct horse", "isAdmin": true, "groups": []string{}})
	mallory.refused("a new person in a stronger group", "POST", users+"/builtin", obj{"username": "y", "name": "y", "email": "", "password": "correct horse", "isAdmin": false, "groups": []string{strong}})
	if code, body := admin.edit("user", users, boss, obj{"disabled": true}); code != 200 {
		t.Fatal(code, body)
	}
	try("switching a stronger account on again", "user", users, boss, obj{"disabled": false})

	var list []obj
	admin.do("GET", users, nil, 200, &list)
	for _, u := range list {
		if u["username"] == "y" || u["username"] == "x" || u["isAdmin"] == true && u["id"] != root {
			t.Errorf("a refused account is there all the same: %v", u)
		}
	}
	// What is within one's own rights still works.
	small := permGroup(mallory, "Grandparents", allow("children.view"), []string{kim}, nil)
	createdID(mallory, users+"/builtin", obj{"username": "gran", "name": "Gran", "email": "", "password": "correct horse", "isAdmin": false, "groups": []string{small}})
	_, weak := signInAs(admin, "weak", small)
	if code, body := mallory.edit("user", users, weak, obj{"name": "Grandpa", "email": "grandpa@example.org"}); code != 200 {
		t.Error("renaming somebody:", code, body)
	}
	mallory.do("PUT", users+"/"+weak+"/password", obj{"password": "a new password"}, 204, nil)
	mallory.do("PATCH", users+"?ids="+weak, obj{"disabled": true}, 200, nil)
	mallory.do("DELETE", users+"/"+weak, nil, 200, nil)
}

// Changing several items at once goes through the checks of a single save.
func TestBulkChangesAreChecked(t *testing.T) {
	_, admin := startWithAdmin(t)
	var me obj
	admin.do("GET", "/api/v1/me", nil, 200, &me)
	admin.notDone("the last administrator", "/api/v1/users?ids="+me["id"].(string), obj{"isAdmin": false})
	admin.notDone("the last administrator", "/api/v1/users?ids="+me["id"].(string), obj{"disabled": true})
	admin.notDone("the wrong type", "/api/v1/users?ids="+me["id"].(string), obj{"name": 7})
	admin.notDone("a field of its own", "/api/v1/users?ids="+me["id"].(string), obj{"id": "x"})
	editor, _ := signInAs(admin, "editor", permGroup(admin, "Editors", allow("policies.view", "policies.edit"), nil, nil))
	var list []obj
	editor.do("GET", "/api/v1/policies?kind=device", nil, 200, &list)
	i := slices.IndexFunc(list, func(p obj) bool { return p["isDefault"] == true })
	editor.notDone("a default policy without defaults.edit", "/api/v1/policies?ids="+list[i]["id"].(string), obj{"name": "Mine"})
}

// A token that was narrowed to a few permissions doesn't carry its owner's administrator powers.
func TestNarrowTokens(t *testing.T) {
	_, admin := startWithAdmin(t)
	var me obj
	admin.do("GET", "/api/v1/me", nil, 200, &me)
	id := me["id"].(string)
	tok := asToken(admin, "users.manage", "settings.server", "children.view", "agents.manage", "devices.view")
	tok.do("GET", "/api/v1/children", nil, 200, nil)
	tok.refused("sign-in settings", "GET", "/api/v1/settings/sign-in", nil)
	tok.refused("another identity provider", "PUT", "/api/v1/settings/sign-in/oidc", obj{"enabled": true, "issuer": "https://evil.example", "clientId": "x", "scopes": []string{}, "groupsClaim": "", "usernameClaim": "", "emailClaim": "",
		"buttonLabel": "", "autoCreateUsers": true, "linkByEmail": true, "allowedEmailDomains": []string{}, "endSessionLogout": false})
	tok.refused("a new CA", "POST", "/api/v1/ca/rotate", nil)
	tok.refused("a new signing key", "POST", "/api/v1/signing-key/new", nil)
	tok.refused("a new administrator", "POST", "/api/v1/users/builtin", obj{"username": "x", "name": "x", "email": "", "password": "correct horse", "isAdmin": true, "groups": []string{}})
	tok.refused("the administrator's password", "PUT", "/api/v1/users/"+id+"/password", obj{"password": "mallory was here"})
	tok.refused("a new token", "POST", "/api/v1/me/tokens", obj{"name": "more", "permissions": []string{}})
	tok.refused("signing others out", "DELETE", "/api/v1/me/sessions/others", nil)
	tok.refused("the list of sessions", "GET", "/api/v1/me/sessions", nil)
	tok.refused("the list of tokens", "GET", "/api/v1/me/tokens", nil)
	tok.refused("another address", "PUT", "/api/v1/me", obj{"name": "x", "email": "x@example.org", "theme": "", "language": "", "timezone": "", "dateFormat": ""})
	tok.notDone("no administrator any more", "/api/v1/users?ids="+id, obj{"email": "x@example.org"})
	// Any token: what decides how somebody signs in needs a sign-in.
	full := asToken(admin)
	full.do("GET", "/api/v1/settings/sign-in", nil, 200, nil)
	full.refused("a new token with a token", "POST", "/api/v1/me/tokens", obj{"name": "more", "permissions": []string{}})
	full.refused("the password with a token", "PUT", "/api/v1/me/password", obj{"current": "correct horse", "new": "mallory was here"})
}

// A backup holds every key and password hash, so whoever may change server settings can't fetch one.
func TestBackupsAreForAdministrators(t *testing.T) {
	_, admin := startWithAdmin(t)
	var run obj
	admin.do("POST", "/api/v1/backups/run", nil, 200, &run)
	helper, _ := signInAs(admin, "helper", permGroup(admin, "Helpers", allow("settings.server"), nil, nil))
	helper.do("GET", "/api/v1/backups", nil, 200, nil)
	helper.do("POST", "/api/v1/backups/run", nil, 200, nil)
	helper.refused("fetching a backup", "GET", "/api/v1/backups/"+run["id"].(string)+"/download", nil)
	helper.refused("deleting a backup", "DELETE", "/api/v1/backups/"+run["id"].(string), nil)
	settings := obj{"enabled": true, "frequency": "daily", "keep": 3, "includeMedia": false}
	helper.do("PUT", "/api/v1/backups/settings", settings, 204, nil)
	helper.refused("backups without encryption", "PUT", "/api/v1/backups/settings", with(settings, "passphrase", ""))
	admin.do("GET", "/api/v1/backups/"+run["id"].(string)+"/download", nil, 200, nil)
}

func anonymous(c *client) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: c.t, base: c.base, http: &http.Client{Transport: c.http.Transport, Jar: jar}}
}

// Pages of other sites, and of other programs on the same machine or domain, can't use somebody's
// sign-in.
func TestOtherSitesCantAct(t *testing.T) {
	_, admin := startWithAdmin(t)
	host := strings.TrimPrefix(admin.base, "https://")
	body := obj{"name": "x"}
	for _, x := range []struct {
		what   string
		header []string
		passes bool
	}{
		{"the web app", []string{"Sec-Fetch-Site", "same-origin", "Origin", admin.base}, true},
		{"another site", []string{"Sec-Fetch-Site", "cross-site", "Origin", "https://evil.example"}, false},
		{"another port or subdomain", []string{"Sec-Fetch-Site", "same-site", "Origin", "https://127.0.0.1:1"}, false},
		{"an old browser elsewhere", []string{"Origin", "https://evil.example"}, false},
		{"a frame without an origin", []string{"Origin", "null"}, false},
		{"an old browser here", []string{"Origin", admin.base}, true},
		{"behind a proxy that changes the host", []string{"Origin", "http://family.home", "X-Forwarded-Host", "family.home"}, true},
		{"elsewhere behind such a proxy", []string{"Origin", "http://evil.example", "X-Forwarded-Host", "family.home"}, false},
		{"a script", nil, true},
	} {
		code, got := admin.code("POST", "/api/v1/children", body, x.header...)
		if strings.Contains(got, "cross-site") == x.passes {
			t.Errorf("%s: %d %s", x.what, code, got)
		}
		// Signing somebody in as the attacker is refused too.
		if code, got := anonymous(admin).code("POST", "/api/v1/auth/login", obj{"username": "x", "password": "y"}, x.header...); (code == 403) == x.passes {
			t.Errorf("%s, signing in: %d %s", x.what, code, got)
		}
	}
	for _, origin := range []string{"https://evil.example", "https://" + host + ".evil.example", "null"} {
		code, _ := admin.code("GET", "/api/v1/ws", nil, "Origin", origin, "Connection", "Upgrade", "Upgrade", "websocket", "Sec-WebSocket-Version", "13", "Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
		if code != 403 {
			t.Errorf("a socket from %s: %d", origin, code)
		}
	}
}

func TestSecurityHeaders(t *testing.T) {
	_, c := openWith(t, func(cfg *config.Config) { cfg.Maps.TileURL = "https://{s}.tile.example.org/{z}/{x}/{y}.png" })
	for _, path := range []string{"/", "/settings/server", "/api/v1/me", "/api/v1/nothing", "/api/docs", "/healthz"} {
		req, _ := http.NewRequest("GET", c.base+path, nil)
		res, err := c.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		h := res.Header
		csp := h.Get("Content-Security-Policy")
		if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("X-Frame-Options") == "" || h.Get("Strict-Transport-Security") == "" || h.Get("Referrer-Policy") == "" || csp == "" {
			t.Errorf("%s: %v", path, h)
		}
		if script := part(csp, "script-src"); strings.Contains(script, "unsafe") || strings.Contains(script, "*") {
			t.Errorf("%s allows scripts: %s", path, csp)
		}
	}
	req, _ := http.NewRequest("GET", c.base+"/", nil)
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	csp := res.Header.Get("Content-Security-Policy")
	for _, want := range []string{"frame-src 'self'", "frame-ancestors 'self'", "object-src 'none'", "base-uri 'none'", "https://*.tile.example.org"} {
		if !strings.Contains(csp, want) {
			t.Errorf("no %s in %s", want, csp)
		}
	}
}

func part(csp, name string) string {
	for p := range strings.SplitSeq(csp, ";") {
		if p = strings.TrimSpace(p); strings.HasPrefix(p, name+" ") {
			return p
		}
	}
	return ""
}

// Many guesses at the same moment don't get past the limit together.
func TestGuessingInParallel(t *testing.T) {
	_, admin := startWithAdmin(t)
	thief := anonymous(admin)
	var mu sync.Mutex
	got := map[int]int{}
	var wg sync.WaitGroup
	for range 30 {
		wg.Go(func() {
			code, _ := thief.code("POST", "/api/v1/auth/login", obj{"username": "parent", "password": "wrong"})
			mu.Lock()
			got[code]++
			mu.Unlock()
		})
	}
	wg.Wait()
	if got[401] > 5 || got[401]+got[429] != 30 {
		t.Errorf("answers to 30 guesses: %v", got)
	}
}

// Two visitors of a new server at the same time: one becomes the administrator.
func TestOnlyOneFirstRun(t *testing.T) {
	cfg := config.Defaults()
	cfg.DataDir = t.TempDir()
	a, err := Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(a.Handler)
	defer func() { srv.Close(); a.Close() }()
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Go(func() {
			c := anonymous(&client{t: t, base: srv.URL, http: srv.Client()})
			c.code("POST", "/api/v1/auth/first-run", obj{"username": "p" + itoa(i), "password": "correct horse", "name": "P"})
		})
	}
	wg.Wait()
	if n := count(t, a, `SELECT count(*) FROM user`); n != 1 {
		t.Errorf("%d administrators", n)
	}
}

// The live events of the web app tell people only about their own children and devices, never
// what is in a command, and stop with the sign-in.
func TestEventsStayPrivate(t *testing.T) {
	defer hub.CheckEvery(50 * time.Millisecond)()
	_, admin, ids := household(t)
	device := ids("/devices/")
	other := enrolTablet(t, admin).id
	aunt, _ := signInAs(admin, "aunt", permGroup(admin, "Aunts", allow("devices.view"), nil, []string{other}))
	ws := dialWS(t, aunt, "/api/v1/ws")
	all := dialWS(t, admin, "/api/v1/ws")
	d := enrolTablet(t, admin)
	dialWS(t, &client{t: t, base: admin.base, http: admin.http, token: d.session(200)}, "/api/device/v1/ws")
	next(t, all, "device.status")
	admin.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": "message", "payload": obj{"text": "very private"}}, 201, nil)
	if m := next(t, all, "command.updated"); strings.Contains(itself(m), "private") {
		t.Errorf("a command's text went out: %v", m)
	}
	admin.do("PATCH", "/api/v1/devices?ids="+device, obj{"name": "Secret"}, 200, nil)
	admin.do("PATCH", "/api/v1/devices?ids="+other, obj{"name": "Known"}, 200, nil)
	for {
		m := next(t, ws, "entity.changed")
		text := itself(m)
		if strings.Contains(text, device) || strings.Contains(text, d.id) {
			t.Errorf("the aunt hears about %s", text)
		}
		if strings.Contains(text, other) {
			break
		}
	}
	aunt.do("POST", "/api/v1/auth/logout", nil, 200, nil)
	eventually(t, "the socket closes after the sign-out", func() bool {
		var m obj
		return wsjson.Read(t.Context(), ws, &m) != nil
	})
}

func itself(v any) string { b, _ := json.Marshal(v); return string(b) }

// A shell ends for somebody who loses the permission while it is open, also when they keep it
// for another device.
func TestTerminalFollowsPermission(t *testing.T) {
	_, admin, ids := household(t)
	device, other := ids("/devices/"), enrolTablet(t, admin).id
	perms := allow("devices.view", "devices.terminal")
	first := permGroup(admin, "One", perms, nil, []string{device})
	second := permGroup(admin, "Two", perms, nil, []string{other})
	tech, id := signInAs(admin, "tech", first, second)
	var term struct{ ID string }
	tech.do("POST", "/api/v1/devices/"+device+"/terminal", obj{"cols": 80, "rows": 24}, 201, &term)
	tech.do("POST", "/api/v1/terminals/"+term.ID+"/input", obj{"data": "bHM="}, 204, nil)
	if code, body := admin.edit("user", "/api/v1/users", id, obj{"groups": []obj{{"groupId": second}}}); code != 200 {
		t.Fatal(code, body)
	}
	if code, body := tech.code("POST", "/api/v1/terminals/"+term.ID+"/input", obj{"data": "bHM="}); code != 404 && code != 403 {
		t.Errorf("still typing: %d %s", code, body)
	}
}

// Who sets the users of a shared device can't remove a child they don't see, or add one.
func TestSharedDeviceKeepsOtherChildren(t *testing.T) {
	_, admin, ids := household(t)
	sam, device, kim := ids("/children/"), ids("/devices/"), newChild(admin, "Kim")
	path := "/api/v1/devices/" + device + "/assignment"
	set := func(c *client, want int, kids ...string) {
		t.Helper()
		c.do("POST", "/api/v1/locks", obj{"kind": "device", "id": device}, 200, nil)
		c.do("PUT", path, obj{"loginMode": "ask", "childIds": append([]string{}, kids...)}, want, nil)
		c.do("DELETE", "/api/v1/locks/device/"+device, nil, 204, nil)
	}
	aunt, _ := signInAs(admin, "aunt", permGroup(admin, "Aunts", allow("devices.view", "devices.edit", "children.view"), []string{kim}, []string{device}))
	set(aunt, 422, kim, sam)
	set(admin, 200, sam)
	set(aunt, 200, kim)
	var now struct{ ChildIDs []string }
	admin.do("GET", path, nil, 200, &now)
	if len(now.ChildIDs) != 2 {
		t.Errorf("children on the device: %v", now.ChildIDs)
	}
}

// A stranger can't make the server store what they send: the answer comes before the body is
// read, for uploads of gigabytes most of all. The same for somebody without the permission.
func TestBigBodiesAreRefusedUnread(t *testing.T) {
	_, admin, ids := household(t)
	stranger := anonymous(admin)
	guest, _ := signInAs(admin, "guest")
	uploads := []string{"upload-to-device", "upload-app-file", "upload-agent", "upload-custom-game"}
	unread := func(who string, c *client, r route, want int) {
		sent := &countingBody{left: 64 << 20}
		req, _ := http.NewRequest(r.method, c.base+param.ReplaceAllStringFunc(r.path, func(string) string { return ids(r.path) }), sent)
		req.Header.Set("Content-Type", r.kind)
		res, err := c.http.Do(req)
		if err != nil {
			t.Errorf("%s: %s: %v", who, r.id, err)
			return
		}
		res.Body.Close()
		if res.StatusCode != want || sent.read.Load() > 8<<20 {
			t.Errorf("%s: %s answered %d after %d bytes", who, r.id, res.StatusCode, sent.read.Load())
		}
	}
	n := 0
	for _, r := range routes(t) {
		if r.body == nil || slices.Contains(public, r.id) || r.id == "logout" {
			continue
		}
		unread("a stranger", stranger, r, 401)
		if slices.Contains(uploads, r.id) {
			n++
			unread("a guest", guest, r, 403)
		}
	}
	if n != len(uploads) {
		t.Errorf("only %d uploads tried", n)
	}
}

type countingBody struct {
	left int
	read atomic.Int64
}

func (b *countingBody) Read(p []byte) (int, error) {
	if b.left == 0 {
		return 0, io.EOF
	}
	n := min(len(p), b.left)
	b.left -= n
	b.read.Add(int64(n))
	return n, nil
}

// Files for devices are signed and sent from the disk, and their signature is right.
func TestLargeFilesAreSignedFromTheDisk(t *testing.T) {
	a, admin := startWithAdmin(t)
	content := bytes.Repeat([]byte("0123456789abcdef"), 1<<20)
	f := putSoftware(t, admin, "tool.exe", content, map[string]string{"os": "windows", "name": "Tool"}, 201)
	d := enrolAs(t, admin, "windows")
	path := "/api/device/v1/app-files/" + f["id"].(string)
	admin.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": "install_app", "payload": obj{"source": "file", "id": f["id"]}}, 201, nil)
	req, _ := http.NewRequest("GET", d.base+path, nil)
	req.Header.Set("Authorization", "Bearer "+d.token)
	req.Header.Set("X-Request-Nonce", "n1")
	res, err := d.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	got, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !bytes.Equal(got, content) {
		t.Fatalf("%d with %d bytes: %.200s", res.StatusCode, len(got), got)
	}
	at, _ := strconv.ParseInt(res.Header.Get("X-Themis-Time"), 10, 64)
	sig, _ := base64.StdEncoding.DecodeString(res.Header.Get("X-Themis-Signature"))
	chain := a.Deps.CA.ServerChain()
	root, _ := x509.ParseCertificate(chain[1])
	if err := ca.VerifyResponse(chain, root, "GET", path, got, "n1", time.Unix(at, 0), time.Now(), sig); err != nil {
		t.Error(err)
	}
}

func enrolAs(t *testing.T, c *client, os string) *tablet {
	t.Helper()
	var ticket obj
	c.do("POST", "/api/v1/enrollments", obj{"os": os}, 201, &ticket)
	return enrolWith(t, c, ticket["token"], obj{"name": "PC", "os": os})
}

// Who may read the rules learns that something uses them, but not the names of children, devices
// and people outside their groups.
func TestUsageNamesOnlyWhatOneMaySee(t *testing.T) {
	_, admin, ids := household(t)
	child := ids("/children/")
	policy := createdID(admin, "/api/v1/policies", obj{"name": "Evenings", "kind": "child", "os": "android", "settings": obj{}, "items": []obj{}})
	admin.do("POST", "/api/v1/locks", obj{"kind": "child", "id": child}, 200, nil)
	admin.do("PUT", "/api/v1/children/"+child+"/policies", obj{"policyIds": []string{policy}}, 200, nil)
	editor, _ := signInAs(admin, "editor", permGroup(admin, "Editors", allow("policies.view", "policies.edit"), nil, nil))
	for _, c := range []*client{admin, editor} {
		_, uses := c.code("GET", "/api/v1/policies/"+policy+"/usage", nil)
		_, one := c.code("GET", "/api/v1/policies/"+policy, nil)
		sees := strings.Contains(uses, "Sam") && strings.Contains(one, "Sam")
		hidden := !strings.Contains(uses, "Sam") && !strings.Contains(one, "Sam") && strings.Contains(one, `"count":1`)
		if c == admin && !sees || c == editor && !hidden {
			t.Errorf("uses: %s\nitem: %s", uses, one)
		}
	}
}

// A device that was tampered with, or whose key was stolen, gets nowhere with what belongs to
// another device or child, can't write into the future and can't flood people with messages.
func TestDeviceStaysWithItsOwn(t *testing.T) {
	a, admin, ids := household(t)
	sam, tablet, kim := ids("/children/"), ids("/devices/"), newChild(admin, "Kim")
	d := enrolTablet(t, admin)
	d.assign(admin, kim)
	var cmd obj
	admin.do("POST", "/api/v1/devices/"+tablet+"/commands", obj{"kind": "sync", "payload": obj{}}, 201, &cmd)
	a.mustExec(t, `INSERT INTO file_transfer (id, device_id, direction, path, size, status, expires_at) VALUES ('01JWAITING0000000000000000', ?, 'upload', '/sdcard/x', 1, 'pending', '2099-01-01T00:00:00.000Z')`, tablet)
	const v = "/api/device/v1"
	at := time.Now().UTC().Format(time.RFC3339)
	for _, r := range []struct {
		method, path string
		body         any
	}{
		{"POST", "/commands/" + cmd["id"].(string) + "/result", obj{"ok": true}},
		{"GET", "/transfers/01JWAITING0000000000000000", nil},
		{"PUT", "/children/" + sam + "/credential", obj{"kind": "none"}},
		{"GET", "/children/" + sam + "/avatar", nil},
		{"POST", "/sign-in/check", obj{"childId": sam, "secret": "1234"}},
		{"PUT", "/temp-windows", obj{"id": "12345678", "childId": sam, "mode": "unlimited", "startsAt": at, "endsAt": time.Now().UTC().Add(time.Hour).Format(time.RFC3339)}},
		{"GET", "/terminals/none/input", nil},
		{"GET", "/app-files/none", nil},
	} {
		if code, got := d.code(r.method, v+r.path, r.body); code != 404 {
			t.Errorf("%s %s: %d %s", r.method, r.path, code, got)
		}
	}
	var res struct{ Accepted, Rejected int }
	d.do("POST", v+"/ledger", obj{"entries": []obj{{"seq": 1, "childId": sam, "kind": "earned", "seconds": 3600, "at": at}, {"seq": 2, "childId": kim, "kind": "earned", "seconds": 60, "at": "2099-01-01T00:00:00Z"}}}, 200, &res)
	if res.Accepted != 1 || res.Rejected != 1 {
		t.Errorf("ledger: %+v", res)
	}
	if n := count(t, a, `SELECT count(*) FROM time_ledger WHERE occurred_at > '2098'`); n != 0 {
		t.Error("time in the future was stored")
	}
	d.do("POST", v+"/events", obj{"events": []obj{{"type": "usage", "childId": sam, "package": "x", "seconds": 5}, {"type": "usage", "childId": kim, "package": "x", "seconds": 5, "day": "2099-01-01"}}}, 200, &res)
	if res.Accepted != 0 {
		t.Errorf("events: %+v", res)
	}
	d.do("PUT", v+"/now", obj{"childId": sam, "state": "limited"}, 204, nil)
	if n := count(t, a, `SELECT count(*) FROM device_now WHERE child_id = ?`, sam); n != 0 {
		t.Error("the device spoke for another child")
	}
	// Its own token opens nothing of the web app's API, and the other way round.
	if code, _ := d.code("GET", "/api/v1/devices", nil); code != 401 {
		t.Errorf("a device in the web app's API: %d", code)
	}
	if code, _ := asToken(admin).code("GET", v+"/bundle", nil); code != 401 {
		t.Errorf("a person's token in the device API: %d", code)
	}
	if code, _ := admin.code("GET", v+"/bundle", nil); code != 401 {
		t.Errorf("a person's session in the device API: %d", code)
	}

	in := newInbox(t, admin, "en")
	a.mustExec(t, `UPDATE notify_target SET events_json = '["time.overuse"]'`)
	a.notify.Client = http.DefaultClient
	flood := make([]obj, 500)
	for i := range flood {
		flood[i] = obj{"type": "overuse", "childId": kim, "seconds": 600}
	}
	d.do("POST", v+"/events", obj{"events": flood}, 200, nil)
	if n := len(in.take(a)); n == 0 || n > 40 {
		t.Errorf("%d messages", n)
	}
}

// A device says itself which app manages it. It must not thereby protect that app on other devices.
func TestDeviceCantProtectApps(t *testing.T) {
	_, c := startWithAdmin(t)
	const v, game = "/api/device/v1", "com.some.game"
	bad, good := enrolTablet(t, c, "packageName", game), enrolTablet(t, c, "packageName", "org.example.agent")
	for _, d := range []*tablet{bad, good} {
		d.do("PUT", v+"/apps", obj{"apps": []obj{{"package": game, "label": "Game", "launchable": true}, {"package": "org.example.agent", "label": "Agent", "launchable": false}}}, 200, nil)
	}
	for _, kind := range []string{"suspend_app", "uninstall_app", "backup_app"} {
		send := func(d *tablet, pkg string, want int) {
			t.Helper()
			if code, got := c.code("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": kind, "payload": obj{"package": pkg}}); code != want {
				t.Errorf("%s %s: %d %s", kind, pkg, code, got)
			}
		}
		send(good, game, 201)
		own := 409
		if kind == "backup_app" {
			own = 422
		}
		send(good, "org.example.agent", own)
	}
	var apps []obj
	c.do("GET", "/api/v1/devices/"+good.id+"/apps", nil, 200, &apps)
	for _, a := range apps {
		if (a["own"] == true) != (a["package"] == "org.example.agent") {
			t.Errorf("%v", a)
		}
	}
}

// An app that was let go of, such as on a stolen device that was set up again elsewhere, loses the
// connection it has open, and with it the commands for its successor.
func TestLetGoClosesConnection(t *testing.T) {
	_, c := startWithAdmin(t)
	pin := func(id string) string {
		var o struct{ PIN string }
		c.do("GET", "/api/v1/devices/"+id+"/pin", nil, 200, &o)
		return o.PIN
	}
	for name, end := range map[string]func(d *tablet){
		"set up again": func(d *tablet) { enrolWith(t, c, ticket(c, "deviceId", d.id), obj{"name": "Tablet"}) },
		"offboarded": func(d *tablet) {
			var cmd obj
			c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": "offboard", "payload": obj{}}, 201, &cmd)
			d.do("POST", "/api/device/v1/commands/"+cmd["id"].(string)+"/result", obj{"ok": true, "result": obj{}}, 204, nil)
		},
		"force deleted": func(d *tablet) { c.do("DELETE", "/api/v1/devices/"+d.id+"?pin="+pin(d.id), nil, 200, nil) },
	} {
		d := enrolTablet(t, c)
		ws := dialWS(t, d.client, "/api/device/v1/ws")
		end(d)
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		var err error
		for err == nil {
			_, _, err = ws.Read(ctx)
		}
		cancel()
		if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
			t.Errorf("%s: the old connection stayed: %v", name, err)
		}
	}
}

// What a device says over its connection passes the same checks as any request, or isn't heard.
func TestConnectionTakesNoStatus(t *testing.T) {
	a, c := startWithAdmin(t)
	d := enrolTablet(t, c)
	ws := dialWS(t, d.client, "/api/device/v1/ws")
	others := make([]obj, 5000)
	for i := range others {
		others[i] = obj{"package": strings.Repeat("x", 100), "off": false}
	}
	_ = wsjson.Write(t.Context(), ws, obj{"type": "status", "data": obj{"controlTier": "device_owner", "packageName": strings.Repeat("y", 10000), "otherAgents": others}})
	_ = ws.Ping(ws.CloseRead(t.Context())) // it has been read by then
	if n := count(t, a, `SELECT length(package_name) + length(other_agents_json) FROM device WHERE id = ?`, d.id); n > 1000 {
		t.Errorf("%d bytes were stored", n)
	}
}

// Who may only read a child's reports doesn't learn the names of devices, policies and the
// family's Bluetooth devices from them.
func TestReportNamesOnlyWhatOneMaySee(t *testing.T) {
	_, admin := startWithAdmin(t)
	child := newChild(admin, "Sam")
	d := enrolWith(t, admin, ticket(admin), obj{"name": "SecretTablet"})
	d.assign(admin, child)
	car := createdID(admin, "/api/v1/policies", obj{"name": "SecretPolicy", "kind": "child", "os": "android", "settings": obj{}, "items": []obj{},
		"triggers": obj{"op": "any", "items": []obj{{"kind": "bluetooth_connected", "name": "SecretCar"}}}})
	admin.do("POST", "/api/v1/locks", obj{"kind": "child", "id": child}, 200, nil)
	admin.do("PUT", "/api/v1/children/"+child+"/policies", obj{"policyIds": []string{car}}, 200, nil)
	now := time.Now().UTC()
	d.do("PUT", "/api/device/v1/now", obj{"childId": child, "state": "unlimited", "activePolicies": []string{car}}, 204, nil)
	d.do("POST", "/api/device/v1/events", obj{"events": []obj{{"type": "app_time", "childId": child, "package": "x", "seconds": 5, "at": now.Add(-10 * time.Second).Format(time.RFC3339)}}}, 200, nil)
	reader, _ := signInAs(admin, "reader", permGroup(admin, "Readers", allow("reports.view"), []string{child}, nil))
	path := "/api/v1/reports/app-times?childId=" + child + "&from=" + now.AddDate(0, 0, -1).Format(time.DateOnly) + "&to=" + now.Format(time.DateOnly)
	for _, c := range []*client{admin, reader} {
		_, got := c.code("GET", path, nil)
		for _, name := range []string{"SecretTablet", "SecretPolicy", "SecretCar"} {
			if strings.Contains(got, name) != (c == admin) {
				t.Errorf("%s, admin %v: %s", name, c == admin, got)
			}
		}
	}
}

// What a device goes on sending while its backup is being checked doesn't end up in the library.
func TestBackupStaysAsChecked(t *testing.T) {
	_, c := startWithAdmin(t)
	small, err := os.ReadFile("testdata/small.apk")
	if err != nil {
		t.Fatal(err)
	}
	const v = "/api/device/v1"
	pkg := putSoftware(t, c, "small.apk", small, nil, 201)["packageName"].(string)
	d := enrolTablet(t, c)
	d.do("PUT", v+"/apps", obj{"apps": []obj{{"package": pkg, "label": "Small", "launchable": true}}}, 200, nil)
	for i := range 60 {
		file, other := zipped(t, small, bytes.Repeat([]byte{byte(i)}, 9<<10)), zipped(t, small, bytes.Repeat([]byte("x"), 9<<10))
		var cmd obj
		c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": "backup_app", "payload": obj{"package": pkg}}, 201, &cmd)
		id := cmd["id"].(string)
		d.raw("PUT", v+"/app-backups/"+id+"?offset=0&total="+strconv.Itoa(len(file)), "application/octet-stream", file, 200)
		var stop atomic.Bool
		var wg sync.WaitGroup
		wg.Go(func() {
			for !stop.Load() {
				req, _ := http.NewRequest("PUT", d.base+v+"/app-backups/"+id+"?offset=0&total="+strconv.Itoa(len(other)), bytes.NewReader(other))
				req.Header.Set("Content-Type", "application/octet-stream")
				req.Header.Set("Authorization", "Bearer "+d.token)
				if res, err := d.http.Do(req); err == nil {
					_ = res.Body.Close()
				}
			}
		})
		sum := sha256.Sum256(file)
		d.do("POST", v+"/commands/"+id+"/result", obj{"ok": true, "result": obj{"sha256": hex.EncodeToString(sum[:])}}, 204, nil)
		stop.Store(true)
		wg.Wait()
	}
	var files []obj
	c.do("GET", "/api/v1/app-files", nil, 200, &files)
	for _, f := range files {
		c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": "install_app", "payload": obj{"source": "file", "id": f["id"]}}, 201, nil)
		sum := sha256.Sum256(d.raw("GET", v+"/app-files/"+f["id"].(string), "", nil, 200))
		if hex.EncodeToString(sum[:]) != f["sha256"] {
			t.Errorf("%v isn't what was checked", f["fileName"])
		}
	}
}
