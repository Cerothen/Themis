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
	CustomGames []CustomGame  `json:"customGames"` // packages the children on this device can play
	// Triggers are the policies that apply only at times; the device checks them and uses the variant
	// of the rules that fits. Absent without any.
	Triggers []BundleTrigger `json:"triggers,omitempty"`
}

// CustomGame is an uploaded game package the device keeps a copy of.
type CustomGame struct {
	Key             string   `json:"key"` // the name of a built-in game or custom:<id>, as in earning mixes and free-time lists
	ID              string   `json:"id"`
	Version         string   `json:"version"`
	PackageHash     string   `json:"packageHash"`
	Name            string   `json:"name"`
	SupportedGrades []string `json:"supportedGrades"`
	Orientation     string   `json:"orientation"`
	Permissions     []string `json:"permissions"` // asked for and allowed
	Hosts           []string `json:"hosts"`       // the only ones the game can reach
	Locales         []string `json:"locales"`
	ShowSkip        bool     `json:"showSkip"`
	ShowMute        bool     `json:"showMute"`
	ShowPause       bool     `json:"showPause"`
	RequiresAudio   bool     `json:"requiresAudio"`
	Arcade          bool     `json:"arcade"` // no learning goal: earns only with arcadeToLearning
	MinSeconds      int      `json:"minSeconds"`
	MinChrome       int      `json:"minChrome"`         // a web view with an older engine doesn't offer the game; 0 is any
	FreeSkips       bool     `json:"freeSkips"`         // a parent's choice: skipping it costs no skip
	Preview         string   `json:"preview,omitempty"` // names its picture; fetch with GET /custom-games/{id}/preview
	// Settings are the game's own settings with their defaults filled in.
	Settings map[string]any `json:"settings"`
}

// BundleDevice holds device-level values.
type BundleDevice struct {
	ID             string `json:"id"`
	OS             string `json:"os"`
	Timezone       string `json:"timezone"`
	LoginMode      string `json:"loginMode"` // default_child or ask
	DefaultChildID string `json:"defaultChildId,omitempty"`
	// OnlyApps are the only apps allowed in the user account this device is, whoever uses it; the
	// system's own are always allowed. Absent without such a list.
	OnlyApps *OnlyApps `json:"onlyApps,omitempty"`
	// Branding is the name and logo the app shows in place of its own; absent without any.
	Branding *Branding `json:"branding,omitempty"`
	// Accounts are the user accounts of a device whose app controls all of them (Windows).
	Accounts        []BundleAccount `json:"accounts,omitempty"`
	OverridePinHash string          `json:"overridePinHash,omitempty"`
	Lockout         Lockout         `json:"lockout"`
	// Retention is how many days each kind of collected data is kept (0 = until deleted);
	// the device shows it to the child.
	Retention map[string]int `json:"retention"`
	// WireGuard is the device's tunnel configuration (wg-quick text), when one is set.
	WireGuard string `json:"wireguard,omitempty"`
	// AllowUntrustedCerts lets the device accept any TLS certificate; signed responses are still checked.
	AllowUntrustedCerts bool `json:"allowUntrustedCerts,omitempty"`
}

// BundleAccount is what a parent chose for one user account.
type BundleAccount struct {
	Key string `json:"key"`
	// ChildID uses the account unless somebody else signs in.
	ChildID string `json:"childId,omitempty"`
	// Exempt: no rules apply in it.
	Exempt   bool      `json:"exempt,omitempty"`
	OnlyApps *OnlyApps `json:"onlyApps,omitempty"`
}

// OnlyApps is a software group used as the list of allowed apps.
type OnlyApps struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Packages []string `json:"packages"`
}

// Branding is what a household or organization shows in place of the product's own look. Pictures
// are named by their sha256; fetch them with GET /branding/{kind}.
type Branding struct {
	Name       string `json:"name"`
	Logo       string `json:"logo"`
	Wordmark   string `json:"wordmark,omitempty"`
	Color      string `json:"color,omitempty"`      // #rrggbb
	Background string `json:"background,omitempty"` // blocks, plain or picture; empty is the hill
	Picture    string `json:"picture,omitempty"`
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

// Accessibility is how games and screens are drawn for a child.
type Accessibility struct {
	ReducedMotion  bool `json:"reducedMotion,omitempty"`
	ColorblindMode bool `json:"colorblindMode,omitempty"`
	HighContrast   bool `json:"highContrast,omitempty"`
}

// Look is how a child is shown on the device.
type Look struct {
	Color        string
	AvatarSymbol string
	AvatarHash   string // sha256 of the uploaded picture; empty without one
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
	// Week is a plain week without holidays or temporary windows. A device that
	// has been offline longer than Segments reach repeats it by weekday.
	Week       []Segment                 `json:"week"`
	Earnings   map[string]EarningProfile `json:"earnings"`
	Arcade     []ArcadeGame              `json:"arcade"`
	Chores     []Chore                   `json:"chores"`
	NotApplied int                       `json:"notApplied"` // details: POST /api/v1/preview
	// WindowGroups holds the packages of every software group a segment names.
	WindowGroups  map[string][]string `json:"windowGroups"`
	Color         string              `json:"color,omitempty"`
	AvatarSymbol  string              `json:"avatarSymbol,omitempty"`
	Avatar        string              `json:"avatar,omitempty"` // sha256 of the picture; fetch with GET /children/{id}/avatar
	Accessibility Accessibility       `json:"accessibility"`
	// Variants are the rules while policies with triggers apply; absent without any.
	Variants []Variant `json:"variants,omitempty"`
}

// BundleChildInput is one child allowed on the device.
type BundleChildInput struct {
	Child      Child
	Credential *Credential
	Chores     []Chore
	Temp       []TempWindow
	Look       Look
	Access     Accessibility
}

// BundleInput is what BuildBundle needs besides the registries.
type BundleInput struct {
	Base            Input // Policies, Library, Device, Now; Child, Temp and Active are ignored
	Children        []BundleChildInput
	Revision        int64
	LoginMode       string
	DefaultChildID  string
	OverridePinHash string
	Lockout         Lockout
	Caps            DeviceCaps
	Retention       map[string]int
	WireGuard       string
	OnlyApps        *SoftwareGroup
	Branding        *Branding
	Accounts        []BundleAccount
	AllowUntrusted  bool
	CustomGames     []CustomGame // every uploaded package; only the ones in use are sent
}

// BasicGame is the built-in game that runs on every device, for when nothing else does.
const BasicGame = "arithmetic"

// BuildBundle resolves every allowed child, and nobody, on the device.
func BuildBundle(spec policyspec.Spec, m capabilities.Matrix, bi BundleInput) (Bundle, error) {
	b := Bundle{Version: BundleVersion, Revision: bi.Revision, GeneratedAt: bi.Base.Now.UTC(),
		Device: BundleDevice{ID: bi.Base.Device.ID, OS: bi.Base.Device.OS, Timezone: bi.Base.Device.Timezone, LoginMode: bi.LoginMode, Accounts: bi.Accounts, Branding: bi.Branding,
			DefaultChildID: bi.DefaultChildID, OverridePinHash: bi.OverridePinHash, Lockout: bi.Lockout, Retention: bi.Retention, WireGuard: bi.WireGuard, AllowUntrustedCerts: bi.AllowUntrusted},
		Children: []BundleChild{}, CustomGames: []CustomGame{}}
	if b.Device.Retention == nil {
		b.Device.Retention = map[string]int{}
	}
	if g := bi.OnlyApps; g != nil {
		b.Device.OnlyApps = &OnlyApps{ID: g.ID, Name: g.Name, Packages: nz(g.Packages)}
	}
	one := func(in Input) (BundleChild, error) {
		e, err := Resolve(spec, in)
		if err != nil {
			return BundleChild{}, err
		}
		c := BundleChild{Settings: map[string]any{}, Software: nz(e.Software), Domains: nz(e.Domains), Phones: nz(e.Phones),
			Hardware: e.Hardware, Wifi: nz(e.Wifi), Places: nz(e.Places), Segments: nz(e.Segments), Earnings: e.Earnings,
			Arcade: nz(e.Arcade), Chores: []Chore{}, NotApplied: len(NotAppliedFor(e, spec, m, bi.Caps)), WindowGroups: map[string][]string{}}
		for _, s := range e.Segments {
			if g, ok := in.Library.Software[s.SoftwareGroup]; ok && s.SoftwareGroup != "" && g.OS == in.Device.OS {
				c.WindowGroups[g.ID] = nz(g.Packages)
			}
		}
		plain := in
		plain.Temp, plain.Days = nil, 7
		plain.Library.Holidays = nil
		pe, err := Resolve(spec, plain)
		if err != nil {
			return BundleChild{}, err
		}
		c.Week = nz(pe.Segments)
		for i := range c.Week {
			c.Week[i].Source = nil // the same schedules as in Segments
		}
		for k, v := range e.Settings {
			c.Settings[k] = v.Value
		}
		return c, nil
	}
	base := bi.Base
	base.Child, base.Temp, base.Active = nil, nil, nil
	nc, err := one(base)
	if err != nil {
		return Bundle{}, err
	}
	if nc.Variants, _, err = variants(base, nc, one); err != nil {
		return Bundle{}, err
	}
	b.NoChild = nc
	lists := [][]Variant{nc.Variants}
	var every []BundleChild // the children in every variant
	for _, ci := range bi.Children {
		in := base
		child := ci.Child
		in.Child, in.Temp = &child, ci.Temp
		c, err := one(in)
		if err != nil {
			return Bundle{}, err
		}
		vs, full, err := variants(in, c, one)
		if err != nil {
			return Bundle{}, err
		}
		c.Variants, lists, every = vs, append(lists, vs), append(append(every, c), full...)
		c.ID, c.Name, c.Grade, c.Credential = child.ID, child.Name, child.Grade, ci.Credential
		c.Color, c.AvatarSymbol, c.Avatar, c.Accessibility = ci.Look.Color, ci.Look.AvatarSymbol, ci.Look.AvatarHash, ci.Access
		if ci.Chores != nil {
			c.Chores = ci.Chores
		}
		b.Children = append(b.Children, c)
	}
	if t := bundleTriggers(bi.Base.Policies, lists...); len(t) > 0 {
		b.Triggers = t
	}
	used := map[string]bool{}
	for _, c := range every {
		// A device that can't run any of the chosen games falls back on this one.
		if len(c.Arcade)+len(c.Earnings) > 0 {
			used[BasicGame] = true
		}
		for _, a := range c.Arcade {
			used[a.Key] = true
		}
		for _, e := range c.Earnings {
			for _, g := range e.Games {
				used[g.Key] = true
			}
		}
	}
	for _, g := range bi.CustomGames {
		if used[g.Key] {
			b.CustomGames = append(b.CustomGames, g)
		}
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
