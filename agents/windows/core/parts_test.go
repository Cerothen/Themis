package core

import (
	"testing"

	"github.com/Cerothen/themis/agents/windows/rules"
)

// What the usage report calls part of the system is what the child doesn't see on the computer.
func TestPartsOfWindows(t *testing.T) {
	a := &Agent{apps: map[string]App{"notepad.exe": {Launchable: true}}}
	for id, c := range map[string]struct {
		app  rules.App
		want bool
	}{
		"notepad.exe":  {rules.App{System: true}, false}, // in the Start menu
		"taskmgr.exe":  {rules.App{System: true}, true},
		rules.Shell:    {rules.App{System: true, Essential: true}, true},
		settingsApp:    {rules.App{System: true}, true},
		"game.exe":     {rules.App{}, false},
		"arcade:snake": {rules.App{}, false},
	} {
		c.app.Keys = []string{id}
		if a.part(c.app) != c.want {
			t.Errorf("%s: %v", id, !c.want)
		}
	}
}
