package app

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"os"
	"slices"
	"strings"
	"testing"
)

const accessFile = "../../../web/src/api/access.json"

// The web app asks only for what the person may read, because refused requests look like an attack
// to whatever guards the server (fail2ban). It knows from access.json, which this test makes from
// what the server really does: UPDATE_ACCESS=1 go test ./internal/app -run TestAccessFile
func TestAccessFile(t *testing.T) {
	a, admin, ids := household(t)
	as := func(perms ...string) *client {
		name := "u" + strings.ReplaceAll(strings.Join(perms, "-"), ".", "-")
		rules := []obj{}
		for _, p := range perms {
			rules = append(rules, obj{"permission": p, "effect": "allow"})
		}
		group := createdID(admin, "/api/v1/groups", obj{"name": name, "idpClaim": "", "rules": rules, "children": []obj{}, "devices": []obj{}})
		admin.do("POST", "/api/v1/users/builtin", obj{"username": name, "name": name, "email": "", "password": "correct horse", "isAdmin": false, "groups": []string{group}}, 201, nil)
		jar, _ := cookiejar.New(nil)
		c := &client{t: t, base: admin.base, http: &http.Client{Transport: admin.http.Transport, Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
		c.do("POST", "/api/v1/auth/login", obj{"username": name, "password": "correct horse"}, 200, nil)
		return c
	}
	refused := func(c *client, r route) bool { code, _ := c.try(r, ids); return code == http.StatusForbidden }
	nothing := as()
	var reads []route
	need := map[string][]string{}
	for _, r := range routes(t) {
		if r.method == http.MethodGet && !slices.Contains(public, r.id) && refused(nothing, r) {
			reads = append(reads, r)
			need[path(r)] = []string{}
		}
	}
	for _, p := range a.Deps.Spec.Permissions {
		c := as(p.ID)
		for _, r := range reads {
			if !refused(c, r) {
				need[path(r)] = append(need[path(r)], p.ID)
			}
		}
	}
	for k, l := range need {
		if len(l) == 0 {
			need[k] = []string{"admin"}
		}
		slices.Sort(l)
	}
	want, _ := json.MarshalIndent(need, "", "  ")
	want = append(want, '\n')
	if os.Getenv("UPDATE_ACCESS") != "" {
		if err := os.WriteFile(accessFile, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := os.ReadFile(accessFile); string(got) != string(want) {
		t.Errorf("%s is out of date; make it again with UPDATE_ACCESS=1. Want:\n%s", accessFile, want)
	}
}

// path is a route's address below /api/v1, as the web app asks for it.
func path(r route) string {
	p, _, _ := strings.Cut(strings.TrimPrefix(r.path, "/api/v1"), "?")
	return param.ReplaceAllString(p, "{}")
}
