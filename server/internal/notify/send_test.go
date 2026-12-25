package notify

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Cerothen/themis/server/internal/policyspec"
	"github.com/Cerothen/themis/server/internal/push"
	"github.com/Cerothen/themis/server/internal/seal"
	"github.com/Cerothen/themis/server/internal/store"
)

type sink struct {
	*httptest.Server
	mu     sync.Mutex
	got    []string
	header http.Header
	status int
}

func newSink(t *testing.T, tls bool) *sink {
	s := &sink{status: 201}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.got, s.header = append(s.got, r.URL.Path+" "+string(b)), r.Header
		w.WriteHeader(s.status)
	})
	if tls {
		s.Server = httptest.NewTLSServer(h)
	} else {
		s.Server = httptest.NewServer(h)
	}
	t.Cleanup(s.Close)
	return s
}

func (s *sink) take() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.got
	s.got = nil
	slices.Sort(out)
	return out
}

func setup(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	sp, err := policyspec.Load()
	if err != nil {
		t.Fatal(err)
	}
	sl, err := seal.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	p, err := push.New(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	return &Service{DB: db, Spec: sp, Sealer: sl, Push: p, Client: http.DefaultClient, AllowPrivate: true}
}

func (s *Service) exec(t *testing.T, q string, args ...any) {
	t.Helper()
	if _, err := s.DB.Exec(q, args...); err != nil {
		t.Fatal(err)
	}
}

func (s *Service) add(t *testing.T, id string, owner any, service string, c Config, urgency, quietStart, quietEnd, lang string, events ...string) {
	t.Helper()
	b, _ := json.Marshal(events)
	s.exec(t, `INSERT INTO notify_target (id, name, owner_user_id, service, config_sealed, events_json, min_urgency, quiet_start, quiet_end, language) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, id, owner, service, s.Seal(c), string(b), urgency, quietStart, quietEnd, lang)
}

func (s *Service) status(t *testing.T, id string) (ok bool, lastErr string) {
	t.Helper()
	if err := s.DB.QueryRow(`SELECT last_ok_at IS NOT NULL, last_error FROM notify_target WHERE id = ?`, id).Scan(&ok, &lastErr); err != nil {
		t.Fatal(err)
	}
	return ok, lastErr
}

// Who hears about what, in which language, and when.
func TestWhoHears(t *testing.T) {
	s, hook := setup(t), newSink(t, false)
	s.Now = func() time.Time { return time.Date(2026, 1, 5, 23, 0, 0, 0, time.UTC) }
	s.exec(t, `INSERT INTO user (id, name, is_admin, language) VALUES ('admin', 'A', 1, 'de'), ('mum', 'M', 0, 'fr'), ('aunt', 'T', 0, ''), ('gone', 'G', 1, '')`)
	s.exec(t, `UPDATE user SET disabled = 1 WHERE id = 'gone'`)
	s.exec(t, `INSERT INTO child (id, name) VALUES ('sam', 'Sam'), ('kim', 'Kim')`)
	s.exec(t, `INSERT INTO perm_group (id, name) VALUES ('g1', 'one'), ('g2', 'two')`)
	s.exec(t, `INSERT INTO group_child (group_id, child_id) VALUES ('g1', 'sam'), ('g2', 'kim')`)
	s.exec(t, `INSERT INTO user_group (user_id, group_id, position) VALUES ('mum', 'g1', 0), ('aunt', 'g2', 0)`)
	url := func(id string) Config { return Config{"url": hook.URL + "/" + id} }
	ev := []string{"time.requested", "call.emergency"}
	s.add(t, "admin", "admin", "http", url("admin"), "low", "", "", "", ev...)
	s.add(t, "mum", "mum", "http", url("mum"), "low", "", "", "", ev...)
	s.add(t, "aunt", "aunt", "http", url("aunt"), "low", "", "", "", ev...)
	s.add(t, "gone", "gone", "http", url("gone"), "low", "", "", "", ev...)
	s.add(t, "house", nil, "http", url("house"), "low", "", "", "it", ev...)
	s.add(t, "quiet", nil, "http", url("quiet"), "low", "22:00", "07:00", "", ev...)
	s.add(t, "high", nil, "http", url("high"), "high", "", "", "", ev...)
	s.add(t, "other", nil, "http", url("other"), "low", "", "", "", "chore.ticked")

	names := func(got []string) string {
		var out []string
		for _, g := range got {
			n, _, _ := strings.Cut(g[1:], " ")
			out = append(out, n)
		}
		return strings.Join(out, ",")
	}
	s.Notify(Message{Event: "time.requested", ChildID: "sam", Args: Args{"child": "Sam", "time": Count{5, "minutes"}, "reason": ""}})
	s.Wait()
	got := hook.take()
	if n := names(got); n != "admin,house,mum" {
		t.Fatalf("normal event went to %s", n)
	}
	for i, want := range []string{"Sam bittet um mehr Zeit", "Sam chiede più tempo", "Sam demande plus de temps"} {
		if !strings.Contains(got[i], want) {
			t.Errorf("want %q in %s", want, got[i])
		}
	}
	// An emergency call passes quiet hours and any minimum urgency.
	s.Notify(Message{Event: "call.emergency", ChildID: "sam", Args: Args{"child": "Sam", "number": "911"}})
	s.Wait()
	if n := names(hook.take()); n != "admin,high,house,mum,quiet" {
		t.Fatalf("emergency went to %s", n)
	}
	// News of a device goes to the groups that it is linked to, also from an account on it.
	s.exec(t, `INSERT INTO device (id, name, os, public_key, parent_id, user_key) VALUES ('tab', 'T', 'android', x'', NULL, ''), ('tab2', 'T 2', 'android', x'', 'tab', '10')`)
	s.exec(t, `INSERT INTO group_device (group_id, device_id) VALUES ('g2', 'tab')`)
	s.Notify(Message{Event: "time.requested", DeviceID: "tab2", Args: Args{"child": "Sam", "time": Count{5, "minutes"}, "reason": ""}})
	s.Wait()
	if n := names(hook.take()); n != "admin,aunt,house" {
		t.Fatalf("news of a device went to %s", n)
	}
	if ok, e := s.status(t, "mum"); !ok || e != "" {
		t.Errorf("mum: %v %q", ok, e)
	}
	hook.status = 500
	s.Notify(Message{Event: "chore.ticked", Args: Args{"child": "Sam", "chore": "Dishes"}})
	s.Wait()
	if _, e := s.status(t, "other"); !strings.Contains(e, "500") {
		t.Errorf("failure not recorded: %q", e)
	}
}

func browserKeys(t *testing.T) (p256dh, auth string) {
	t.Helper()
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	a := make([]byte, 16)
	_, _ = rand.Read(a)
	return base64.RawURLEncoding.EncodeToString(k.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(a)
}

func TestBrowser(t *testing.T) {
	s, svc := setup(t), newSink(t, true)
	s.Client = svc.Client()
	key, auth := browserKeys(t)
	c := Config{"browser": "Chrome", "endpoint": svc.URL + "/push/abc", "p256dh": key, "auth": auth}
	if err := s.Validate(Browser, c); err != nil {
		t.Fatal(err)
	}
	// A browser follows events, urgency and quiet hours like any other target.
	s.add(t, "b", nil, Browser, c, "normal", "", "", "fr", "chore.ticked")
	s.Notify(Message{Event: "time.requested"})
	s.Notify(Message{Event: "chore.ticked", Urgency: "low"})
	s.Wait()
	if got := svc.take(); len(got) != 0 {
		t.Fatalf("sent %d messages it did not ask for", len(got))
	}
	s.Notify(Message{Event: "chore.ticked", Args: Args{"child": "Sam", "chore": "Vaisselle"}})
	s.Wait()
	got := svc.take()
	if len(got) != 1 || strings.Contains(got[0], "Vaisselle") {
		t.Fatalf("want one encrypted message, got %q", got)
	}
	if h := svc.header; h.Get("Content-Encoding") != "aes128gcm" || !strings.HasPrefix(h.Get("Authorization"), "vapid ") || h.Get("TTL") == "" {
		t.Errorf("headers: %v", h)
	}
	if ok, e := s.status(t, "b"); !ok || e != "" {
		t.Errorf("status: %v %q", ok, e)
	}
	svc.status = http.StatusGone
	s.Notify(Message{Event: "chore.ticked"})
	s.Wait()
	if _, e := s.status(t, "b"); e != "browser_gone" {
		t.Errorf("gone browser: %q", e)
	}
	svc.status = http.StatusBadRequest
	if err := s.Deliver(t.Context(), Browser, c, Rendered{}); err == nil || !strings.Contains(err.Error(), "400") {
		t.Errorf("rejected: %v", err)
	}
	if err := s.Deliver(t.Context(), Browser, Config{"endpoint": "http://x"}, Rendered{}); err != ErrBrowserEndpoint {
		t.Errorf("plain http: %v", err)
	}
	s.Push = nil
	if err := s.Deliver(t.Context(), Browser, c, Rendered{}); err == nil {
		t.Error("no push service")
	}
}

func TestValidateAndScrub(t *testing.T) {
	s := setup(t)
	for name, c := range map[string]struct {
		service string
		c       Config
	}{
		"unknown service": {"nope", nil},
		"missing field":   {"http", Config{}},
		"unknown field":   {"http", Config{"url": "https://x", "nope": "1"}},
	} {
		if s.Validate(c.service, c.c) == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if m := scrub("bad token abcdefgh", Config{"token": "abcdefgh"}); strings.Contains(m, "abcdefgh") {
		t.Error("secret kept:", m)
	}
	if m := scrub(strings.Repeat("x", 900), nil); len(m) != 300 {
		t.Error("long error kept:", len(m))
	}
}

// Every service in the registry can be built from its fields, and the ones
// that post to an address send what they should.
func TestServices(t *testing.T) {
	s := setup(t)
	hook := newSink(t, false)
	fill := map[string]string{"port": "25", "chat_ids": "12345", "url": hook.URL, "webhook_url": hook.URL, "server_url": hook.URL,
		"homeserver": hook.URL, "region": "us-east-1", "method": "PUT", "headers": "X-Test: yes", "address": "127.0.0.1:1", "network": "udp"}
	// These sign in to the real service while they are built.
	online := map[string]bool{"telegram": true, "mattermost": true, "discord": true, Browser: true}
	for _, svc := range s.Spec.Services {
		c := Config{}
		for _, f := range svc.Fields {
			if c[f.ID] = fill[f.ID]; c[f.ID] == "" {
				c[f.ID] = "value-" + f.ID
			}
		}
		if err := s.Validate(svc.ID, c); err != nil {
			t.Errorf("%s: %v", svc.ID, err)
		}
		if online[svc.ID] {
			continue
		}
		if _, err := build(context.Background(), svc.ID, c, http.DefaultClient); err != nil {
			t.Errorf("%s: %v", svc.ID, err)
		}
	}
	for _, id := range []string{"googlechat", "http"} {
		c := Config{"webhook_url": hook.URL, "url": hook.URL, "headers": "X-Test: yes"}
		if err := s.Deliver(t.Context(), id, c, Rendered{Title: "T", Body: "B"}); err != nil {
			t.Errorf("%s: %v", id, err)
		}
		if got := hook.take(); len(got) != 1 || !strings.Contains(got[0], "T") {
			t.Errorf("%s sent %v", id, got)
		}
	}
	if hook.header.Get("X-Test") != "yes" {
		t.Error("typed header missing")
	}
	if _, err := build(context.Background(), "nope", nil, nil); err == nil {
		t.Error("unknown service built")
	}
}

// A message links to what it is about; a browser also gets buttons in the reader's language.
func TestLinksAndButtons(t *testing.T) {
	s, hook := setup(t), newSink(t, false)
	s.Origin = func(context.Context) string { return "https://home.example" }
	s.add(t, "a", nil, "http", Config{"url": hook.URL + "/a"}, "low", "", "", "de", "time.requested")
	m := Message{Event: "time.requested", Args: Args{"child": "Sam", "time": Count{5, "minutes"}, "reason": "please"}, URL: "/children/requests?request=1", Actions: Answer("/api/v1/requests/time/1")}
	s.Notify(m)
	s.Wait()
	if got := hook.take(); len(got) != 1 || !strings.Contains(got[0], "https://home.example/children/requests?request=1") {
		t.Errorf("no link in %q", got)
	}
	r := s.Render(m, "de")
	if len(r.Actions) != 2 || r.Actions[0].Title != "Erlauben" || r.Actions[1].Done != "Abgelehnt" || r.Actions[1].Body["approve"] != false || r.Tag != m.URL {
		t.Errorf("buttons: %+v", r)
	}
}
