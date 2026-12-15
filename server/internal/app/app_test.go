package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/Cerothen/themis/server/internal/config"
)

func newTestApp(t *testing.T, mutate func(*config.Config)) (*httptest.Server, *App) {
	t.Helper()
	cfg := config.Defaults()
	cfg.DataDir = t.TempDir()
	if mutate != nil {
		mutate(&cfg)
	}
	a, err := Open(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(a.Handler)
	t.Cleanup(func() { srv.Close(); a.Close() })
	return srv, a
}

func client(t *testing.T) *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func do(t *testing.T, c *http.Client, method, url string, body any, hdr map[string]string) (int, map[string]any) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, url, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func TestSetupLoginAndRoles(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	c := client(t)

	if code, body := do(t, c, "GET", srv.URL+"/api/v1/system/setup", nil, nil); code != 200 || body["needsSetup"] != true {
		t.Fatalf("setup status: %d %v", code, body)
	}
	if code, _ := do(t, c, "GET", srv.URL+"/api/v1/me", nil, nil); code != 401 {
		t.Fatalf("me before login: %d", code)
	}
	if code, body := do(t, c, "POST", srv.URL+"/api/v1/system/setup",
		map[string]any{"username": "Parent", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatalf("setup: %d %v", code, body)
	}
	if code, body := do(t, c, "GET", srv.URL+"/api/v1/me", nil, nil); code != 200 || body["role"] != "admin" {
		t.Fatalf("me after setup: %d %v", code, body)
	}
	if code, _ := do(t, c, "POST", srv.URL+"/api/v1/system/setup",
		map[string]any{"username": "x", "password": "correct horse battery"}, nil); code != 409 {
		t.Fatalf("second setup should conflict: %d", code)
	}

	// Admin creates a viewer; viewer can't list guardians.
	if code, body := do(t, c, "POST", srv.URL+"/api/v1/guardians",
		map[string]any{"username": "gran", "password": "another long one", "role": "viewer"}, nil); code != 201 {
		t.Fatalf("create guardian: %d %v", code, body)
	}
	v := client(t)
	if code, _ := do(t, v, "POST", srv.URL+"/api/v1/auth/login", map[string]any{"username": "gran", "password": "wrong password!"}, nil); code != 401 {
		t.Fatalf("bad password: %d", code)
	}
	if code, body := do(t, v, "POST", srv.URL+"/api/v1/auth/login", map[string]any{"username": "GRAN", "password": "another long one"}, nil); code != 200 || body["role"] != "viewer" {
		t.Fatalf("login: %d %v", code, body)
	}
	if code, _ := do(t, v, "GET", srv.URL+"/api/v1/guardians", nil, nil); code != 403 {
		t.Fatalf("viewer listing guardians: %d", code)
	}
	if code, body := do(t, c, "GET", srv.URL+"/api/v1/guardians", nil, nil); code != 200 || len(body["items"].([]any)) != 2 {
		t.Fatalf("admin list: %d %v", code, body)
	}
	if code, _ := do(t, v, "POST", srv.URL+"/api/v1/auth/logout", nil, nil); code != 204 {
		t.Fatalf("logout: %d", code)
	}
	if code, _ := do(t, v, "GET", srv.URL+"/api/v1/me", nil, nil); code != 401 {
		t.Fatalf("me after logout: %d", code)
	}

	// Cross-site writes are refused.
	if code, _ := do(t, c, "POST", srv.URL+"/api/v1/guardians",
		map[string]any{"username": "evil", "password": "another long one", "role": "admin"},
		map[string]string{"Sec-Fetch-Site": "cross-site"}); code != 403 {
		t.Fatalf("cross-site POST: %d", code)
	}
}

func TestForwardAuth(t *testing.T) {
	srv, _ := newTestApp(t, func(c *config.Config) {
		c.Auth.ForwardAuth.Enabled = true
		c.TrustedProxies = []string{"127.0.0.1"}
		c.Auth.Roles = map[string][]string{"approver": {"parents"}, "admin": {"admins"}}
	})
	c := client(t)
	h := map[string]string{"Remote-User": "sam", "Remote-Groups": "family,parents", "Remote-Email": "sam@example.com"}
	if code, body := do(t, c, "GET", srv.URL+"/api/v1/me", nil, h); code != 200 || body["role"] != "approver" || body["provider"] != "forward" {
		t.Fatalf("forward auth: %d %v", code, body)
	}
	h["Remote-Groups"] = "kids"
	if code, body := do(t, c, "GET", srv.URL+"/api/v1/me", nil, map[string]string{"Remote-User": "newkid", "Remote-Groups": "kids"}); code != 200 || body["role"] != "none" {
		t.Fatalf("unmapped user: %d %v", code, body)
	}
}

func TestForwardAuthUntrustedPeerIgnored(t *testing.T) {
	srv, _ := newTestApp(t, func(c *config.Config) {
		c.Auth.ForwardAuth.Enabled = true
		c.TrustedProxies = []string{"10.9.9.9"}
		c.Auth.Roles = map[string][]string{"admin": {"admins"}}
	})
	if code, _ := do(t, client(t), "GET", srv.URL+"/api/v1/me", nil, map[string]string{"Remote-User": "x", "Remote-Groups": "admins"}); code != 401 {
		t.Fatalf("headers from untrusted peer must be ignored: %d", code)
	}
}

func TestPublicEndpointsAndSPA(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	c := client(t)
	if code, body := do(t, c, "GET", srv.URL+"/api/v1/system/capabilities", nil, nil); code != 200 || len(body["features"].([]any)) == 0 {
		t.Fatalf("capabilities: %d", code)
	}
	if code, body := do(t, c, "GET", srv.URL+"/api/v1/system/version", nil, nil); code != 200 || !strings.HasPrefix(body["server"].(string), "s") {
		t.Fatalf("version: %d %v", code, body)
	}
	res, err := c.Get(srv.URL + "/children/abc")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(string(b), "<html") {
		t.Fatalf("SPA fallback: %d", res.StatusCode)
	}
	if res, _ := c.Get(srv.URL + "/api/openapi.yaml"); res.StatusCode != 200 {
		t.Fatalf("openapi: %d", res.StatusCode)
	}
}

// TestOpenAPIUpToDate keeps the committed spec in sync with the code.
func TestOpenAPIUpToDate(t *testing.T) {
	want, err := os.ReadFile("../../openapi/openapi.yaml")
	if err != nil {
		t.Skip("no committed spec")
	}
	got, err := exec.Command("go", "run", "../../cmd/themis", "openapi").Output()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(want, got) {
		t.Fatal("server/openapi/openapi.yaml is stale: run `go run ./cmd/themis openapi > openapi/openapi.yaml`")
	}
}
