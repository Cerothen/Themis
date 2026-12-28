package api

import (
	"encoding/json"
	"time"
)

// Info describes the computer when it is set up and at each sign-in to the server.
type Info struct {
	Name         string `json:"name,omitempty"`
	OS           string `json:"os"`
	Model        string `json:"model,omitempty"`
	Manufacturer string `json:"manufacturer,omitempty"`
	OSVersion    string `json:"osVersion,omitempty"`
	SDK          int    `json:"sdk,omitempty"` // the Windows build number
	AgentVersion string `json:"agentVersion,omitempty"`
}

// Capability is one feature of shared/capabilities and whether it works on this computer.
type Capability struct {
	Feature   string `json:"feature"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

// User is a Windows account. Its key is the account's SID.
type User struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Managed bool   `json:"managed"`
}

// Status goes up with every check-in.
type Status struct {
	ControlTier  string       `json:"controlTier"`
	Timezone     string       `json:"timezone,omitempty"`
	Battery      *int         `json:"battery,omitempty"`
	AgentVersion string       `json:"agentVersion,omitempty"`
	OSVersion    string       `json:"osVersion,omitempty"`
	SDK          int          `json:"sdk,omitempty"`
	Debug        bool         `json:"debug,omitempty"`
	Logs         bool         `json:"logs,omitempty"` // it keeps a log that it can send
	SignedBy     string       `json:"signedBy,omitempty"`
	WebEngine    int          `json:"webEngine,omitempty"`
	Capabilities []Capability `json:"capabilities,omitempty"`
	Users        []User       `json:"users,omitempty"`
	NextCheckin  int          `json:"nextCheckinMinutes,omitempty"`
	MinServer    string       `json:"minServer,omitempty"`
}

type Handshake struct {
	Server       string `json:"server"`
	UpdateAgent  bool   `json:"updateAgent"`
	UpdateServer bool   `json:"updateServer"`
	BankedNow    bool   `json:"bankedNow"`   // it knows Now.Banked
	UsedNow      bool   `json:"usedNow"`     // it knows Now.Used
	VolumeNow    bool   `json:"volumeNow"`   // it knows Now.VolumeMax
	TriggersNow  bool   `json:"triggersNow"` // it knows Now.Active
	TriggersMet  bool   `json:"triggersMet"` // it knows Now.Met
	AppTimes     bool   `json:"appTimes"`    // it knows events of the type app_time
}

type CheckinResult struct {
	Pending   int       `json:"pendingCommands"`
	Revision  int64     `json:"revision"`
	Handshake Handshake `json:"handshake"`
}

// Now is who uses the computer and the time left, for the dashboard. State is one of screen_off,
// choose_child, no_rules, paused, locked, limited, unlimited and released.
type Now struct {
	ChildID   string `json:"childId,omitempty"`
	State     string `json:"state"`
	Remaining *int64 `json:"remainingSeconds,omitempty"`
	Package   string `json:"package,omitempty"`
	// Banked is how much of Remaining is banked time that is still in the bank.
	Banked int64 `json:"bankedSeconds,omitempty"`
	// Used is what was used so far of the time that Remaining is the rest of.
	Used *int64 `json:"usedSeconds,omitempty"`
	// VolumeMax is how loud the rules let it get on the output in use, in percent.
	VolumeMax  *int `json:"volumeMax,omitempty"`
	Headphones bool `json:"headphones,omitempty"`
	// Active are the policies whose triggers are met.
	Active []string `json:"activePolicies,omitempty"`
	// Met are the triggers that make them apply.
	Met []MetTrigger `json:"metTriggers,omitempty"`
}

// MetTrigger is one thing the device noticed that makes a policy apply.
type MetTrigger struct {
	PolicyID string `json:"policyId"`
	Kind     string `json:"kind"`
	Name     string `json:"name,omitempty"`
}

// Event is something that happened on the computer. Which fields matter depends on Type.
type Event struct {
	Type      string `json:"type"`
	ChildID   string `json:"childId,omitempty"`
	At        string `json:"at,omitempty"`
	Day       string `json:"day,omitempty"`
	Seq       int64  `json:"seq,omitempty"`
	Package   string `json:"package,omitempty"`
	Label     string `json:"label,omitempty"`
	Seconds   int64  `json:"seconds,omitempty"`
	Domain    string `json:"domain,omitempty"`
	App       string `json:"app,omitempty"`
	Queries   int64  `json:"queries,omitempty"`
	Blocked   int64  `json:"blocked,omitempty"`
	Counted   bool   `json:"counted,omitempty"`
	Questions int    `json:"questions,omitempty"`
	URL       string `json:"url,omitempty"`
	Browser   string `json:"browser,omitempty"`
	Minutes   int    `json:"minutes,omitempty"`
	Reason    string `json:"reason,omitempty"`
	ChoreID   string `json:"choreId,omitempty"`
}

// Shared is what the server knows about the children from all their devices; limits and the bank
// belong to the child, so this computer adds these totals to its own records.
type Shared struct {
	LedgerSeq int64             `json:"ledgerSeq"` // the server holds this computer's entries up to here
	Devices   map[string]string `json:"devices"`
	Children  []SharedChild     `json:"children"`
}

type SharedChild struct {
	ChildID     string         `json:"childId"`
	BankSeconds int64          `json:"bankSeconds"`
	Ledger      []SharedLedger `json:"ledger"`
	Windows     []SharedWindow `json:"windows"`
	Usage       []SharedUsage  `json:"usage"`
	Chores      []ChoreStatus  `json:"chores"`
	Request     *TimeRequest   `json:"request"`
}

type SharedLedger struct {
	Kind    string    `json:"kind"`
	Ref     string    `json:"ref"`
	Seconds int64     `json:"seconds"`
	At      time.Time `json:"at"`
}

// SharedWindow is a window that the rules here may not list: of an earlier day, or of another device.
type SharedWindow struct {
	Ref          string    `json:"ref"`
	Start        time.Time `json:"start"`
	End          time.Time `json:"end"`
	Mode         string    `json:"mode"`
	LimitMinutes int       `json:"limitMinutes"`
	Stopped      bool      `json:"stopped"`
}

type SharedUsage struct {
	Day      string `json:"day"`
	Package  string `json:"package"`
	Seconds  int64  `json:"seconds"`
	DeviceID string `json:"deviceId"`
	System   bool   `json:"system"` // part of the system there, such as its home screen
}

type ChoreStatus struct {
	ChoreID string `json:"choreId"`
	Day     string `json:"day"`
	Status  string `json:"status"` // pending, approved or denied
}

type TimeRequest struct {
	ID      string `json:"id"`
	Minutes int    `json:"minutes"`
	Status  string `json:"status"`
	Granted int    `json:"grantedMinutes"`
}

// Child finds one child's part, or an empty one.
func (s *Shared) Child(id string) *SharedChild {
	for i := range s.Children {
		if s.Children[i].ChildID == id {
			return &s.Children[i]
		}
	}
	return &SharedChild{ChildID: id}
}

type Command struct {
	ID      string          `json:"id"`
	Kind    string          `json:"kind"`
	Payload json.RawMessage `json:"payload"`
}

type InstalledApp struct {
	Package    string `json:"package"`
	Label      string `json:"label"`
	Version    string `json:"version,omitempty"`
	System     bool   `json:"system"`
	Launchable bool   `json:"launchable"`
	State      string `json:"state,omitempty"`
}

// AppFile is an installer that a parent uploaded.
type AppFile struct {
	ID        string `json:"id"`
	FileName  string `json:"fileName"`
	Arguments string `json:"arguments"`
	SHA256    string `json:"sha256"`
}

// TerminalInput is what a parent typed, and the size of their window.
type TerminalInput struct {
	Data  []byte `json:"data"`
	Next  int64  `json:"next"`
	Cols  int    `json:"cols"`
	Rows  int    `json:"rows"`
	Ended bool   `json:"ended"`
}

type TerminalOutput struct {
	Data  []byte `json:"data,omitempty"`
	Line  bool   `json:"line,omitempty"`
	Ended bool   `json:"ended,omitempty"`
	Why   string `json:"why,omitempty"`
}

type Release struct {
	VersionCode int64  `json:"versionCode"`
	Version     string `json:"version"`
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
	SignedBy    string `json:"signedBy"`
}

// Session is one round of a game, with what it takes to play it again.
type Session struct {
	ID          string          `json:"id"`
	ChildID     string          `json:"childId"`
	GameID      string          `json:"gameId"`
	Version     string          `json:"version"`
	PackageHash string          `json:"packageHash"`
	Grade       string          `json:"grade"`
	Seed        string          `json:"seed"`
	Settings    map[string]any  `json:"settings"`
	ReplayState string          `json:"replayStateJson"`
	Passed      bool            `json:"passed"`
	Awarded     int64           `json:"awardedSeconds"`
	PlayedAt    string          `json:"playedAt"`
	Score       *float64        `json:"score,omitempty"`
	MaxScore    *float64        `json:"maxScore,omitempty"`
	Stars       *int            `json:"stars,omitempty"`
	DurationMs  *int64          `json:"durationMs,omitempty"`
	Telemetry   json.RawMessage `json:"telemetry,omitempty"`
	Skipped     bool            `json:"skipped"`
	Arcade      bool            `json:"arcade"`
}

// GameState is a child's saved progress in a game; the newest wins.
type GameState struct {
	State     string `json:"state"`
	UpdatedAt string `json:"updatedAt"`
}

// SavedGame is the progress in one game.
type SavedGame struct {
	GameID string `json:"gameId"`
	GameState
}
