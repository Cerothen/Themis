package app

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"

	"github.com/Cerothen/themis/server/internal/api"
	v1 "github.com/Cerothen/themis/server/internal/api/v1"
	"github.com/Cerothen/themis/server/internal/policyspec"
)

// sample makes the smallest body a schema accepts, so that a request gets past validation and
// reaches the permission check.
func sample(api *huma.OpenAPI, s *huma.Schema, name string, depth int, all ...bool) any {
	if s.Ref != "" {
		s = api.Components.Schemas.SchemaFromRef(s.Ref)
	}
	if len(s.Enum) > 0 {
		return s.Enum[0]
	}
	switch s.Type {
	case "object":
		out := obj{}
		for _, r := range s.Required {
			if depth < 6 {
				out[r] = sample(api, s.Properties[r], r, depth+1, all...)
			}
		}
		if len(all) > 0 && depth < 4 {
			for k, v := range s.Properties {
				if _, ok := out[k]; !ok && k != "$schema" && !v.ReadOnly {
					out[k] = sample(api, v, k, depth+1, all...)
				}
			}
		}
		return out
	case "array":
		out := []any{}
		if s.MinItems != nil {
			for range *s.MinItems {
				out = append(out, sample(api, s.Items, name, depth+1, all...))
			}
		} else if len(all) > 0 && depth < 4 {
			out = append(out, sample(api, s.Items, name, depth+1, all...))
		}
		return out
	case "integer", "number":
		if s.Minimum != nil {
			return *s.Minimum
		}
		return 0
	case "boolean":
		return false
	case "string":
		switch {
		case s.Format == "date-time":
			return "2026-12-21T10:00:00Z"
		case s.Format == "date":
			return "2026-12-21"
		case s.Format == "uri":
			return "https://example.org"
		case s.Pattern != "" && regexp.MustCompile(s.Pattern).MatchString("#112233"):
			return "#112233"
		case s.Pattern != "" && regexp.MustCompile(s.Pattern).MatchString("12:00"):
			return "12:00"
		}
		n := 1
		if s.MinLength != nil {
			n = max(n, *s.MinLength)
		}
		return strings.Repeat("7", n)
	}
	return obj{}
}

type route struct {
	id, method, path string
	body             []byte
	full             []byte // with the optional fields too
	kind             string
}

// routes lists every documented route of the web API with a body it accepts.
func routes(t *testing.T) []route { return routesOf(t, "/api/v1/") }

func routesOf(t *testing.T, prefix string) []route {
	spec, err := policyspec.Load()
	if err != nil {
		t.Fatal(err)
	}
	api := api.New(chi.NewRouter(), &v1.Deps{Spec: spec}).OpenAPI()
	var out []route
	for path, item := range api.Paths {
		if !strings.HasPrefix(path, prefix) {
			continue
		}
		for method, op := range map[string]*huma.Operation{"GET": item.Get, "POST": item.Post, "PUT": item.Put, "PATCH": item.Patch, "DELETE": item.Delete} {
			if op == nil {
				continue
			}
			r := route{id: op.OperationID, method: method, path: path, kind: "application/json"}
			if op.RequestBody != nil {
				if m := op.RequestBody.Content["application/json"]; m != nil && m.Schema != nil {
					r.body, _ = json.Marshal(sample(api, m.Schema, "", 0))
					r.full, _ = json.Marshal(sample(api, m.Schema, "", 0, true))
				} else {
					for r.kind = range op.RequestBody.Content {
					}
					r.body = []byte("x")
					if r.kind == "multipart/form-data" {
						r.body, r.kind = form()
					}
				}
			}
			if b, ok := bodies[r.id]; ok {
				r.body = []byte(b)
			}
			r.path = strings.Replace(r.path, "{decision}", "approve", 1)
			var query []string
			for _, p := range op.Parameters {
				if p.In == "query" && p.Required {
					v, _ := json.Marshal(sample(api, p.Schema, p.Name, 0))
					query = append(query, p.Name+"="+strings.Trim(string(v), `"`))
				}
			}
			if len(query) > 0 {
				r.path += "?" + strings.Join(query, "&")
			}
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(x, y route) int { return strings.Compare(x.path+x.method, y.path+y.method) })
	return out
}

var param = regexp.MustCompile(`\{[^}]+\}`)

func (c *client) try(r route, ids func(string) string) (int, string) {
	c.t.Helper()
	path := param.ReplaceAllStringFunc(r.path, func(string) string { return ids(r.path) })
	req, err := http.NewRequest(r.method, c.base+path, bytes.NewReader(r.body))
	if err != nil {
		c.t.Fatal(err)
	}
	if r.body != nil {
		req.Header.Set("Content-Type", r.kind)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 500))
	return res.StatusCode, string(b)
}

// form is a file upload with every field any upload route asks for.
func form() ([]byte, string) {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for k, v := range map[string]string{"os": "android", "path": "/sdcard/x.txt", "version": "d26.12.210000", "name": "x"} {
		_ = w.WriteField(k, v)
	}
	f, _ := w.CreateFormFile("file", "x.txt")
	_, _ = f.Write([]byte("x"))
	w.Close()
	return b.Bytes(), w.FormDataContentType()
}

// Bodies that a schema alone can't tell.
var bodies = map[string]string{
	"send-device-command":  `{"kind": "sync", "payload": {}}`,
	"acquire-lock":         `{"kind": "child", "id": "x"}`,
	"create-notify-target": `{"name": "x", "service": "ntfy", "enabled": true, "minUrgency": "low", "config": {}, "events": []}`,
}

// household is a server with one child and one device that has a screenshot and a file waiting,
// and the ids that go into each route.
func household(t *testing.T) (*App, *client, func(string) string) {
	t.Helper()
	a, admin := startWithAdmin(t)
	child, device := newChild(admin, "Sam"), enrolTablet(t, admin).id
	const shot, transfer = "01JSCREENSHOT0000000000000", "01JTRANSFER000000000000000"
	exec := func(q string, args ...any) {
		if _, err := a.DB.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO screenshot (id, device_id, taken_at, content_type, size) VALUES (?, ?, '2026-12-21T10:00:00.000Z', 'image/jpeg', 1)`, shot, device)
	exec(`INSERT INTO file_transfer (id, device_id, direction, path, status, expires_at) VALUES (?, ?, 'download', '/sdcard/x', 'done', '2099-01-01T00:00:00.000Z')`, transfer, device)
	writeFile(t, filepath.Join(a.Cfg.DataDir, "media", "screenshots", shot))
	writeFile(t, filepath.Join(a.Cfg.DataDir, "media", "transfers", transfer))
	return a, admin, func(path string) string {
		for part, id := range map[string]string{"/children/": child, "/devices/": device, "/screenshots/": shot, "/transfers/": transfer} {
			if strings.Contains(path, part) {
				return id
			}
		}
		return "01JAAAAAAAAAAAAAAAAAAAAAAA"
	}
}

func writeFile(t *testing.T, path string) {
	t.Helper()
	_ = os.MkdirAll(filepath.Dir(path), 0o750)
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Routes that must answer without a sign-in.
var public = []string{
	"first-run", "get-auth-config", "get-branding", "get-branding-background", "get-branding-logo", "get-branding-wordmark", "login",
	"login-passkey", "login-passkey-start", "login-second-step",
	"oidc-callback", "oidc-start",
}

// Routes that any signed-in person has, whatever their groups allow: their own account, and
// lists that hold nothing they may not see.
var personal = []string{
	// Their account.
	"create-my-token", "get-me", "get-my-second-step", "list-my-sessions", "list-my-tokens", "revoke-my-token", "sign-out-session", "update-me",
	"create-notify-target", "delete-notify-target", "list-notify-targets", "test-notify-target", "update-notify-target",
	// Names, texts and public keys that the pages need.
	"download-ca", "get-app-icon", "get-capabilities", "get-map-config", "get-notify-services", "get-push-key",
	"get-settings-registry", "list-permissions", "list-templates",
	// Edit locks: only the person's own, and only on kinds they may edit.
	"get-lock", "list-locks", "release-lock", "release-lock-beacon",
}

// Every route is checked, so a new one that forgets its permission check fails here.
func TestEveryRouteChecksWhoAsks(t *testing.T) {
	_, admin, ids := household(t)
	admin.do("POST", "/api/v1/users/builtin", obj{"username": "guest", "name": "Guest", "email": "", "password": "correct horse", "isAdmin": false, "groups": []string{}}, 201, nil)
	newClient := func() *client {
		jar, _ := cookiejar.New(nil)
		return &client{t: t, base: admin.base, http: &http.Client{Transport: admin.http.Transport, Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	}
	nobody, guest := newClient(), newClient()
	guest.do("POST", "/api/v1/auth/login", obj{"username": "guest", "password": "correct horse"}, 200, nil)
	ends := []string{"logout"}
	var open, allowed []string
	for _, r := range routes(t) {
		if slices.Contains(ends, r.id) {
			continue
		}
		code, body := nobody.try(r, ids)
		if code >= 500 {
			t.Errorf("nobody: %s %s (%s): %d %s", r.method, r.path, r.id, code, body)
		}
		if code != 401 && code != 403 {
			open = append(open, r.id)
		}
		if slices.Contains(public, r.id) {
			continue
		}
		code, body = guest.try(r, ids)
		switch {
		case code >= 500:
			t.Errorf("guest: %s %s (%s): %d %s", r.method, r.path, r.id, code, body)
		case code != 403:
			allowed = append(allowed, r.id)
		}
	}
	slices.Sort(allowed)
	slices.Sort(personal)
	open = append(open, "login", "login-passkey", "login-second-step") // refused with 401 for their own reason
	slices.Sort(open)
	if !slices.Equal(open, public) {
		t.Errorf("routes open without a sign-in:\n%s", strings.Join(open, "\n"))
	}
	if !slices.Equal(allowed, personal) {
		t.Errorf("routes open to everyone signed in:\n%s", strings.Join(allowed, "\n"))
	}
}

// Whatever an administrator sends, the server answers with a reason and never with "unexpected
// error": every route with the smallest valid body, for items that exist and items that don't.
func TestNoRouteBreaks(t *testing.T) {
	_, admin, ids := household(t)
	for _, r := range routes(t) {
		if r.id == "search-address" || r.id == "logout" || r.id == "force-delete-device" || r.id == "delete-children" || r.id == "delete-child-data" {
			continue // the first asks the internet; the others end the session, the device or the child
		}
		for _, id := range []func(string) string{ids, func(string) string { return "no-such-thing" }} {
			if code, body := admin.try(r, id); code == 500 {
				t.Errorf("%s %s (%s): %d %s\nsent: %.300s", r.method, r.path, r.id, code, body, r.body)
			}
		}
	}
}

// odd are values that break careless code: quotes for SQL and shells, control characters, text
// that looks like a path, numbers at the edge.
var odd = []any{
	"' OR 1=1 --", "\x00\u202e\u2028", "../../../../etc/passwd", "$(reboot)`reboot`", "<script>alert(1)</script>", "%s%n{{7*7}}", strings.Repeat("ü", 70),
	"9999-12-31T23:59:59Z", "0001-01-01", "", nil, true, -1, 1 << 53, 1e300, []any{}, []any{nil}, obj{}, obj{"__proto__": obj{}},
}

// mutate calls try with a body for each value in it, changed to each odd one.
func mutate(root any, at func(any) any, try func(body any)) {
	switch v := at(root).(type) {
	case map[string]any:
		for k, old := range v {
			mutate(root, func(r any) any { return at(r).(map[string]any)[k] }, try)
			for _, o := range odd {
				v[k] = o
				try(root)
			}
			v[k] = old
		}
	case []any:
		for i, old := range v {
			mutate(root, func(r any) any { return at(r).([]any)[i] }, try)
			for _, o := range odd {
				v[i] = o
				try(root)
			}
			v[i] = old
		}
	}
}

// Nothing that somebody types, or sends past the web app, makes the server fail: not in a body,
// not in a path.
func TestOddInputBreaksNothing(t *testing.T) {
	_, admin, ids := household(t)
	skip := []string{"search-address", "logout", "force-delete-device", "delete-children", "delete-child-data", "login", "login-second-step", "first-run",
		"device-terminal-input", "run-backup", "install-update", "check-updates", "test-oidc-settings"}
	d := enrolTablet(t, admin)
	d.assign(admin, ids("/children/"))
	n := 0
	for _, r := range append(routes(t), routesOf(t, "/api/device/v1/")...) {
		who := admin
		if strings.HasPrefix(r.path, "/api/device/") {
			who = d.client
		}
		if slices.Contains(skip, r.id) || strings.HasPrefix(r.id, "delete-") || strings.HasPrefix(r.id, "bulk-delete-") {
			continue
		}
		check := func(r route, id func(string) string) {
			n++
			if code, body := who.try(r, id); code >= 500 && code != 503 {
				t.Errorf("%s %s (%s): %d %s\nsent: %.300s", r.method, r.path, r.id, code, body, r.body)
			}
		}
		if strings.Contains(r.path, "{") {
			for _, o := range odd[:7] {
				check(r, func(string) string { return url.PathEscape(o.(string)) })
			}
		}
		if r.kind != "application/json" {
			continue
		}
		for _, start := range [][]byte{r.body, r.full} {
			var body any
			if json.Unmarshal(start, &body) != nil {
				continue
			}
			mutate(body, func(x any) any { return x }, func(b any) {
				r.body, _ = json.Marshal(b)
				check(r, ids)
			})
		}
	}
	t.Logf("%d requests", n)
}
