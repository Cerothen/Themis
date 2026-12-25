package core_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Cerothen/themis/agents/windows/core"
	"github.com/Cerothen/themis/agents/windows/fake"
)

// A program that was updated fetches what the older one didn't know, such as the pictures of games,
// although no rule changed.
func TestLiveAfterAnUpdate(t *testing.T) {
	bin := os.Getenv("THEMIS_SERVER")
	if bin == "" {
		t.Skip("THEMIS_SERVER isn't set")
	}
	core.DNSAddr, core.DNSAddr6 = "127.0.0.1:15353", ""
	s, err := fake.StartServer(bin)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	dir := t.TempDir()
	pictures := func() int {
		f, _ := filepath.Glob(filepath.Join(dir, "avatars", "*"))
		return len(f)
	}
	run := func(version string, set *core.Settings, stop func() bool) bool {
		core.Version = version
		a := core.New(dir, fake.New(), core.NewLog(io.Discard))
		if set != nil {
			if err := a.Use(*set); err != nil {
				t.Fatal(err)
			}
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { a.Run(ctx); close(done) }()
		defer func() { cancel(); <-done }()
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			if stop() {
				return true
			}
		}
		return false
	}
	set, err := s.Ticket()
	if err != nil {
		t.Fatal(err)
	}
	kid := s.Kids[0]
	var all any
	var me obj
	if err := errors.Join(s.Call("GET", "/games", nil, &all), s.Call("GET", "/children/"+kid, nil, &me)); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"$schema", "id", "createdAt", "updatedAt", "createdBy", "updatedBy", "usedBy"} {
		delete(me, k)
	}
	free := []obj{}
	for _, g := range fake.Items(all) {
		free = append(free, obj{"gameId": g["id"]})
	}
	me["arcade"] = free
	if err := s.Edit("child", kid, "/children/"+kid, me); err != nil {
		t.Fatal(err)
	}
	if err := s.Policy(kid, obj{"games.arcade": true}); err != nil {
		t.Fatal(err)
	}
	assigned := false
	assign := func() bool {
		if assigned {
			return pictures() >= len(free)
		}
		var devs any
		if err := s.Call("GET", "/devices", nil, &devs); err != nil {
			t.Fatal(err)
		}
		for _, d := range fake.Items(devs) {
			if id := d["id"].(string); d["name"] == "Family PC" {
				in := obj{"loginMode": "default_child", "defaultChildId": kid, "childIds": []string{kid}, "users": []obj{}}
				if err := s.Edit("device", id, "/devices/"+id+"/assignment", in); err != nil {
					t.Fatal(err)
				}
				assigned = true
			}
		}
		return false
	}
	if !run("w26.12.250000", set, assign) {
		t.Fatalf("%d pictures of games", pictures())
	}
	if err := os.RemoveAll(filepath.Join(dir, "avatars")); err != nil {
		t.Fatal(err)
	}
	if !run("w26.12.250001", nil, func() bool { return pictures() >= len(free) }) {
		t.Errorf("%d pictures after the update", pictures())
	}
}
