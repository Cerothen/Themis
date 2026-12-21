package policy

import (
	"time"

	"github.com/Cerothen/themis/server/internal/capabilities"
	"github.com/Cerothen/themis/server/internal/policyspec"
)

// BundleVersion is the bundle contract version sent to agents.
const BundleVersion = 2

// Bundle is everything a device needs to enforce its policies offline.
// Agents cache 7 days of it; segments cover Input.Days (8) days.
type Bundle struct {
	Version     int           `json:"version"`
	Revision    int64         `json:"revision"`
	GeneratedAt time.Time     `json:"generatedAt"`
	Device      BundleDevice  `json:"device"`
	NoChild     BundleChild   `json:"noChild"` // applies while nobody is signed in
	Children    []BundleChild `json:"children"`
}

// BundleDevice holds device-level values.
type BundleDevice struct {
	ID              string  `json:"id"`
	OS              string  `json:"os"`
	Timezone        string  `json:"timezone"`
	LoginMode       string  `json:"loginMode"` // default_child or ask
	DefaultChildID  string  `json:"defaultChildId,omitempty"`
	OverridePinHash string  `json:"overridePinHash,omitempty"`
	Lockout         Lockout `json:"lockout"`
}

// Lockout is the anti-lockout configuration (server settings).
type Lockout struct {
	ExpireDays   int    `json:"expireDays"`
	WipeOnExpiry bool   `json:"wipeOnExpiry"`
	NTPServer    string `json:"ntpServer"`
}

// Credential is a child's sign-in on shared devices (salted hash only).
type Credential struct {
	Kind string `json:"kind"` // none, pin, password, symbol, pattern
	Hash string `json:"hash,omitempty"`
}

// Chore is a chore the child can tick on the device.
type Chore struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	RewardSeconds int        `json:"rewardSeconds"`
	Days          int        `json:"days"`
	ExpiresAt     *time.Time `json:"expiresAt,omitempty"`
}

// BundleChild is the resolved policy of one child (or of nobody).
type BundleChild struct {
	ID         string                      `json:"id,omitempty"`
	Name       string                      `json:"name,omitempty"`
	Grade      string                      `json:"grade,omitempty"`
	Credential *Credential                 `json:"credential,omitempty"`
	Settings   map[string]any              `json:"settings"`
	Software   []Rule                      `json:"software"`
	Domains    []Rule                      `json:"domains"`
	Phones     []Rule                      `json:"phones"`
	Hardware   map[string]HardwareDecision `json:"hardware"`
	Wifi       []WifiDecision              `json:"wifi"`
	Places     []PlaceRule                 `json:"places"`
	Segments   []Segment                   `json:"segments"`
	Earnings   map[string]EarningProfile   `json:"earnings"`
	Arcade     []ArcadeGame                `json:"arcade"`
	Chores     []Chore                     `json:"chores"`
	NotApplied int                         `json:"notApplied"` // details: POST /api/v1/preview
}

// BundleChildInput is one child allowed on the device.
type BundleChildInput struct {
	Child      Child
	Credential *Credential
	Chores     []Chore
	Temp       []TempWindow
}

// BundleInput is what BuildBundle needs besides the registries.
type BundleInput struct {
	Base            Input // Policies, Library, Device, Now; Child and Temp are ignored
	Children        []BundleChildInput
	Revision        int64
	LoginMode       string
	DefaultChildID  string
	OverridePinHash string
	Lockout         Lockout
	Caps            DeviceCaps
}

// BuildBundle resolves every allowed child, and nobody, on the device.
func BuildBundle(spec policyspec.Spec, m capabilities.Matrix, bi BundleInput) (Bundle, error) {
	b := Bundle{Version: BundleVersion, Revision: bi.Revision, GeneratedAt: bi.Base.Now.UTC(),
		Device: BundleDevice{ID: bi.Base.Device.ID, OS: bi.Base.Device.OS, Timezone: bi.Base.Device.Timezone, LoginMode: bi.LoginMode,
			DefaultChildID: bi.DefaultChildID, OverridePinHash: bi.OverridePinHash, Lockout: bi.Lockout},
		Children: []BundleChild{}}
	one := func(in Input) (BundleChild, error) {
		e, err := Resolve(spec, in)
		if err != nil {
			return BundleChild{}, err
		}
		c := BundleChild{Settings: map[string]any{}, Software: nz(e.Software), Domains: nz(e.Domains), Phones: nz(e.Phones),
			Hardware: e.Hardware, Wifi: nz(e.Wifi), Places: nz(e.Places), Segments: nz(e.Segments), Earnings: e.Earnings,
			Arcade: nz(e.Arcade), Chores: []Chore{}, NotApplied: len(NotAppliedFor(e, spec, m, bi.Caps))}
		for k, v := range e.Settings {
			c.Settings[k] = v.Value
		}
		return c, nil
	}
	base := bi.Base
	base.Child, base.Temp = nil, nil
	nc, err := one(base)
	if err != nil {
		return Bundle{}, err
	}
	b.NoChild = nc
	for _, ci := range bi.Children {
		in := base
		child := ci.Child
		in.Child, in.Temp = &child, ci.Temp
		c, err := one(in)
		if err != nil {
			return Bundle{}, err
		}
		c.ID, c.Name, c.Grade, c.Credential = child.ID, child.Name, child.Grade, ci.Credential
		if ci.Chores != nil {
			c.Chores = ci.Chores
		}
		b.Children = append(b.Children, c)
	}
	return b, nil
}

// nz turns a nil slice into an empty one so JSON has [] rather than null.
func nz[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
