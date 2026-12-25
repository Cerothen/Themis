package hub

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/Cerothen/themis/server/internal/auth"
)

// A page that never reads what it is sent holds nobody up: neither other people's pages nor the
// request that caused the event.
func TestStuckPageStopsNobody(t *testing.T) {
	h := New(nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeGuardian(w, r, func() *auth.Principal { return &auth.Principal{UserID: r.URL.Query().Get("who")} })
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dial := func(who string) *websocket.Conn {
		ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"?who="+who, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = ws.CloseNow() })
		return ws
	}
	open := func() int { h.mu.Lock(); defer h.mu.Unlock(); return len(h.admins) }
	dial("stuck")
	reader := dial("reader")
	reader.SetReadLimit(1 << 20)
	for open() < 2 {
		time.Sleep(time.Millisecond)
	}
	const events = 200
	got := make(chan int, 1)
	go func() {
		n := 0
		var m Message
		for n < events && wsjson.Read(ctx, reader, &m) == nil {
			n++
		}
		got <- n
	}()
	big := strings.Repeat("x", 100<<10)
	start := time.Now()
	for range events {
		h.Event("test", big)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("sending took %v", d)
	}
	if n := <-got; n != events {
		t.Errorf("the other page got %d of %d events", n, events)
	}
	if d := time.Since(start); d > 9*time.Second {
		t.Errorf("the other page waited %v", d)
	}

	for range perPerson {
		dial("greedy")
	}
	for all := func() (n int) {
		h.mu.Lock()
		defer h.mu.Unlock()
		for c := range h.admins {
			if c.who.Load().UserID == "greedy" {
				n++
			}
		}
		return n
	}; all() < perPerson; { // each is counted a moment after it connected
		time.Sleep(time.Millisecond)
	}
	over := dial("greedy")
	if _, _, err := over.Read(ctx); websocket.CloseStatus(err) != websocket.StatusTryAgainLater {
		t.Errorf("one more page than allowed: %v", err)
	}
}
