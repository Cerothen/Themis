package wake

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Cerothen/themis/server/internal/config"
	"github.com/Cerothen/themis/server/internal/db"
)

func TestFCMSend(t *testing.T) {
	var got map[string]any
	status := http.StatusOK
	fcm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		w.WriteHeader(status)
	}))
	defer fcm.Close()
	ctx := context.Background()
	d, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, d); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO device (id, name, os, public_key, last_seen_at) VALUES ('d1', 'Tab', 'android', 'k', '2026-01-01T00:00:00.000Z')`); err != nil {
		t.Fatal(err)
	}
	s := &Service{DB: d, fcm: &config.FCM{ProjectID: "p", AppID: "a", APIKey: "k", SenderID: "1"}, fcmClient: fcm.Client(), Endpoint: fcm.URL, last: map[string]time.Time{}, next: map[string]*planned{}, open: map[string]string{}}
	if o := s.Offer(ctx, "d1"); o == nil || o.FCM == nil || o.FCM.SenderID != "1" || o.UnifiedPushVapid != "" {
		t.Fatalf("offer: %+v", o)
	}
	if err := s.Register(ctx, "d1", Target{Kind: FCM, Target: "tok-1"}); err != nil {
		t.Fatal(err)
	}
	if err := s.WakeNow(ctx, "d1"); err != nil {
		t.Fatal(err)
	}
	m := got["message"].(map[string]any)
	if m["token"] != "tok-1" || m["data"].(map[string]any)["wake"] != "1" || m["android"].(map[string]any)["priority"] != "HIGH" {
		t.Fatalf("message: %v", got)
	}
	if _, ok := m["notification"]; ok {
		t.Fatal("wake must be data-only")
	}
	status = http.StatusNotFound
	_ = s.WakeNow(ctx, "d1")
	if err := s.WakeNow(ctx, "d1"); err != ErrNoTarget {
		t.Fatalf("unregistered token should be forgotten: %v", err)
	}
}

// Wake-ups that come too soon wait instead of being lost, many become one, and a command goes
// ahead of a waiting change of the rules.
func TestPlan(t *testing.T) {
	due := func(s *Service) time.Duration {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.next["d1"] == nil {
			return -1
		}
		return time.Until(s.next["d1"].at).Round(time.Second)
	}
	online := func(string) bool { return true } // nothing is sent
	s := &Service{last: map[string]time.Time{}, next: map[string]*planned{}, Online: online}
	s.plan("d1", RulesDelay)
	s.plan("d1", RulesDelay)
	if got := due(s); got != RulesDelay {
		t.Fatalf("change of the rules: %v", got)
	}
	s.last["d1"] = time.Now()
	s.Wake("d1")
	if got := due(s); got != MinGap {
		t.Fatalf("a command right after a wake-up: %v", got)
	}
	s.last["d1"] = time.Time{}
	s.Wake("d1")
	for i := 0; due(s) != -1; i++ {
		if i > 100 {
			t.Fatal("a command should wake at once")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !s.last["d1"].IsZero() {
		t.Fatal("a connected tablet needs no wake-up")
	}
	(*Service)(nil).Wake("d1")
	(*Service)(nil).RulesChanged(t.Context())
}

// A wake-up without an answer is sent once more and then counts as missed; an answered one makes good.
func TestAnswers(t *testing.T) {
	answerTime = 50 * time.Millisecond
	t.Cleanup(func() { answerTime = 75 * time.Second })
	sent := make(chan struct{}, 10)
	fcm := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { sent <- struct{}{} }))
	defer fcm.Close()
	ctx := t.Context()
	d, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := db.Migrate(ctx, d); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO device (id, name, os, public_key, last_seen_at) VALUES ('d1', 'Tab', 'android', 'k', '2026-01-01T00:00:00.000Z')`); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	s := &Service{DB: d, fcm: &config.FCM{ProjectID: "p", AppID: "a", APIKey: "k", SenderID: "1"}, fcmClient: fcm.Client(), Endpoint: fcm.URL,
		last: map[string]time.Time{}, next: map[string]*planned{}, open: map[string]string{}, Result: func(string) { done <- struct{}{} }}
	if err := s.Register(ctx, "d1", Target{Kind: FCM, Target: "tok-1"}); err != nil {
		t.Fatal(err)
	}
	for n := 1; n <= Unreliable; n++ {
		if err := s.WakeNow(ctx, "d1"); err != nil {
			t.Fatal(err)
		}
		<-done
		if len(sent) != 2 {
			t.Fatalf("sent %d times", len(sent))
		}
		<-sent
		<-sent
		if got := s.Offer(ctx, "d1").Unreliable; got != (n >= Unreliable) {
			t.Fatalf("after %d missed: unreliable %v", n, got)
		}
	}
	if err := s.WakeNow(ctx, "d1"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`UPDATE device SET last_seen_at = ? WHERE id = 'd1'`, now()); err != nil {
		t.Fatal(err)
	}
	<-done
	if len(sent) != 1 || s.Offer(ctx, "d1").Unreliable {
		t.Fatalf("an answered wake-up: sent %d times, unreliable %v", len(sent), s.Offer(ctx, "d1").Unreliable)
	}
	// What ntfy says when no push app listens: check in often from the first time on.
	if _, err := d.Exec(`UPDATE device_wake SET last_error = ?`, errDisconnected.Error()); err != nil {
		t.Fatal(err)
	}
	if !s.Offer(ctx, "d1").Unreliable {
		t.Fatal("a push app without a connection must count as unreliable")
	}
}
