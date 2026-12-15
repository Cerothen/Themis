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
	if _, err := d.Exec(`INSERT INTO device (id, name, platform, public_key, last_seen_at) VALUES ('d1', 'Tab', 'android', 'k', '2026-01-01T00:00:00.000Z')`); err != nil {
		t.Fatal(err)
	}
	s := &Service{DB: d, fcm: &config.FCM{ProjectID: "p", AppID: "a", APIKey: "k", SenderID: "1"}, fcmClient: fcm.Client(), Endpoint: fcm.URL, last: map[string]time.Time{}}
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
