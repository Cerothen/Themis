// Package appid holds the name this server gives the Android app.
//
// Google ties an app's name to one developer and one signing key, so servers with keys of their
// own can't share a name. Each server therefore makes a UUID for itself and calls the app
// <prefix>.uid<UUID without dashes>. The name is kept in <dataDir>/signing, beside the key.
package appid

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Cerothen/themis/server/internal/apkstamp"
)

// Errors.
var (
	ErrWrong   = errors.New("this is not the current UUID")
	ErrUnknown = errors.New("this server never used that UUID")
	ErrPrefix  = errors.New("branding.appPrefix must look like app.example, in lower case")
)

const fileName = "app-id.json"

// Name is one name of the app.
type Name struct {
	UUID    string    `json:"uuid" format:"uuid"`
	Package string    `json:"packageName" doc:"The app's id on Android"`
	Since   time.Time `json:"since" doc:"When it was used first"`
}

// Store keeps the current name and those used before: devices keep the name their app was
// installed with, so they need updates under it.
type Store struct {
	path   string
	prefix string
	now    func() time.Time

	mu sync.Mutex
	st *state
}

type state struct {
	Current string `json:"current"`
	Names   []Name `json:"names"`
}

// New opens the name kept in dataDir. prefix is what new names start with.
func New(dataDir, prefix string, now func() time.Time) *Store {
	return &Store{path: filepath.Join(dataDir, "signing", fileName), prefix: prefix, now: now}
}

// Get returns the current name, making it the first time, and the ones used before, oldest first.
func (s *Store) Get() (current Name, former []Name, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.load(); err != nil {
		return Name{}, nil, err
	}
	former = []Name{}
	for _, n := range s.st.Names {
		if n.UUID == s.st.Current {
			current = n
		} else {
			former = append(former, n)
		}
	}
	return current, former, nil
}

// Knows reports whether devices can have the app under this name from this server.
func (s *Store) Knows(pkg string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.load(); err != nil {
		return false, err
	}
	return slices.ContainsFunc(s.st.Names, func(n Name) bool { return n.Package == pkg }), nil
}

// Change makes a new name, or goes back to the one with the UUID back. typed must be the current
// UUID, as proof that this is meant.
func (s *Store) Change(typed, back string) (Name, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.load(); err != nil {
		return Name{}, err
	}
	if !strings.EqualFold(strings.TrimSpace(typed), s.st.Current) {
		return Name{}, ErrWrong
	}
	next := state{Current: back, Names: slices.Clone(s.st.Names)}
	var n Name
	if back == "" {
		var err error
		if n, err = s.make(); err != nil {
			return Name{}, err
		}
		next.Current, next.Names = n.UUID, append(next.Names, n)
	} else {
		i := slices.IndexFunc(next.Names, func(n Name) bool { return n.UUID == back })
		if i < 0 {
			return Name{}, ErrUnknown
		}
		n = next.Names[i]
	}
	if err := s.save(next); err != nil {
		return Name{}, err
	}
	return n, nil
}

func (s *Store) make() (Name, error) {
	id := uuid.NewString()
	n := Name{UUID: id, Package: s.prefix + ".uid" + strings.ReplaceAll(id, "-", ""), Since: s.now().UTC().Truncate(time.Second)}
	if !apkstamp.ValidPackage(n.Package) {
		return Name{}, ErrPrefix
	}
	return n, nil
}

func (s *Store) load() error {
	if s.st != nil {
		return nil
	}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		n, err := s.make()
		if err != nil {
			return err
		}
		return s.save(state{Current: n.UUID, Names: []Name{n}})
	}
	if err != nil {
		return err
	}
	var st state
	if err := json.Unmarshal(b, &st); err != nil {
		return err
	}
	if !slices.ContainsFunc(st.Names, func(n Name) bool { return n.UUID == st.Current }) {
		return errors.New(s.path + " doesn't list its current name")
	}
	s.st = &st
	return nil
}

func (s *Store) save(st state) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	tmp := s.path + ".new"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	s.st = &st
	return nil
}
