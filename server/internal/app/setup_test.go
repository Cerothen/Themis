package app

import (
	"testing"

	"github.com/Cerothen/themis/server/internal/config"
)

type setupBody struct {
	State    string
	Examples *struct {
		ChildID, DeviceID string
		Policies          map[string]string
		ChoreIDs          []string
	}
}

func TestSetupWithExamples(t *testing.T) {
	a, c := startWithAdmin(t)
	var s setupBody
	c.do("GET", "/api/v1/setup", nil, 200, &s)
	if s.State != "new" || s.Examples != nil {
		t.Fatalf("a new server: %+v", s)
	}
	c.do("POST", "/api/v1/setup/examples", nil, 201, &s)
	if s.State != "started" || s.Examples == nil || len(s.Examples.Policies) != 4 || len(s.Examples.ChoreIDs) != 3 {
		t.Fatalf("examples: %+v", s)
	}
	c.do("POST", "/api/v1/setup/examples", nil, 409, nil)
	child, dev := s.Examples.ChildID, s.Examples.DeviceID

	var links struct{ PolicyIDs []string }
	c.do("GET", "/api/v1/children/"+child+"/policies", nil, 200, &links)
	if len(links.PolicyIDs) != 2 || links.PolicyIDs[0] != s.Examples.Policies["in-the-car"] || links.PolicyIDs[1] != s.Examples.Policies["little-kids"] {
		t.Fatalf("the child's policies: %+v", links)
	}
	var st struct {
		State   string
		Example bool
	}
	c.do("GET", "/api/v1/devices/"+dev+"/status", nil, 200, &st)
	if st.State != "example" || !st.Example {
		t.Fatalf("the device: %+v", st)
	}
	c.do("GET", "/api/v1/dashboard", nil, 200, nil)

	// Nobody carries out what the device is asked for, so nothing is queued.
	c.do("POST", "/api/v1/devices/"+dev+"/commands", obj{"kind": "lock"}, 409, nil)
	var n int
	if err := a.DB.QueryRow(`SELECT count(*) FROM device_command`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d commands, %v", n, err)
	}

	c.do("PUT", "/api/v1/setup", obj{"state": "done"}, 200, &s)
	if s.State != "done" || s.Examples == nil || s.Examples.ChildID != child {
		t.Fatalf("finished: %+v", s)
	}
	s = setupBody{}
	c.do("DELETE", "/api/v1/setup/examples", nil, 200, &s)
	if s.State != "done" || s.Examples.ChildID != "" || s.Examples.DeviceID != "" || len(s.Examples.Policies) != 4 {
		t.Fatalf("after removing: %+v", s)
	}
	c.do("GET", "/api/v1/children/"+child, nil, 404, nil)
	c.do("GET", "/api/v1/devices/"+dev, nil, 404, nil)
	c.do("DELETE", "/api/v1/setup/examples", nil, 200, nil)
}

// A server that people already use must not be asked to set itself up.
func TestSetupIsForNewServers(t *testing.T) {
	cfg := config.Defaults()
	cfg.DataDir = t.TempDir()
	a, err := Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`DELETE FROM setting WHERE key = 'setup'`, `ALTER TABLE device DROP COLUMN example`, `DELETE FROM goose_db_version WHERE version_id >= 31`} {
		if _, err := a.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.DB.Exec(`INSERT INTO child (id, name) VALUES ('kid', 'Kid')`); err != nil {
		t.Fatal(err)
	}
	a.Close()
	if a, err = Open(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	var state string
	if err := a.DB.QueryRow(`SELECT json_extract(value_json, '$.state') FROM setting WHERE key = 'setup'`).Scan(&state); err != nil || state != "done" {
		t.Fatalf("state %q, %v", state, err)
	}
}
