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
		if keep, err := c.PutFrame(ctx, []byte(p)); err != nil || keep != (p != "last") {
			t.Errorf("%s: %v, %v", p, keep, err)
		}
	}
	if len(got) != 3 || posts != 0 {
		t.Errorf("over the socket: %v; requests: %d", got, posts)
	}
	c.mu.Lock()
	c.picturesOver = time.Now().Add(-time.Second)
	c.mu.Unlock()
	if _, err := c.PutFrame(ctx, []byte("signed")); err == nil || posts == 0 {
		t.Errorf("after a while a signed answer is needed: %v, %d requests", err, posts)
	}
}
