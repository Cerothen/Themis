package rules

import (
	"github.com/Cerothen/themis/server/internal/games"

	"context"
	"slices"
	"time"

	"github.com/Cerothen/themis/server/internal/ids"
)

// The bundle types mirror agents/android/domain Rules.kt field for field.

type bundleWindow struct {
	Days          int    `json:"days"`
	Start         string `json:"start"`
	End           string `json:"end"`
	Mode          string `json:"mode"`
	LimitMinutes  int    `json:"limit_minutes"`
	Scope         string `json:"scope"`
	GroupID       string `json:"group_id,omitempty"`
	AllowEarning  bool   `json:"allow_earning"`
	AllowBank     bool   `json:"allow_bank"`
	LockStatusBar bool   `json:"lock_status_bar"`
}

func fromAPI(w Window) bundleWindow {
	scope := w.Scope
	if scope == "" {
		scope = "device"
	}
	group := w.GroupID
	if scope != "group" {
		group = ""
	}
	return bundleWindow{w.Days, w.Start, w.End, w.Mode, w.LimitMinutes, scope, group, w.AllowEarning, w.AllowBank, w.LockStatusBar}
}

func (b bundleWindow) api() Window {
	return Window{b.Days, b.Start, b.End, b.Mode, b.LimitMinutes, b.Scope, b.GroupID, b.AllowEarning, b.AllowBank, b.LockStatusBar}
}

type bundleSchedule struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Priority int            `json:"priority"`
	Enabled  bool           `json:"enabled"`
	Windows  []bundleWindow `json:"windows"`
}

type bundleGroup struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Packages []string `json:"packages"`
}

type bundleChild struct {
	ID             string                  `json:"id"`
	Name           string                  `json:"name"`
	Schedules      []bundleSchedule        `json:"schedules"`
	AlwaysAllowed  []string                `json:"always_allowed"`
	AlwaysBlocked  []string                `json:"always_blocked" doc:"Never allowed for this child; essential apps still run"`
	BlockedDomains []string                `json:"blocked_domains"`
	AllowedDomains []string                `json:"allowed_domains"`
	AppLimits      []bundleAppLimit        `json:"app_limits"`
	DayExceptions  []bundleDayEx           `json:"day_exceptions" doc:"Every child's, then this child's (a later one wins)"`
	Chores         []bundleChore           `json:"chores"`
	CredentialKind string                  `json:"credential_kind"`
	Avatar         string                  `json:"avatar,omitempty" doc:"Profile picture hash; GET /api/device/v1/children/{id}/avatar"`
	CredentialHash string                  `json:"credential_hash,omitempty"`
	Earning        *bundleEarning          `json:"earning"`
	CustomGames    []games.BundleChildGame `json:"custom_games" doc:"Custom games in this child's earning mix (weight above 0)"`
	TempWindows    []bundleTempWindow      `json:"temp_windows" doc:"Temporary windows that ended less than a day ago or later; while one runs it beats every schedule"`
	Calls          *bundleCalls            `json:"calls" doc:"Call rules: everyone's or the child's own, numbers from both lists"`
	Accessibility  bundleAccessibility     `json:"accessibility" doc:"Passed to games as accessibilityPrefs"`
}

type bundleAccessibility struct {
	ReducedMotion  bool `json:"reduced_motion"`
	ColorblindMode bool `json:"colorblind_mode"`
	HighContrast   bool `json:"high_contrast"`
}

type bundleChore struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Seconds int    `json:"seconds"`
	Days    []int  `json:"days" doc:"1 = Monday ... 7 = Sunday; empty = every day"`
}

type bundleDayEx struct {
	Start   string `json:"start"`
	End     string `json:"end"`
	Kind    string `json:"kind"`
	Weekday int    `json:"weekday,omitempty"`
	Name    string `json:"name,omitempty"`
}

type bundleAppLimit struct {
	Package string `json:"package,omitempty"`
	GroupID string `json:"group_id,omitempty"`
	Minutes int    `json:"minutes"`
}

type bundleNetwork struct {
	DNSFilter bool   `json:"dns_filter"`
	Lockdown  bool   `json:"lockdown"`
	WireGuard string `json:"wireguard,omitempty" doc:"wg-quick text of the tunnel to run, when on"`
}

// Bundle is everything a device needs to enforce offline.
type Bundle struct {
	Revision        int64                 `json:"revision"`
	AlwaysAllowed   []string              `json:"always_allowed"`
	AlwaysBlocked   []string              `json:"always_blocked"`
	BlockedDomains  []string              `json:"blocked_domains" doc:"DNS filter: blocked for every child, with subdomains"`
	AllowedDomains  []string              `json:"allowed_domains" doc:"DNS filter: allowed for every child; wins over blocked"`
	Network         bundleNetwork         `json:"network"`
	AppGroups       []bundleGroup         `json:"app_groups"`
	Children        []bundleChild         `json:"children"`
	DefaultChildID  string                `json:"default_child_id,omitempty"`
	LoginMode       string                `json:"login_mode"`
	OverridePinHash string                `json:"override_pin_hash"`
	GameGrades      []bundleGameGrade     `json:"game_grades" doc:"Earning controls per game and grade that differ from the defaults"`
	CustomGames     []games.BundlePackage `json:"custom_games" doc:"Custom game packages the children here use; download, check package_hash, unpack"`
}

// Bundle builds the rules bundle for one device.
func (s *Service) Bundle(ctx context.Context, deviceID string) (*Bundle, error) {
	// Make sure the PIN exists first: creating it bumps the revision.
	pinHash, err := s.pinHash(ctx, deviceID)
	if err != nil {
		return nil, err
	}
	rev, err := s.Revision(ctx)
	if err != nil {
		return nil, err
	}
	asg, err := s.Assignment(ctx, deviceID)
	if err != nil {
		return nil, err
	}
	children, err := s.Children(ctx)
	if err != nil {
		return nil, err
	}
	schedules, err := s.Schedules(ctx, "")
	if err != nil {
		return nil, err
	}
	groups, err := s.Groups(ctx)
	if err != nil {
		return nil, err
	}
	global, err := s.AlwaysAllowed(ctx, "")
	if err != nil {
		return nil, err
	}
	globalBlocked, err := s.AlwaysBlocked(ctx, "")
	if err != nil {
		return nil, err
	}
	domains, err := s.DomainRulesFor(ctx, "")
	if err != nil {
		return nil, err
	}
	network, err := s.Network(ctx, deviceID, true)
	if err != nil {
		return nil, err
	}
	creds, err := s.credentialHashes(ctx)
	if err != nil {
		return nil, err
	}
	b := &Bundle{Revision: rev, AlwaysAllowed: global, AlwaysBlocked: globalBlocked, BlockedDomains: domains.Blocked, AllowedDomains: domains.Allowed,
		Network: bundleNetwork{DNSFilter: network.DNSFilter, Lockdown: network.Lockdown, WireGuard: wgIf(network)}, AppGroups: []bundleGroup{}, Children: []bundleChild{},
		DefaultChildID: asg.DefaultChildID, LoginMode: asg.LoginMode, OverridePinHash: pinHash}
	if b.GameGrades, err = s.bundleGameGrades(ctx); err != nil {
		return nil, err
	}
	included := map[string]bool{}
	for _, c := range children {
		if len(asg.ChildIDs) > 0 && !slices.Contains(asg.ChildIDs, c.ID) && c.ID != asg.DefaultChildID {
			continue
		}
		included[c.ID] = true
		aa, err := s.AlwaysAllowed(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		ab, err := s.AlwaysBlocked(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		cd, err := s.DomainRulesFor(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		exs, err := s.DayExceptions(ctx, One(c.ID), time.Now().AddDate(0, 0, -2).Format("2006-01-02"))
		if err != nil {
			return nil, err
		}
		slices.SortStableFunc(exs, func(a, b DayException) int { return cmpBool(a.ChildID != "", b.ChildID != "") })
		bex := make([]bundleDayEx, len(exs))
		for i, e := range exs {
			bex[i] = bundleDayEx{Start: e.Start, End: e.End, Kind: e.Kind, Weekday: e.Weekday, Name: e.Name}
		}
		limits, err := s.EffectiveAppLimits(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		bl := make([]bundleAppLimit, len(limits))
		for i, l := range limits {
			bl[i] = bundleAppLimit{Package: l.Package, GroupID: l.GroupID, Minutes: l.Minutes}
		}
		chores, err := s.Chores(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		bch := make([]bundleChore, len(chores))
		for i, ch := range chores {
			bch[i] = bundleChore{ID: ch.ID, Name: ch.Name, Seconds: int(ch.Minutes * 60), Days: ch.Days}
		}
		temps, err := s.bundleTempWindows(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		calls, err := s.bundleCalls(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		earn, err := s.Earning(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		bc := bundleChild{Chores: bch, ID: c.ID, Name: c.Name, Schedules: []bundleSchedule{}, AlwaysAllowed: aa, AlwaysBlocked: ab, BlockedDomains: cd.Blocked, AllowedDomains: cd.Allowed, AppLimits: bl, DayExceptions: bex, CredentialKind: c.CredentialKind, Avatar: c.Avatar,
			CredentialHash: creds[c.ID], Earning: toBundleEarning(c.Grade, earn), TempWindows: temps, Calls: calls,
			Accessibility: bundleAccessibility{c.ReducedMotion, c.ColorblindMode, c.HighContrast}}
		for _, sc := range schedules {
			if !slices.Contains(sc.ChildIDs, c.ID) {
				continue
			}
			bs := bundleSchedule{ID: sc.ID, Name: sc.Name, Priority: sc.Priority, Enabled: sc.Enabled, Windows: make([]bundleWindow, len(sc.Windows))}
			for i, w := range sc.Windows {
				bs.Windows[i] = fromAPI(w)
			}
			bc.Schedules = append(bc.Schedules, bs)
		}
		b.Children = append(b.Children, bc)
	}
	for _, g := range groups {
		if g.ChildID == "" || included[g.ChildID] {
			b.AppGroups = append(b.AppGroups, bundleGroup{g.ID, g.Name, g.Packages})
		}
	}
	b.CustomGames = []games.BundlePackage{}
	if s.Games != nil {
		ids := make([]string, len(b.Children))
		for i, c := range b.Children {
			ids[i] = c.ID
		}
		mix := map[string]map[string]int{}
		for _, c := range b.Children {
			if c.Earning != nil {
				mix[c.ID] = c.Earning.QuestionTypes
			}
		}
		pkgs, per, err := s.Games.Bundle(ctx, ids, func(child, game string) int { return mix[child][CustomPrefix+game] })
		if err != nil {
			return nil, err
		}
		b.CustomGames = pkgs
		for i := range b.Children {
			b.Children[i].CustomGames = per[b.Children[i].ID]
		}
	}
	for i := range b.Children {
		if b.Children[i].CustomGames == nil {
			b.Children[i].CustomGames = []games.BundleChildGame{}
		}
	}
	return b, nil
}

// LedgerEntry is one time change reported by a device (snake_case like the bundle).
type LedgerEntry struct {
	Kind       string  `json:"kind" enum:"used,earned,banked,bank_spent,granted,expired,taken"`
	Seconds    int64   `json:"seconds" minimum:"0"`
	Ref        *string `json:"ref,omitempty" doc:"Occurrence ref <schedule_id>/<window_index>/<start_date>"`
	ChildID    string  `json:"child_id"`
	DeviceID   string  `json:"device_id,omitempty" doc:"Ignored; the authenticated device is used"`
	DeviceSeq  int64   `json:"device_seq"`
	OccurredAt string  `json:"occurred_at" format:"date-time"`
}

// AddLedger stores entries from a device, skipping ones already stored (same device_seq).
// Returns how many were new.
func (s *Service) AddLedger(ctx context.Context, deviceID string, entries []LedgerEntry) (int, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	n := 0
	for _, e := range entries {
		// A window is banked once per child, whichever device saw it end first.
		if e.Kind == "banked" && e.Ref != nil {
			var dup bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM time_ledger WHERE child_id = ? AND window_ref = ? AND kind = 'banked' AND device_id IS NOT ?)`,
				e.ChildID, *e.Ref, deviceID).Scan(&dup); err != nil {
				return 0, err
			}
			if dup {
				continue
			}
		}
		t, err := time.Parse(time.RFC3339Nano, e.OccurredAt)
		if err != nil {
			return 0, invalid("occurred_at %q", e.OccurredAt)
		}
		// Entries for a child that has since been deleted are dropped.
		res, err := tx.ExecContext(ctx, `INSERT INTO time_ledger (id, child_id, device_id, kind, seconds, window_ref, occurred_at, device_seq)
			SELECT ?, ?, ?, ?, ?, ?, ?, ? WHERE EXISTS (SELECT 1 FROM child WHERE id = ?)
			ON CONFLICT (device_id, device_seq) DO NOTHING`,
			ids.New(), e.ChildID, deviceID, e.Kind, e.Seconds, e.Ref, t.UTC().Format("2006-01-02T15:04:05.000Z"), e.DeviceSeq, e.ChildID)
		if err != nil {
			return 0, err
		}
		if k, _ := res.RowsAffected(); k > 0 {
			n++
		}
	}
	return n, tx.Commit()
}

func wgIf(n *DeviceNetwork) string {
	if !n.WireGuard {
		return ""
	}
	return n.WireGuardConfig
}

func cmpBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case !a:
		return -1
	}
	return 1
}
