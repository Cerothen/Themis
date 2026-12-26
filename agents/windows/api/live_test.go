package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// Live pictures go over the open web socket, but not longer than a signed answer allows.
func TestPicturesOverSocket(t *testing.T) {
	var got []string
	posts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != prefix+"/ws" {
			posts++
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		for {
			kind, b, err := ws.Read(r.Context())
			if err != nil {
				return
			}
			if kind == websocket.MessageBinary {
				got = append(got, string(b))
				_ = ws.Write(r.Context(), websocket.MessageText, []byte(`{"type":"live_ack","data":{"keepSharing":`+map[bool]string{true: "true", false: "false"}[string(b) != "last"]+`}}`))
			}
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	c := New(Link{URL: srv.URL}, nil, nil, nil)
	c.token, c.expires = "x", time.Now().Add(time.Hour)
	open := make(chan struct{})
	go func() {
		_ = c.Socket(ctx, func(kind string, _ json.RawMessage) {
			if kind == "open" {
				close(open)
			}
		})
	}()
	<-open
	c.mu.Lock()
	c.picturesOver = time.Now().Add(time.Minute)
	c.mu.Unlock()
	for _, p := range []string{"one", "two", "last"} {
		if r, err := c.PutFrame(ctx, []byte(p)); err != nil || r.KeepSharing != (p != "last") {
			t.Errorf("%s: %v, %v", p, r, err)
		}
	}
	if len(got) != 3 || posts != 0 {
		t.Errorf("over the socket: %v; requests: %d", got, posts)
	}
	if err := c.PutSound(ctx, 24000, []byte{1, 2}); err != nil {
		t.Error(err)
	}
	if r, err := c.PutFrame(ctx, []byte("four")); err != nil || !r.KeepSharing { // the server has read what came before
		t.Errorf("after sound: %v, %v", r, err)
	}
	if len(got) != 5 || got[3] != "SND1\xc0\x5d\x00\x00\x01\x02" {
		t.Errorf("sound over the socket: %q", got)
	}
	c.mu.Lock()
	c.picturesOver = time.Now().Add(-time.Second)
	c.mu.Unlock()
	if _, err := c.PutFrame(ctx, []byte("signed")); err == nil || posts == 0 {
		t.Errorf("after a while a signed answer is needed: %v, %d requests", err, posts)
	}
}
