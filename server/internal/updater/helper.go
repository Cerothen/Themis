package updater

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// The service runs as an account of its own that can't change programs. It writes the
// version it wants to Spool, a folder of root that its group may write to. A systemd path
// unit then starts `themis update --requested` as root, which fetches that release itself,
// checks it, installs it and says how it went in Status. Only the version crosses over.
const (
	Spool  = "/var/spool/themis-update"
	Status = "/var/lib/themis-update"

	requestFile = "request"
	statusFile  = "status.json"
)

// Outcome is what the helper last did.
type Outcome struct {
	Version string    `json:"version"`
	Done    bool      `json:"done"`
	Error   string    `json:"error,omitempty"`
	At      time.Time `json:"at"`
}

func readOutcome(dir string) (o Outcome, err error) {
	b, err := os.ReadFile(filepath.Join(dir, statusFile))
	if err == nil {
		err = json.Unmarshal(b, &o)
	}
	return o, err
}
