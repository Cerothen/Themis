package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/Cerothen/themis/agents/windows/api"
	"github.com/Cerothen/themis/agents/windows/rules"
)

// signedIn is who said who they are, and on which day.
type signedIn struct{ Child, Day string }

// state is what survives a restart, in one file that only Windows itself and administrators can open.
type state struct {
	Signed    signedIn           // iPhone and iPad only
	Link      api.Link           `json:"link"`
	Ticket    string             `json:"ticket,omitempty"` // still to be used, when setting up waits for the server
	Shared    api.Shared         `json:"shared"`
	RulesBy   string             `json:"rulesBy"` // the version of this program that fetched the rules
	Seq       int64              `json:"seq"`
	Uploaded  int64              `json:"uploaded"` // ledger entries up to here are on the server
	Ledger    []rules.Entry      `json:"ledger"`
	Usage     map[string]int64   `json:"usage"` // "day|child|app" to seconds
	DNS       map[string]counts  `json:"dns"`   // "day|child|domain"
	Labels    map[string]string  `json:"labels"`
	Parts     map[string]bool    `json:"parts"` // apps in Usage that are parts of the system
	Events    []api.Event        `json:"events"`
	Times     []api.Event        `json:"times"`              // when programs were in front, until the server has it
	Open      *api.Event         `json:"openTime,omitempty"` // the one in front now, so that a restart doesn't lose it
	EventSeq  int64              `json:"eventSeq"`
	Temp      []rules.TempWindow `json:"temp"`
	Paused    time.Time          `json:"paused"` // every rule is off until then
	Suspended map[string]bool    `json:"suspended"`
	Install   *installWindow     `json:"install,omitempty"`
	Clock     rules.SilentClock  `json:"clock"`

	Last      *lastWindow          `json:"last,omitempty"`
	BankRef   string               `json:"bankRef"` // "child|window" the child chose to use banked time in
	BankUse   int64                `json:"bankUse"`
	BankAsked string               `json:"bankAsked"`
	Overuse   string               `json:"overuse"`
	Skips     map[string][]string  `json:"skips"` // child to times
	Sessions  []api.Session        `json:"sessions"`
	Answers   []rules.Answer       `json:"answers"` // each child's in their latest window
	Played    []rules.Played       `json:"played"`  // each child's games in their latest window
	Revoked   []string             `json:"revoked"` // rounds the server doesn't know were clicked through
	Saves     map[string]*gameSave `json:"saves"`   // "child|game"
	Seeds     map[string]uint64    `json:"seeds"`   // "child|game" to the seed of the latest round
	Tries     rules.Tries
	AppsHash  string    `json:"appsHash"`
	Untrusted bool      `json:"untrusted"` // something answered in the server's place; parents don't know yet
	Told      time.Time `json:"told"`
	Port      int       `json:"port"` // of our pages: a game's storage hangs on it
}

type counts struct {
	Queries int64 `json:"queries"`
	Blocked int64 `json:"blocked"`
}

type installWindow struct {
	Child string    `json:"child"`
	App   string    `json:"app"`
	Until time.Time `json:"until"`
}

type lastWindow struct {
	Child string     `json:"child"`
	Slot  rules.Slot `json:"slot"`
}

type gameSave struct {
	api.GameState
	Sent bool `json:"sent"`
}

func (a *Agent) path(parts ...string) string {
	return filepath.Join(append([]string{a.dir}, parts...)...)
}

// writeFile replaces a file in one step, so a power cut leaves the old or the new one.
func writeFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".new"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (a *Agent) load() {
	if b, err := os.ReadFile(a.path("state.json")); err == nil {
		if err := json.Unmarshal(b, &a.s); err != nil {
			a.log.Warn("the saved state is damaged", "err", err)
		}
	}
	if b, err := os.ReadFile(a.path("rules.json")); err == nil {
		var r rules.Bundle
		if err := json.Unmarshal(b, &r); err == nil {
			a.received, a.rules = &r, &r // whether triggers are met isn't known after a start
		} else {
			a.log.Warn("the saved rules are damaged", "err", err)
		}
	}
	if a.s.Usage == nil {
		a.s.Usage = map[string]int64{}
	}
	if a.s.DNS == nil {
		a.s.DNS = map[string]counts{}
	}
	if a.s.Parts == nil {
		a.s.Parts = map[string]bool{}
	}
	if a.s.Labels == nil {
		a.s.Labels = map[string]string{}
	}
	if a.s.Suspended == nil {
		a.s.Suspended = map[string]bool{}
	}
	if a.s.Skips == nil {
		a.s.Skips = map[string][]string{}
	}
	if a.s.Saves == nil {
		a.s.Saves = map[string]*gameSave{}
	}
}

// save writes the state if it changed. Counted time is written every few seconds, the rest at once.
func (a *Agent) save(now bool) {
	a.mu.Lock()
	if a.ended || !a.dirty || !now && time.Since(a.saved) < 10*time.Second {
		a.mu.Unlock()
		return
	}
	b, err := json.Marshal(&a.s)
	a.dirty, a.saved = false, time.Now()
	a.mu.Unlock()
	a.writing.Lock()
	defer a.writing.Unlock()
	if err == nil {
		err = writeFile(a.path("state.json"), b)
	}
	if err != nil {
		a.log.Error("could not save the state", "err", err)
	}
}
