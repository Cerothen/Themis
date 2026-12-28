package core

import (
	"testing"
	"time"

	"github.com/Cerothen/themis/agents/windows/rules"
)

// clock is a computer that only knows how long it runs.
type clock struct {
	Platform
	up time.Duration
}

func (c *clock) Uptime() time.Duration { return c.up }

func TestSuspends(t *testing.T) {
	const min = "windows.suspend_after_seconds"
	settings := map[string]any{"windows.suspend_covered": true, min: 0.0, "windows.suspend_never": []any{"radio.exe"}}
	child := &rules.Child{Settings: settings, Software: []rules.Rule{{Action: "allow", Entries: []string{"word.exe"}}, {Action: "deny", Entries: []string{"bad.exe"}}}}
	up := func() *rules.Policy {
		return &rules.Policy{Bundle: &rules.Bundle{}, Child: child, Rules: child, Reason: rules.TimeUp}
	}
	pc := &clock{up: time.Hour}
	agent := func(s Seat) *Agent {
		return &Agent{seat: s, os: pc}
	}
	a := agent(Seat{Account: "sam"})
	app := func(id string) rules.App { return rules.App{Keys: []string{id}} }

	shut, now := a.suspends(up())
	if !now || shut == nil {
		t.Fatal("no wait means at once")
	}
	for id, want := range map[string]bool{"game.exe": true, "word.exe": false, "radio.exe": false, "bad.exe": false, Self: false} {
		if shut(app(id)) != want {
			t.Errorf("%s: suspended = %v", id, !want)
		}
	}
	settings[min] = 60.0
	if _, now := a.suspends(up()); now {
		t.Error("the wait isn't kept")
	}
	pc.up += time.Minute
	if _, now := a.suspends(up()); !now {
		t.Error("the wait doesn't end")
	}
	a.seat.Account = "alex"
	if _, now := a.suspends(up()); now {
		t.Error("another account has a wait of its own")
	}
	// Signed out by locking the screen: nothing begins.
	a = agent(Seat{Account: "sam", Locked: true})
	nobody := &rules.Policy{Bundle: &rules.Bundle{}, Rules: child, Reason: rules.NoChild}
	if a.suspends(nobody); a.shutFor != "" {
		t.Error("locking the screen suspends programs")
	}
	if a.suspends(up()); a.shutFor == "" {
		t.Error("time that runs out while the screen is locked doesn't count")
	}
	for name, p := range map[string]*rules.Policy{"paused": {Paused: true, Rules: child, Reason: rules.TimeUp}, "time left": {Rules: child}} {
		if shut, now := a.suspends(p); shut != nil || now || a.shutFor != "" {
			t.Errorf("%s: something is suspended", name)
		}
	}
	settings["windows.suspend_covered"] = false
	if shut, _ := a.suspends(up()); shut != nil {
		t.Error("turned off, but on")
	}
}
