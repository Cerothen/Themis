package v1

import (
	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/games"
	"github.com/Cerothen/themis/server/internal/policy"
)

// The editable entities. Field tags are explained in package crud.

// Child is a child.
type Child struct {
	ID string `json:"id" db:"id" readOnly:"true"`
	entity.Meta
	Grade             string       `json:"grade" db:"grade" enum:",JK,SK,1,2,3,4,5,6,7,8"`
	BirthYear         *int         `json:"birthYear,omitempty" db:"birth_year"`
	AvatarKind        string       `json:"avatarKind" db:"avatar_kind" enum:"symbol,png"`
	AvatarSymbol      string       `json:"avatarSymbol" db:"avatar_symbol"`
	EarningOverrideID *string      `json:"earningOverrideId,omitempty" db:"earning_override_id" doc:"Replaces the Earning of every window for this child"`
	ReducedMotion     bool         `json:"reducedMotion" db:"reduced_motion"`
	ColorblindMode    bool         `json:"colorblindMode" db:"colorblind_mode"`
	HighContrast      bool         `json:"highContrast" db:"high_contrast"`
	Arcade            []ArcadeItem `json:"arcade" child:"child_arcade,child_id,order=position" doc:"Free-time games, in order"`
	UsedBy            *crud.UsedBy `json:"usedBy,omitempty" readOnly:"true"`
}

// ArcadeItem is a game or a game group a child may play in free time.
type ArcadeItem struct {
	Position    int     `json:"position" db:"position" readOnly:"true"`
	GameID      *string `json:"gameId,omitempty" db:"game_id"`
	GameGroupID *string `json:"gameGroupId,omitempty" db:"game_group_id"`
}

// Device is an enrolled device. Devices are created by enrolment.
type Device struct {
	ID string `json:"id" db:"id" readOnly:"true"`
	entity.Meta
	OS           string       `json:"os" db:"os,ro" readOnly:"true"`
	ParentID     *string      `json:"parentId,omitempty" db:"parent_id,ro" readOnly:"true" doc:"Set for a user account of another device, which has that device's policies and children"`
	Model        string       `json:"model" db:"model,ro" readOnly:"true"`
	Manufacturer string       `json:"manufacturer" db:"manufacturer,ro" readOnly:"true"`
	OSVersion    string       `json:"osVersion" db:"os_version,ro" readOnly:"true"`
	SDK          int          `json:"sdk" db:"sdk,ro" readOnly:"true"`
	AgentVersion string       `json:"agentVersion" db:"agent_version,ro" readOnly:"true"`
	ControlTier  string       `json:"controlTier" db:"control_tier,ro" readOnly:"true"`
	Timezone     string       `json:"timezone" db:"timezone,ro" readOnly:"true"`
	Battery      *int         `json:"battery,omitempty" db:"battery,ro" readOnly:"true"`
	PhoneNumber  string       `json:"phoneNumber" db:"phone_number,ro" readOnly:"true"`
	EnrolledAt   string       `json:"enrolledAt" db:"enrolled_at,ro" readOnly:"true"`
	LastSeenAt   *string      `json:"lastSeenAt,omitempty" db:"last_seen_at,ro" readOnly:"true"`
	UsedBy       *crud.UsedBy `json:"usedBy,omitempty" readOnly:"true"`
}

// Policy is a child or device policy; settings left out pass through.
type Policy struct {
	ID string `json:"id" db:"id" readOnly:"true"`
	entity.Meta
	Kind      string          `json:"kind" db:"kind,create" enum:"child,device"`
	OS        *string         `json:"os,omitempty" db:"os,create" enum:"android,ios,windows,macos" doc:"Device policies only"`
	IsDefault bool            `json:"isDefault" db:"is_default,ro" readOnly:"true"`
	Settings  map[string]any  `json:"settings" db:"settings_json,json" doc:"Setting id to value; see GET /settings/registry"`
	Triggers  *policy.Trigger `json:"triggers,omitempty" db:"triggers_json,json" doc:"The policy applies only while this is met, in its usual place in the order. Left out: always. Not for default policies"`
	Items     []PolicyItem    `json:"items" child:"policy_item,policy_id,order=position,group=kind" doc:"Linked building blocks, ordered per kind; first match wins"`
	UsedBy    *crud.UsedBy    `json:"usedBy,omitempty" readOnly:"true"`
}

// PolicyItem links one building block into a policy.
type PolicyItem struct {
	Kind            string  `json:"kind" db:"kind" enum:"software,hardware,wifi,schedule,domain,phone,place"`
	Position        int     `json:"position" db:"position" readOnly:"true"`
	SoftwareGroupID *string `json:"softwareGroupId,omitempty" db:"software_group_id"`
	HardwareGroupID *string `json:"hardwareGroupId,omitempty" db:"hardware_group_id"`
	WifiGroupID     *string `json:"wifiGroupId,omitempty" db:"wifi_group_id"`
	ScheduleID      *string `json:"scheduleId,omitempty" db:"schedule_id"`
	DomainGroupID   *string `json:"domainGroupId,omitempty" db:"domain_group_id"`
	PhoneGroupID    *string `json:"phoneGroupId,omitempty" db:"phone_group_id"`
	PlaceID         *string `json:"placeId,omitempty" db:"place_id"`
	Action          string  `json:"action" db:"action" enum:",schedule,allow,deny,limit,arrive,leave,both" doc:"Software: schedule (open while the schedule gives time, and counted), allow (open at any time, also during no access, and not counted), limit (like schedule, up to limitMinutes a day for the group) or deny. Domains and phone numbers: allow or deny. Places: arrive, leave or both"`
	LimitMinutes    int     `json:"limitMinutes" db:"limit_minutes" minimum:"0" maximum:"1440"`
}

// SoftwareGroup is a set of apps for one OS.
type SoftwareGroup struct {
	ID string `json:"id" db:"id" readOnly:"true"`
	entity.Meta
	OS       string       `json:"os" db:"os,create" enum:"android,ios,windows,macos"`
	Packages []Package    `json:"packages" child:"software_group_member,group_id"`
	UsedBy   *crud.UsedBy `json:"usedBy,omitempty" readOnly:"true"`
}

// Package is one app in a software group.
type Package struct {
	PackageName string `json:"packageName" db:"package_name" minLength:"1"`
}

// HardwareGroup allows or blocks hardware features for one OS.
type HardwareGroup struct {
	ID string `json:"id" db:"id" readOnly:"true"`
	entity.Meta
	OS       string         `json:"os" db:"os,create" enum:"android,ios,windows,macos"`
	Features []HardwareItem `json:"features" child:"hardware_group_item,group_id"`
	UsedBy   *crud.UsedBy   `json:"usedBy,omitempty" readOnly:"true"`
}

// HardwareItem is one feature decision.
type HardwareItem struct {
	FeatureID string `json:"featureId" db:"feature_id" doc:"From GET /hardware/features"`
	Action    string `json:"action" db:"action" enum:"allow,block"`
}

// WifiGroup is an ordered list of networks to add, allow or block.
type WifiGroup struct {
	ID string `json:"id" db:"id" readOnly:"true"`
	entity.Meta
	Networks []WifiNetwork `json:"networks" child:"wifi_network,group_id,order=position"`
	UsedBy   *crud.UsedBy  `json:"usedBy,omitempty" readOnly:"true"`
}

// WifiNetwork is one SSID. Passwords are write-only and stored sealed.
type WifiNetwork struct {
	Position    int     `json:"position" db:"position" readOnly:"true"`
	SSID        string  `json:"ssid" db:"ssid" minLength:"1" maxLength:"32"`
	Action      string  `json:"action" db:"action" enum:"add,allow,block"`
	Security    string  `json:"security" db:"security" enum:"open,wpa2,wpa3,wpa2_wpa3"`
	Hidden      bool    `json:"hidden" db:"hidden"`
	AutoJoin    bool    `json:"autoJoin" db:"auto_join"`
	Sealed      []byte  `json:"-" db:"password_sealed"`
	Password    *string `json:"password,omitempty" writeOnly:"true" doc:"Set to change; leave out to keep; empty removes"`
	HasPassword bool    `json:"hasPassword" readOnly:"true"`
}

// Schedule is an ordered list of time windows plus its holidays.
type Schedule struct {
	ID string `json:"id" db:"id" readOnly:"true"`
	entity.Meta
	Windows  []Window      `json:"windows" child:"schedule_window,schedule_id,order=position" doc:"Higher windows win where they overlap"`
	Holidays []HolidayLink `json:"holidays" child:"schedule_holiday,schedule_id,order=position" doc:"First holiday covering a date wins"`
	UsedBy   *crud.UsedBy  `json:"usedBy,omitempty" readOnly:"true"`
}

// Window is one time window of a schedule.
type Window struct {
	Position        int     `json:"position" db:"position" readOnly:"true"`
	DaysMask        int     `json:"daysMask" db:"days_mask" minimum:"1" maximum:"127" doc:"bit 0 = Monday"`
	Start           string  `json:"start" db:"start_local" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$"`
	End             string  `json:"end" db:"end_local" pattern:"^(([01][0-9]|2[0-3]):[0-5][0-9]|24:00)$"`
	Mode            string  `json:"mode" db:"mode" enum:"unlimited,time_limited,no_access"`
	LimitMinutes    int     `json:"limitMinutes" db:"limit_minutes" minimum:"0" maximum:"1440"`
	EarningAllowed  bool    `json:"earningAllowed" db:"earning_allowed" doc:"Can earn time with questions (unlimited and time_limited); earned time goes to the bank"`
	EarningID       *string `json:"earningId,omitempty" db:"earning_id"`
	AllowBank       bool    `json:"allowBank" db:"allow_bank" doc:"Banked time may be spent (time_limited only)"`
	LockStatusBar   bool    `json:"lockStatusBar" db:"lock_status_bar" doc:"no_access only"`
	SoftwareGroupID *string `json:"softwareGroupId,omitempty" db:"software_group_id" doc:"Apps allowed during no_access"`
}

// HolidayLink is a holiday linked to a schedule.
type HolidayLink struct {
	Position  int    `json:"position" db:"position" readOnly:"true"`
	HolidayID string `json:"holidayId" db:"holiday_id"`
}

// Holiday is a date range that replaces a schedule's windows.
type Holiday struct {
	ID string `json:"id" db:"id" readOnly:"true"`
	entity.Meta
	StartDate string       `json:"startDate" db:"start_date" format:"date"`
	EndDate   string       `json:"endDate" db:"end_date" format:"date"`
	Behavior  string       `json:"behavior" db:"behavior" enum:"as_day,unlimited,no_access"`
	Weekday   int          `json:"weekday" db:"weekday" minimum:"0" maximum:"7" doc:"as_day: 1 = Monday ... 7 = Sunday; otherwise 0"`
	UsedBy    *crud.UsedBy `json:"usedBy,omitempty" readOnly:"true"`
}

// DomainGroup is a list of domains, typed in or fetched from a source URL.
type DomainGroup struct {
	ID string `json:"id" db:"id" readOnly:"true"`
	entity.Meta
	SourceURL       string        `json:"sourceUrl" db:"source_url" doc:"Self-updating list (https)"`
	SourceFormat    string        `json:"sourceFormat" db:"source_format" enum:"hosts,adblock,plain"`
	RefreshHours    int           `json:"refreshHours" db:"refresh_hours" minimum:"1" maximum:"720"`
	LastRefreshedAt *string       `json:"lastRefreshedAt,omitempty" db:"last_refreshed_at,ro" readOnly:"true"`
	LastError       string        `json:"lastError" db:"last_error,ro" readOnly:"true"`
	Domains         []DomainEntry `json:"domains" child:"domain_group_entry,group_id"`
	UsedBy          *crud.UsedBy  `json:"usedBy,omitempty" readOnly:"true"`
}

// DomainEntry is one domain; it matches its subdomains too.
type DomainEntry struct {
	Domain     string `json:"domain" db:"domain" minLength:"1"`
	FromSource bool   `json:"fromSource" db:"from_source" readOnly:"true"`
}

// PhoneGroup is a list of phone numbers.
type PhoneGroup struct {
	ID string `json:"id" db:"id" readOnly:"true"`
	entity.Meta
	Numbers []PhoneEntry `json:"numbers" child:"phone_group_entry,group_id"`
	UsedBy  *crud.UsedBy `json:"usedBy,omitempty" readOnly:"true"`
}

// PhoneEntry is one number (matched on its last 10 digits).
type PhoneEntry struct {
	Number string `json:"number" db:"number" minLength:"1"`
	Label  string `json:"label" db:"label"`
}

// Place is a circle on the map for arrive/leave alerts.
type Place struct {
	ID string `json:"id" db:"id" readOnly:"true"`
	entity.Meta
	Address string       `json:"address" db:"address"`
	Lat     float64      `json:"lat" db:"lat" minimum:"-90" maximum:"90"`
	Lon     float64      `json:"lon" db:"lon" minimum:"-180" maximum:"180"`
	RadiusM int          `json:"radiusM" db:"radius_m" minimum:"50" maximum:"5000"`
	UsedBy  *crud.UsedBy `json:"usedBy,omitempty" readOnly:"true"`
}

// Game is a built-in, native or custom game. Built-in games are seeded.
type Game struct {
	ID string `json:"id" db:"id" readOnly:"true"`
	entity.Meta
	Type      string `json:"type" db:"type,ro" readOnly:"true"`
	Key       string `json:"key" db:"key,ro" readOnly:"true"`
	Category  string `json:"category" db:"category,ro" readOnly:"true"`
	GradeMin  int    `json:"gradeMin" db:"grade_min,ro" readOnly:"true" doc:"-1 = JK, 0 = SK"`
	GradeMax  int    `json:"gradeMax" db:"grade_max,ro" readOnly:"true"`
	Arcade    bool   `json:"arcade" db:"arcade,ro" readOnly:"true" doc:"Made for fun, not for learning"`
	FreeSkips bool   `json:"freeSkips" db:"free_skips" doc:"Skipping this game costs none of an earning profile's skips"`
	// Settings hold only the values that differ from the game's own defaults.
	Settings       map[string]any       `json:"settings,omitempty" db:"settings_json,json" doc:"Custom games: field key to value; a field left out has the game's default"`
	SettingsSchema []games.SettingField `json:"settingsSchema,omitempty" readOnly:"true" doc:"Custom games: the fields the newest version offers"`
	UsedBy         *crud.UsedBy         `json:"usedBy,omitempty" readOnly:"true"`
}

// GameGroup is an ordered set of games.
type GameGroup struct {
	ID string `json:"id" db:"id" readOnly:"true"`
	entity.Meta
	// Games that are new to the server join the group; new versions of a game change nothing.
	AutoAddArcade    bool         `json:"autoAddArcade" db:"auto_add_arcade" required:"false" doc:"Arcade games that are new to the server join the group"`
	AutoAddEducation bool         `json:"autoAddEducation" db:"auto_add_education" required:"false" doc:"Learning games that are new to the server join the group"`
	Games            []GameMember `json:"games" child:"game_group_member,group_id,order=position"`
	UsedBy           *crud.UsedBy `json:"usedBy,omitempty" readOnly:"true"`
}

// GameMember is one game of a group.
type GameMember struct {
	Position int    `json:"position" db:"position" readOnly:"true"`
	GameID   string `json:"gameId" db:"game_id"`
}

// Earning says how questions pay into the bank.
type Earning struct {
	ID string `json:"id" db:"id" readOnly:"true"`
	entity.Meta
	SecondsPerCorrect   int           `json:"secondsPerCorrect" db:"seconds_per_correct" minimum:"15" maximum:"3600" multipleOf:"15"`
	MaxMinutesPerWindow int           `json:"maxMinutesPerWindow" db:"max_minutes_per_window" minimum:"1" maximum:"600"`
	Skips               int           `json:"skips" db:"skips" minimum:"0" maximum:"50"`
	SkipWindowMinutes   int           `json:"skipWindowMinutes" db:"skip_window_minutes" minimum:"1" maximum:"1440"`
	MinSeconds          int           `json:"minSeconds" db:"min_seconds" minimum:"0" maximum:"120"`
	Bankable            bool          `json:"bankable" db:"bankable"`
	ArcadeToLearning    bool          `json:"arcadeToLearning" db:"arcade_to_learning"`
	RepeatPenaltyPct    int           `json:"repeatPenaltyPct" db:"repeat_penalty_pct" minimum:"0" maximum:"90" doc:"Each time a game comes up in a window it gets this much less likely, down to a tenth of its weight; 0 is off"`
	RepeatForgetAfter   int           `json:"repeatForgetAfter" db:"repeat_forget_after" minimum:"1" maximum:"100" doc:"Questions without the game after which it is as likely as before"`
	Items               []EarningItem `json:"items" child:"earning_item,earning_id,order=position"`
	UsedBy              *crud.UsedBy  `json:"usedBy,omitempty" readOnly:"true"`
}

// EarningItem is a game or game group in the earning mix.
type EarningItem struct {
	Position    int     `json:"position" db:"position" readOnly:"true"`
	GameID      *string `json:"gameId,omitempty" db:"game_id"`
	GameGroupID *string `json:"gameGroupId,omitempty" db:"game_group_id"`
	// What it changes. A game's own entry decides before all groups, and the groups from top to bottom.
	Weight            *int `json:"weight,omitempty" db:"weight" minimum:"1" maximum:"10" doc:"How often it comes up compared with the others; left out, the next entry with the game decides, and 1 when none does"`
	GradeOffset       *int `json:"gradeOffset,omitempty" db:"grade_offset" minimum:"-2" maximum:"2" doc:"Grades easier or harder than the child's; left out, the next entry with the game decides, and 0 when none does"`
	TimeMultiplierPct *int `json:"timeMultiplierPct,omitempty" db:"time_multiplier_pct" minimum:"25" maximum:"1000" multipleOf:"25" doc:"Makes a right answer worth more or less than the profile's time; left out, the next entry with the game decides, and 100 when none does"`
}

// EarningMixRequest is a list of games and game groups to work out.
type EarningMixRequest struct {
	Items []EarningItem `json:"items"`
}

// Chore is a task children tick off for a reward.
type Chore struct {
	ID string `json:"id" db:"id" readOnly:"true"`
	entity.Meta
	RewardSeconds int          `json:"rewardSeconds" db:"reward_seconds" minimum:"15" maximum:"14400" multipleOf:"15"`
	Days          int          `json:"days" db:"days" minimum:"0" maximum:"127" doc:"bit 0 = Monday"`
	Kind          string       `json:"kind" db:"kind" enum:"repeat,once"`
	ExpiresAt     *string      `json:"expiresAt,omitempty" db:"expires_at"`
	Children      []ChildLink  `json:"children" child:"chore_child,chore_id"`
	UsedBy        *crud.UsedBy `json:"usedBy,omitempty" readOnly:"true"`
}

// ChildLink names a child.
type ChildLink struct {
	ChildID string `json:"childId" db:"child_id"`
}

// DeviceLink names a device.
type DeviceLink struct {
	DeviceID string `json:"deviceId" db:"device_id"`
}

// User is a parent or other adult. Users are created with POST /users/builtin
// or at first sign-in.
type User struct {
	ID string `json:"id" db:"id" readOnly:"true"`
	entity.Meta
	Username    string       `json:"username" db:"username,ro" readOnly:"true"`
	Email       string       `json:"email" db:"email"`
	IsAdmin     bool         `json:"isAdmin" db:"is_admin" doc:"Application administrator: bypasses every permission"`
	Disabled    bool         `json:"disabled" db:"disabled"`
	SecondStep  bool         `json:"secondStep" db:"second_step,ro" readOnly:"true" doc:"Signing in with the password also takes a code or a passkey"`
	LastLoginAt *string      `json:"lastLoginAt,omitempty" db:"last_login_at,ro" readOnly:"true"`
	Groups      []GroupLink  `json:"groups" child:"user_group,user_id,order=position" doc:"Checked in order; first allow or deny wins"`
	UsedBy      *crud.UsedBy `json:"usedBy,omitempty" readOnly:"true"`
}

// GroupLink names a permission group.
type GroupLink struct {
	Position int    `json:"position" db:"position" readOnly:"true"`
	GroupID  string `json:"groupId" db:"group_id"`
}

// Group is a permission group.
type Group struct {
	ID string `json:"id" db:"id" readOnly:"true"`
	entity.Meta
	IdpClaim string       `json:"idpClaim" db:"idp_claim" doc:"Members are synced from this IdP group claim at each sign-in"`
	Rules    []GroupRule  `json:"rules" child:"perm_group_rule,group_id"`
	Children []ChildLink  `json:"children" child:"group_child,group_id" doc:"The children that the group's child permissions are about; members see only these"`
	Devices  []DeviceLink `json:"devices" child:"group_device,group_id" doc:"The devices that the group's device permissions are about; members see only these"`
	UsedBy   *crud.UsedBy `json:"usedBy,omitempty" readOnly:"true"`
}

// GroupRule allows or denies one permission. What a group has no rule for is unset: the
// person's next group decides.
type GroupRule struct {
	Permission string `json:"permission" db:"permission"`
	Effect     string `json:"effect" db:"effect" enum:"allow,deny"`
}
