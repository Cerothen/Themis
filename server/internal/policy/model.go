// Package policy resolves a child's and a device's policies into one effective
// policy and builds the device bundle (version 2). It is pure: callers load
// rows from the database into these types, so the engine is tested with table
// tests and JSON fixtures that the Kotlin agent reuses.
package policy

import "time"

// Item kinds linked into a policy.
const (
	KindSoftware = "software"
	KindHardware = "hardware"
	KindWifi     = "wifi"
	KindSchedule = "schedule"
	KindDomain   = "domain"
	KindPhone    = "phone"
	KindPlace    = "place"
)

// Policy is a child or device policy (or an OS default).
type Policy struct {
	ID        string
	Name      string
	Kind      string // child or device
	OS        string // device policies only
	IsDefault bool
	Settings  map[string]any // a missing key means unset
	Items     []Item         // in position order within each kind
	Triggers  *Trigger       // applies only while this is met; nil: always
}

// Item links one building block into a policy.
type Item struct {
	Kind         string
	Ref          string // id of the group, schedule or place
	Action       string // software allow/deny/limit; domain and phone allow/deny; place arrive/leave/both
	LimitMinutes int
}

// SoftwareGroup is an OS-scoped list of apps.
type SoftwareGroup struct {
	ID, Name, OS string
	Packages     []string
}

// HardwareGroup allows or blocks hardware features on one OS.
type HardwareGroup struct {
	ID, Name, OS string
	Features     []HardwareFeature
}

// HardwareFeature is one row of a hardware group.
type HardwareFeature struct {
	ID     string `json:"id"`
	Action string `json:"action"` // allow or block
}

// WifiGroup lists networks to add, allow or block.
type WifiGroup struct {
	ID, Name string
	Networks []WifiNetwork
}

// WifiNetwork is one SSID in a Wi-Fi group. Password is plain text here: the
// caller unseals it, and it reaches only devices whose policy includes it.
type WifiNetwork struct {
	SSID     string `json:"ssid"`
	Action   string `json:"action"` // add, allow or block
	Security string `json:"security,omitempty"`
	Password string `json:"password,omitempty"`
	Hidden   bool   `json:"hidden,omitempty"`
	AutoJoin bool   `json:"autoJoin,omitempty"`
}

// DomainGroup and PhoneGroup are plain lists.
type DomainGroup struct {
	ID, Name string
	Domains  []string
	Lists    []string // hashes of downloaded list files
}

// PhoneGroup lists phone numbers.
type PhoneGroup struct {
	ID, Name string
	Numbers  []string
}

// Place is a circle for arrival and departure alerts.
type Place struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
	RadiusM int     `json:"radiusM"`
}

// Window is one stored schedule window.
type Window struct {
	Days           int    // bit 0 = Monday … bit 6 = Sunday
	Start, End     string // HH:MM local; End <= Start runs past midnight; End 24:00 = end of day
	Mode           string // unlimited, time_limited, no_access
	LimitMinutes   int
	EarningAllowed bool
	EarningID      string
	AllowBank      bool
	LockStatusBar  bool
	SoftwareGroup  string
}

// Schedule is an ordered list of windows plus its ordered holidays.
type Schedule struct {
	ID, Name string
	Windows  []Window
	Holidays []string // holiday ids, first covering a date wins
}

// Holiday replaces a schedule's windows on its dates.
type Holiday struct {
	ID, Name           string
	StartDate, EndDate string // YYYY-MM-DD inclusive
	Behavior           string // as_day, unlimited, no_access
	Weekday            int    // as_day: 1 = Monday … 7 = Sunday
}

// Earning is how answers earn time.
type Earning struct {
	ID, Name            string
	SecondsPerCorrect   int
	MaxMinutesPerWindow int
	Skips               int
	SkipWindowMinutes   int
	MinSeconds          int
	Bankable            bool
	ArcadeToLearning    bool
	RepeatPenaltyPct    int
	RepeatForgetAfter   int
	Items               []EarningItem
}

// EarningItem is a game or a game group with what it changes; nil leaves a value to the next entry.
type EarningItem struct {
	GameID, GameGroupID string
	Weight              *int
	GradeOffset         *int
	TimeMultiplierPct   *int
}

// Game is any game; Key is what the agent runs (question type or custom:<id>).
type Game struct {
	ID, Key, Name, Type string
	GradeMin, GradeMax  int
	Arcade              bool
}

// GameGroup is an ordered list of games.
type GameGroup struct {
	ID, Name string
	Games    []string
}

// Library holds every building block by id.
type Library struct {
	Software   map[string]SoftwareGroup
	Hardware   map[string]HardwareGroup
	Wifi       map[string]WifiGroup
	Schedules  map[string]Schedule
	Holidays   map[string]Holiday
	Domains    map[string]DomainGroup
	Phones     map[string]PhoneGroup
	Places     map[string]Place
	Earnings   map[string]Earning
	Games      map[string]Game
	GameGroups map[string]GameGroup
}

// ArcadeEntry is one row of a child's free-time game list.
type ArcadeEntry struct{ GameID, GameGroupID string }

// Child is the child the device is resolved for.
type Child struct {
	ID, Name, Grade string
	EarningOverride string
	Policies        []string // ordered policy ids
	Arcade          []ArcadeEntry
}

// Device is the device the policy is resolved for.
type Device struct {
	ID, OS   string
	Timezone string // IANA zone; empty = UTC
	SDK      int
	Tier     string
	Agent    string
	Policies []string // ordered device policy ids
}

// TempWindow is a temporary override; it outranks every schedule.
type TempWindow struct {
	ID             string
	Mode           string // unlimited, time_limited, no_access, pause
	LimitMinutes   int
	EarningAllowed bool
	AllowBank      bool
	Starts, Ends   time.Time
	Stopped        bool // ended early; it only still matters for the time used in it
}

// Input is everything one resolution needs.
type Input struct {
	Policies map[string]Policy // every policy by id, including the OS defaults
	Library  Library
	Child    *Child // nil: nobody signed in on a shared device
	Device   Device
	Temp     []TempWindow
	// Active are the policies whose triggers are met. The others with triggers are left out.
	Active map[string]bool
	Now    time.Time
	Days   int // days of segments to precompute; 0 = 8
}
