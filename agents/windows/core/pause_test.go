package core

import (
	"testing"

	"github.com/Cerothen/themis/agents/windows/rules"
)

// A pause opens what a parent blocked by hand; an account without rules doesn't.
func TestPauseOpensBlockedPrograms(t *testing.T) {
	a := &Agent{}
	a.s.Suspended = map[string]bool{"game.exe": true}
	game := rules.App{Keys: []string{"game.exe"}}
	for name, c := range map[string]struct {
		p       *rules.Policy
		blocked bool
	}{
		"no rules yet": {nil, true},
		"paused":       {&rules.Policy{Paused: true}, false},
		"exempt":       {&rules.Policy{Paused: true, Account: rules.Account{Exempt: true}}, true},
	} {
		if got := a.blocks(c.p, game) != ""; got != c.blocked {
			t.Errorf("%s: blocked = %v", name, got)
		}
	}
}
