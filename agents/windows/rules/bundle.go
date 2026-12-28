// Package rules decides what a child may do now, from the last policy bundle, the ledger and the
// clock, so it works offline. It must give the same answers as the Android agent's domain module:
// both are held to shared/fixtures/bundle-v2. Nothing in it knows about Windows.
package rules

import (
	"encoding/json"
	"time"
)

// What a schedule window allows.
const (
	Unlimited   = "unlimited"
	TimeLimited = "time_limited"
	NoAccess    = "no_access"
	Pause       = "pause" // every restriction off; temporary windows only
)

// Source is the policy, and the building block in it, that a value came from.
type Source struct {
	PolicyID   string `json:"policyId"`
	PolicyName string `json:"policyName"`
	BlockID    string `json:"blockId"`
	BlockName  string `json:"blockName"`
}

// Label is what to call it on a blocked screen.
func (s *Source) Label() string {
	if s == nil {
		return ""
	}
	if s.BlockName != "" {
		return s.BlockName
	}
	return s.PolicyName
}

// Rule is one group in a list where the first group that matches decides.
type Rule struct {
	Action       string   `json:"action"` // allow, deny or limit
	LimitMinutes int      `json:"limitMinutes"`
	Entries      []string `json:"entries"`
	Lists        []string `json:"lists"` // hashes of downloaded lists with more entries
	Source       Source   `json:"source"`
}

// Segment is a stretch of time governed by exactly one window. Segments never overlap.
type Segment struct {
	Start          time.Time `json:"start"`
	End            time.Time `json:"end"`
	WindowStart    time.Time `json:"windowStart"` // of the whole window, whatever lies over it; not told by servers from before 2026-12-28
	WindowEnd      time.Time `json:"windowEnd"`
	Mode           string    `json:"mode"`
	LimitMinutes   int       `json:"limitMinutes"`
	EarningAllowed bool      `json:"earningAllowed"`
	EarningID      string    `json:"earningId"`
	AllowBank      bool      `json:"allowBank"`
	SoftwareGroup  string    `json:"softwareGroup"` // stays available when Mode is no access
	WindowRef      string    `json:"windowRef"`
	HolidayID      string    `json:"holidayId"`
	Source         *Source   `json:"source"`
}

// WeightedGame is one game of an earning mix.
type WeightedGame struct {
	Key         string `json:"key"`
	Weight      int    `json:"weight"`
	GradeOffset int    `json:"gradeOffset"`
	// Percent of the profile's time per right answer; 0 from a server that doesn't know it counts as 100.
	TimeMultiplierPct int64 `json:"timeMultiplierPct"`
}

// EarningProfile says how answers earn time in the windows that name it.
type EarningProfile struct {
	ID                  string         `json:"id"`
	Name                string         `json:"name"`
	SecondsPerCorrect   int64          `json:"secondsPerCorrect"`
	MaxMinutesPerWindow int64          `json:"maxMinutesPerWindow"`
	Skips               int            `json:"skips"`
	SkipWindowMinutes   int            `json:"skipWindowMinutes"`
	MinSeconds          int            `json:"minSeconds"`
	Bankable            bool           `json:"bankable"`
	ArcadeToLearning    bool           `json:"arcadeToLearning"`
	RepeatPenaltyPct    int            `json:"repeatPenaltyPct"`  // each time a game comes up it gets this much less likely
	RepeatForgetAfter   int            `json:"repeatForgetAfter"` // until so many questions came without it
	Games               []WeightedGame `json:"games"`
}

// ArcadeGame is a free-time game. Grades run from -1 (JK) to 8.
type ArcadeGame struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	GradeMin int    `json:"gradeMin"`
	GradeMax int    `json:"gradeMax"`
}

// Credential is how a child signs in: none, pin, password, symbol or pattern.
type Credential struct {
	Kind string `json:"kind"`
	Hash string `json:"hash"`
}

// Chore is due on Days (bit 0 = Monday ... bit 6 = Sunday).
type Chore struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	RewardSeconds int64      `json:"rewardSeconds"`
	Days          int        `json:"days"`
	ExpiresAt     *time.Time `json:"expiresAt"`
}

// DueOn reports whether the chore is due at now, a local time.
func (c Chore) DueOn(now time.Time) bool {
	return c.Days&(1<<((int(now.Weekday())+6)%7)) != 0 && (c.ExpiresAt == nil || now.Before(*c.ExpiresAt))
}

// Child is the resolved policy of one child, or of nobody.
type Child struct {
	ID            string                    `json:"id"`
	Name          string                    `json:"name"`
	Grade         string                    `json:"grade"`
	Credential    *Credential               `json:"credential"`
	Settings      map[string]any            `json:"settings"`
	Software      []Rule                    `json:"software"`
	Domains       []Rule                    `json:"domains"`
	Segments      []Segment                 `json:"segments"`
	Week          []Segment                 `json:"week"` // repeated when offline longer than Segments reach
	Earnings      map[string]EarningProfile `json:"earnings"`
	Arcade        []ArcadeGame              `json:"arcade"`
	Chores        []Chore                   `json:"chores"`
	NotApplied    int                       `json:"notApplied"`
	WindowGroups  map[string][]string       `json:"windowGroups"`
	Color         string                    `json:"color"`
	AvatarSymbol  string                    `json:"avatarSymbol"`
	Avatar        string                    `json:"avatar"` // hash of the picture; empty without one
	Accessibility json.RawMessage           `json:"accessibility"`
	Variants      []Variant                 `json:"variants"` // see During
}

// Flag, Int and Text read a resolved setting; def matters only for a server older than the setting.
func (c *Child) Flag(key string, def bool) bool {
	if v, ok := c.Settings[key].(bool); ok {
		return v
	}
	return def
}

func (c *Child) Int(key string, def int) int {
	if v, ok := c.Settings[key].(float64); ok {
		return int(v)
	}
	return def
}

func (c *Child) Text(key, def string) string {
	if v, ok := c.Settings[key].(string); ok {
		return v
	}
	return def
}

// List is a setting that holds several texts.
func (c *Child) List(key string) (out []string) {
	v, _ := c.Settings[key].([]any)
	for _, x := range v {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// Lockout is what the device does when it cannot reach its server for long.
type Lockout struct {
	ExpireDays   int    `json:"expireDays"` // 0 = never
	WipeOnExpiry bool   `json:"wipeOnExpiry"`
	NTPServer    string `json:"ntpServer"`
}

// OnlyApps is a software group used as the list of allowed apps.
type OnlyApps struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Packages []string `json:"packages"`
}

// Account is what a parent chose for one user account of the device.
type Account struct {
	Key      string    `json:"key"`
	ChildID  string    `json:"childId"`
	Exempt   bool      `json:"exempt"` // a parent's account: no rules
	OnlyApps *OnlyApps `json:"onlyApps"`
}

// Branding is what the server shows in place of the product's own look. Logo, Wordmark and Picture
// are hashes of pictures.
type Branding struct {
	Name       string `json:"name"`
	Logo       string `json:"logo"`
	Wordmark   string `json:"wordmark"`
	Color      string `json:"color"`      // #rrggbb
	Background string `json:"background"` // hill when empty, blocks, plain or picture
	Picture    string `json:"picture"`
}

// Device holds the values that belong to the device.
type Device struct {
	ID                  string         `json:"id"`
	OS                  string         `json:"os"`
	Timezone            string         `json:"timezone"`
	LoginMode           string         `json:"loginMode"` // default_child, or ask
	DefaultChildID      string         `json:"defaultChildId"`
	OnlyApps            *OnlyApps      `json:"onlyApps"`
	Branding            *Branding      `json:"branding"`
	Accounts            []Account      `json:"accounts"`
	OverridePinHash     string         `json:"overridePinHash"`
	Lockout             Lockout        `json:"lockout"`
	Retention           map[string]int `json:"retention"`
	WireGuard           string         `json:"wireguard"`
	AllowUntrustedCerts bool           `json:"allowUntrustedCerts"`
}

// Game is a game package in the bundle.
type Game struct {
	Key             string         `json:"key"`
	ID              string         `json:"id"`
	Version         string         `json:"version"`
	PackageHash     string         `json:"packageHash"`
	Name            string         `json:"name"`
	SupportedGrades []string       `json:"supportedGrades"`
	Permissions     []string       `json:"permissions"`
	Hosts           []string       `json:"hosts"`
	Orientation     string         `json:"orientation"`
	Locales         []string       `json:"locales"`
	ShowSkip        bool           `json:"showSkip"`
	ShowMute        bool           `json:"showMute"`
	ShowPause       bool           `json:"showPause"`
	RequiresAudio   bool           `json:"requiresAudio"`
	Arcade          bool           `json:"arcade"`
	MinSeconds      int            `json:"minSeconds"`
	MinChrome       int            `json:"minChrome"`
	FreeSkips       bool           `json:"freeSkips"`
	Preview         string         `json:"preview"` // names its picture
	Settings        map[string]any `json:"settings"`
}

// Bundle is the policy bundle, version 2: every value already resolved by the server for this device.
type Bundle struct {
	Version     int     `json:"version"`
	Revision    int64   `json:"revision"`
	GeneratedAt string  `json:"generatedAt"`
	Device      Device  `json:"device"`
	NoChild     Child   `json:"noChild"`
	Children    []Child `json:"children"`
	CustomGames []Game  `json:"customGames"`
	// Triggers belong to the policies that apply only at times.
	Triggers []PolicyTrigger `json:"triggers"`
}

// Child finds a child by id.
func (b *Bundle) Child(id string) *Child {
	for i := range b.Children {
		if id != "" && b.Children[i].ID == id {
			return &b.Children[i]
		}
	}
	return nil
}

// Game finds a game by its key in the bundle's lists.
func (b *Bundle) Game(key string) *Game {
	for i := range b.CustomGames {
		if b.CustomGames[i].Key == key {
			return &b.CustomGames[i]
		}
	}
	return nil
}

// Account is what a parent chose for the account, or nothing special.
func (b *Bundle) Account(key string) Account {
	for _, a := range b.Device.Accounts {
		if a.Key == key {
			return a
		}
	}
	return Account{Key: key}
}

// MustSignIn: nothing but the sign-in page until a child signs in or a parent opens the device.
func (b *Bundle) MustSignIn() bool {
	return b.NoChild.Text("device.no_child_access", "") == "must_sign_in"
}

// Current is who uses an account: who signed in, else the account's child, else the device's
// default one; nil when somebody has to say who they are.
func (b *Bundle) Current(a Account, signedIn string) *Child {
	if c := b.Child(signedIn); c != nil {
		return c
	}
	if c := b.Child(a.ChildID); c != nil {
		return c
	}
	if b.Device.LoginMode == "ask" || b.MustSignIn() {
		return nil
	}
	if c := b.Child(b.Device.DefaultChildID); c != nil {
		return c
	}
	if len(b.Children) == 1 {
		return &b.Children[0]
	}
	return nil
}
