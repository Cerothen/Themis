package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCooldown(t *testing.T) {
	var c cooldown
	start := time.Now()
	at := func(s int) time.Time { return start.Add(time.Duration(s) * time.Second) }
	var tries []int
	for s := range 80 {
		if c.allows(at(s)) {
			tries = append(tries, s)
			c.failed(at(s))
		}
	}
	if want := []int{0, 1, 2, 7, 17, 37, 77}; len(tries) != len(want) || tries[6] != 77 || tries[3] != 7 {
		t.Fatalf("tried at %v, want %v", tries, want)
	}
	c.reset()
	c.slower(at(100), 0)
	c.answered(at(99)) // sent before the pause
	if c.allows(at(100)) || !c.allows(at(101)) {
		t.Fatal("425 must pause for a second")
	}
	c.slower(at(101), 0)
	if c.allows(at(102)) || !c.allows(at(103)) {
		t.Fatal("the next 425 must pause for two")
	}
	c.slower(at(103), 45*time.Second)
	if c.allows(at(147)) || !c.allows(at(148)) {
		t.Fatal("Retry-After must count")
	}
}

func TestTooEarlyPauses(t *testing.T) {
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		w.WriteHeader(http.StatusTooEarly)
	}))
	defer srv.Close()
	c := New(Link{URL: srv.URL}, func() Info { return Info{} }, nil, nil)
	for range 10 {
		if _, _, err := c.exchange(context.Background(), http.MethodGet, "/bundle", nil, "", "", nil); err == nil {
			t.Fatal("a 425 is no answer")
		}
	}
	if asked != 1 {
		t.Fatalf("asked %d times, want 1", asked)
	}
	c.Use(Link{URL: srv.URL}) // another address starts afresh
	_, _, _ = c.exchange(context.Background(), http.MethodGet, "/bundle", nil, "", "", nil)
	if asked != 2 {
		t.Fatalf("asked %d times, want 2", asked)
	}
}
