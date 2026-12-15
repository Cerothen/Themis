package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Cerothen/themis/server/internal/push"
)

func TestPushOnTimeRequest(t *testing.T) {
	var hits atomic.Int32
	ps := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" || r.Header.Get("Content-Encoding") != "aes128gcm" {
			t.Errorf("push request missing VAPID or encryption: %v", r.Header)
		}
		hits.Add(1)
		w.WriteHeader(http.StatusCreated)
	}))
	defer ps.Close()

	srv, a := newTestApp(t, nil)
	a.push.Client = ps.Client()
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	_, key := do(t, admin, "GET", srv.URL+"/api/v1/push/key", nil, nil)
	if key["publicKey"] == "" {
		t.Fatal("no VAPID key")
	}
	// A real browser key pair isn't needed for the server side: any valid P-256 point works.
	sub := map[string]any{"endpoint": ps.URL + "/push/abc", "keys": map[string]any{
		"p256dh": "BNcRdreALRFXTkOOUHK1EtK2wtaz5Ry4YfYCA_0QTpQtUbVlUls0VJXg7A8u-Ts1XbjhazAkj7I99e8QcYP7DkM",
		"auth":   "tBHItJI5svbpez7KI4CCXg"}}
	if code, out := do(t, admin, "PUT", srv.URL+"/api/v1/push/subscriptions", sub, nil); code != 204 {
		t.Fatalf("subscribe: %d %v", code, out)
	}
	if code, _ := do(t, admin, "PUT", srv.URL+"/api/v1/push/subscriptions", map[string]any{"endpoint": "http://evil/", "keys": map[string]any{"p256dh": "x", "auth": "y"}}, nil); code != 422 {
		t.Fatalf("http endpoint must be refused: %d", code)
	}
	_, bearer := enroll(t, srv, admin)
	_, kid := do(t, admin, "POST", srv.URL+"/api/v1/children", map[string]any{"name": "Ada"}, nil)
	do(t, client(t), "POST", srv.URL+"/api/device/v1/time-requests", map[string]any{"child_id": kid["id"], "minutes": 15}, bearer)
	for i := 0; i < 50 && hits.Load() == 0; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if hits.Load() != 1 {
		t.Fatalf("push sends: %d", hits.Load())
	}
	a.push.SendToRoles(context.Background(), push.Message{Title: "x"}, "viewer")
	if hits.Load() != 1 {
		t.Fatal("viewer role must not be notified (only the admin subscribed)")
	}
}
