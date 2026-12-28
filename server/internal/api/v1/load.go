package v1

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/games"
	"github.com/Cerothen/themis/server/internal/policy"
	"github.com/Cerothen/themis/server/internal/seal"
)

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// LoadPolicies reads every policy.
func LoadPolicies(ctx context.Context, q entity.Querier) (map[string]policy.Policy, error) {
	list, err := crud.List[Policy](ctx, q, "policy", "")
	if err != nil {
		return nil, err
	}
	out := make(map[string]policy.Policy, len(list))
	for _, p := range list {
		pp := policy.Policy{ID: p.ID, Name: p.Name, Kind: p.Kind, OS: deref(p.OS), IsDefault: p.IsDefault, Settings: p.Settings, Triggers: p.Triggers}
		for _, it := range p.Items {
			ref := deref(it.SoftwareGroupID) + deref(it.HardwareGroupID) + deref(it.WifiGroupID) + deref(it.ScheduleID) +
				deref(it.DomainGroupID) + deref(it.PhoneGroupID) + deref(it.PlaceID)
			pp.Items = append(pp.Items, policy.Item{Kind: it.Kind, Ref: ref, Action: it.Action, LimitMinutes: it.LimitMinutes})
		}
		out[p.ID] = pp
	}
	return out, nil
}

// LoadLibrary reads every building block. Wi-Fi passwords are unsealed only
// when withSecrets (bundles for devices), never for previews.
func LoadLibrary(ctx context.Context, q entity.Querier, s *seal.Sealer, withSecrets bool) (policy.Library, error) {
	var lib policy.Library
	var err error
	sw, err := crud.List[SoftwareGroup](ctx, q, "software_group", "")
	if err != nil {
		return lib, err
	}
	lib.Software = map[string]policy.SoftwareGroup{}
	for _, g := range sw {
		x := policy.SoftwareGroup{ID: g.ID, Name: g.Name, OS: g.OS}
		for _, p := range g.Packages {
			x.Packages = append(x.Packages, p.PackageName)
		}
		lib.Software[g.ID] = x
	}
	hw, err := crud.List[HardwareGroup](ctx, q, "hardware_group", "")
	if err != nil {
		return lib, err
	}
	lib.Hardware = map[string]policy.HardwareGroup{}
	for _, g := range hw {
		x := policy.HardwareGroup{ID: g.ID, Name: g.Name, OS: g.OS}
		for _, f := range g.Features {
			x.Features = append(x.Features, policy.HardwareFeature{ID: f.FeatureID, Action: f.Action})
		}
		lib.Hardware[g.ID] = x
	}
	wf, err := crud.List[WifiGroup](ctx, q, "wifi_group", "")
	if err != nil {
		return lib, err
	}
	lib.Wifi = map[string]policy.WifiGroup{}
	for _, g := range wf {
		x := policy.WifiGroup{ID: g.ID, Name: g.Name}
		for _, n := range g.Networks {
			w := policy.WifiNetwork{SSID: n.SSID, Action: n.Action, Security: n.Security, Hidden: n.Hidden, AutoJoin: n.AutoJoin}
			if withSecrets && len(n.Sealed) > 0 && s != nil {
				if b, err := s.Open(n.Sealed); err == nil {
					w.Password = string(b)
				}
			}
			x.Networks = append(x.Networks, w)
		}
		lib.Wifi[g.ID] = x
	}
	sc, err := crud.List[Schedule](ctx, q, "schedule", "")
	if err != nil {
		return lib, err
	}
	lib.Schedules = map[string]policy.Schedule{}
	for _, g := range sc {
		x := policy.Schedule{ID: g.ID, Name: g.Name}
		for _, w := range g.Windows {
			x.Windows = append(x.Windows, policy.Window{Days: w.DaysMask, Start: w.Start, End: w.End, Mode: w.Mode, LimitMinutes: w.LimitMinutes,
				EarningAllowed: w.EarningAllowed, EarningID: deref(w.EarningID), AllowBank: w.AllowBank, LockStatusBar: w.LockStatusBar, SoftwareGroup: deref(w.SoftwareGroupID)})
		}
		for _, h := range g.Holidays {
			x.Holidays = append(x.Holidays, h.HolidayID)
		}
		lib.Schedules[g.ID] = x
	}
	hd, err := crud.List[Holiday](ctx, q, "holiday", "")
	if err != nil {
		return lib, err
	}
	lib.Holidays = map[string]policy.Holiday{}
	for _, h := range hd {
		lib.Holidays[h.ID] = policy.Holiday{ID: h.ID, Name: h.Name, StartDate: h.StartDate, EndDate: h.EndDate, Behavior: h.Behavior, Weekday: h.Weekday}
	}
	dg, err := crud.List[DomainGroup](ctx, q, "domain_group", "")
	if err != nil {
		return lib, err
	}
	lib.Domains = map[string]policy.DomainGroup{}
	for _, g := range dg {
		x := policy.DomainGroup{ID: g.ID, Name: g.Name}
		for _, d := range g.Domains {
			x.Domains = append(x.Domains, d.Domain)
		}
		var hash string
		if err := q.QueryRowContext(ctx, `SELECT source_hash FROM domain_group WHERE id = ? AND source_url <> ''`, g.ID).Scan(&hash); err == nil && hash != "" {
			x.Lists = []string{hash}
		}
		lib.Domains[g.ID] = x
	}
	pg, err := crud.List[PhoneGroup](ctx, q, "phone_group", "")
	if err != nil {
		return lib, err
	}
	lib.Phones = map[string]policy.PhoneGroup{}
	for _, g := range pg {
		x := policy.PhoneGroup{ID: g.ID, Name: g.Name}
		for _, n := range g.Numbers {
			x.Numbers = append(x.Numbers, n.Number)
		}
		lib.Phones[g.ID] = x
	}
	pl, err := crud.List[Place](ctx, q, "place", "")
	if err != nil {
		return lib, err
	}
	lib.Places = map[string]policy.Place{}
	for _, p := range pl {
		lib.Places[p.ID] = policy.Place{ID: p.ID, Name: p.Name, Lat: p.Lat, Lon: p.Lon, RadiusM: p.RadiusM}
	}
	er, err := crud.List[Earning](ctx, q, "earning", "")
	if err != nil {
		return lib, err
	}
	lib.Earnings = map[string]policy.Earning{}
	for _, e := range er {
		x := policy.Earning{ID: e.ID, Name: e.Name, SecondsPerCorrect: e.SecondsPerCorrect, MaxMinutesPerWindow: e.MaxMinutesPerWindow, Skips: e.Skips,
			SkipWindowMinutes: e.SkipWindowMinutes, MinSeconds: e.MinSeconds, Bankable: e.Bankable, ArcadeToLearning: e.ArcadeToLearning,
			RepeatPenaltyPct: e.RepeatPenaltyPct, RepeatForgetAfter: e.RepeatForgetAfter}
		x.Items = earningItems(e.Items)
		lib.Earnings[e.ID] = x
	}
	return lib, loadGames(ctx, q, &lib)
}

func earningItems(items []EarningItem) []policy.EarningItem {
	var out []policy.EarningItem
	for _, it := range items {
		out = append(out, policy.EarningItem{GameID: deref(it.GameID), GameGroupID: deref(it.GameGroupID), Weight: it.Weight, GradeOffset: it.GradeOffset, TimeMultiplierPct: it.TimeMultiplierPct})
	}
	return out
}

// loadGames reads the games and game groups into lib.
func loadGames(ctx context.Context, q entity.Querier, lib *policy.Library) error {
	gm, err := crud.List[Game](ctx, q, "game", "")
	if err != nil {
		return err
	}
	lib.Games = map[string]policy.Game{}
	for _, g := range gm {
		lib.Games[g.ID] = policy.Game{ID: g.ID, Key: g.Key, Name: g.Name, Type: g.Type, GradeMin: g.GradeMin, GradeMax: g.GradeMax, Arcade: g.Arcade}
	}
	gg, err := crud.List[GameGroup](ctx, q, "game_group", "")
	if err != nil {
		return err
	}
	lib.GameGroups = map[string]policy.GameGroup{}
	for _, g := range gg {
		x := policy.GameGroup{ID: g.ID, Name: g.Name}
		for _, m := range g.Games {
			x.Games = append(x.Games, m.GameID)
		}
		lib.GameGroups[g.ID] = x
	}
	return nil
}

func linkedPolicies(ctx context.Context, q entity.Querier, col, id string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT policy_id FROM policy_link WHERE `+col+` = ? ORDER BY position`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// LoadChild reads a child for resolution.
func LoadChild(ctx context.Context, q entity.Querier, id string) (*policy.Child, error) {
	c, err := crud.Get[Child](ctx, q, "child", id)
	if err != nil {
		return nil, err
	}
	pc := &policy.Child{ID: c.ID, Name: c.Name, Grade: c.Grade, EarningOverride: deref(c.EarningOverrideID)}
	for _, a := range c.Arcade {
		pc.Arcade = append(pc.Arcade, policy.ArcadeEntry{GameID: deref(a.GameID), GameGroupID: deref(a.GameGroupID)})
	}
	pc.Policies, err = linkedPolicies(ctx, q, "child_id", id)
	return pc, err
}

// rootDevice is the device whose policies and PIN apply: a user account has those of its device.
func rootDevice(d *Device) string {
	if d.ParentID != nil {
		return *d.ParentID
	}
	return d.ID
}

// LoadDevice reads a device and what it reported about its capabilities.
func LoadDevice(ctx context.Context, q entity.Querier, id string) (policy.Device, policy.DeviceCaps, error) {
	d, err := crud.Get[Device](ctx, q, "device", id)
	if err != nil {
		return policy.Device{}, policy.DeviceCaps{}, err
	}
	pd := policy.Device{ID: d.ID, OS: d.OS, Timezone: d.Timezone, SDK: d.SDK, Tier: d.ControlTier, Agent: d.AgentVersion}
	if pd.Policies, err = linkedPolicies(ctx, q, "device_id", rootDevice(d)); err != nil {
		return pd, policy.DeviceCaps{}, err
	}
	caps := policy.DeviceCaps{OS: d.OS, SDK: d.SDK, Tier: d.ControlTier, Reported: map[string]policy.Capability{}}
	rows, err := q.QueryContext(ctx, `SELECT feature_id, available, reason FROM device_capability WHERE device_id = ?`, id)
	if err != nil {
		return pd, caps, err
	}
	defer rows.Close()
	for rows.Next() {
		var f string
		var c policy.Capability
		if err := rows.Scan(&f, &c.Available, &c.Reason); err != nil {
			return pd, caps, err
		}
		caps.Reported[f] = c
	}
	return pd, caps, rows.Err()
}

// LoadTemp reads a child's temporary windows of now and the last day, the one started last first.
// Granted time can outlast one that ended.
func LoadTemp(ctx context.Context, q entity.Querier, childID string, now time.Time) ([]policy.TempWindow, error) {
	return loadTemp(ctx, q, childID, now.AddDate(0, 0, -1), "AND stopped = 0")
}

func loadTemp(ctx context.Context, q entity.Querier, childID string, since time.Time, and string) ([]policy.TempWindow, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, mode, limit_minutes, earning_allowed, allow_bank, starts_at, ends_at, stopped FROM temp_window
		WHERE child_id = ? AND ends_at > ? `+and+` ORDER BY starts_at DESC, id DESC`, childID, entity.Timestamp(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []policy.TempWindow
	for rows.Next() {
		var t policy.TempWindow
		var s, e string
		if err := rows.Scan(&t.ID, &t.Mode, &t.LimitMinutes, &t.EarningAllowed, &t.AllowBank, &s, &e, &t.Stopped); err != nil {
			return nil, err
		}
		t.Starts, _ = time.Parse(time.RFC3339, s)
		t.Ends, _ = time.Parse(time.RFC3339, e)
		out = append(out, t)
	}
	return out, rows.Err()
}

// StartTemp records a temporary window. A child has one at a time: those that overlap it end for
// good, so none comes back when the new one is over. One that starts later leaves the time before
// it alone.
func StartTemp(ctx context.Context, db *sql.DB, childID string, t TempWindow, now time.Time) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	later := t.StartsAt > entity.Timestamp(now.Add(time.Minute)) // the browser's clock may be a little ahead
	if _, err := tx.ExecContext(ctx, `UPDATE temp_window SET ends_at = ?, stopped = ? WHERE child_id = ? AND starts_at < ? AND ends_at > ?`,
		t.StartsAt, !later, childID, t.StartsAt, t.StartsAt); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM temp_window WHERE child_id = ? AND starts_at < ? AND ends_at > ?`, childID, t.EndsAt, t.StartsAt); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO temp_window (id, child_id, mode, limit_minutes, earning_allowed, allow_bank, starts_at, ends_at, created_by, device_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, t.ID, childID, t.Mode, t.LimitMinutes, t.EarningAllowed, t.AllowBank, t.StartsAt, t.EndsAt, t.CreatedBy, t.DeviceID); err != nil {
		return err
	}
	return tx.Commit()
}

// EndTemp ends a temporary window of one of the children now, and time granted in it if it is over
// already. It reports whether there was such a window. One that began is kept, because time used in it
// counts in other windows.
func EndTemp(ctx context.Context, db *sql.DB, id string, children []string, now time.Time) (bool, error) {
	kids, err := json.Marshal(children)
	if err != nil {
		return false, err
	}
	const which = ` WHERE id = ? AND child_id IN (SELECT value FROM json_each(?)) AND starts_at `
	at := entity.Timestamp(now)
	stopped, err := db.ExecContext(ctx, `UPDATE temp_window SET ends_at = min(ends_at, ?), stopped = 1`+which+`< ?`, at, id, string(kids), at)
	if err != nil {
		return false, err
	}
	gone, err := db.ExecContext(ctx, `DELETE FROM temp_window`+which+`>= ?`, id, string(kids), at)
	if err != nil {
		return false, err
	}
	a, _ := stopped.RowsAffected()
	b, _ := gone.RowsAffected()
	return a+b > 0, nil
}

// AddDeviceTemp records a temporary window started on a device, which may have been offline since
// then. One started later has already replaced it, so it only lasted until that began. It reports
// whether the window is new.
func AddDeviceTemp(ctx context.Context, db *sql.DB, childID string, t TempWindow, now time.Time) (bool, error) {
	var known bool
	var next sql.NullString
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM temp_window WHERE id = ?),
		(SELECT min(starts_at) FROM temp_window WHERE child_id = ? AND starts_at > ? AND starts_at < ?)`, t.ID, childID, t.StartsAt, t.EndsAt).Scan(&known, &next); err != nil || known {
		return false, err
	}
	if next.Valid {
		t.EndsAt = next.String
	}
	err := StartTemp(ctx, db, childID, t, now)
	return err == nil, err
}

// activePolicies are the policies whose triggers were met when the device last reported.
func activePolicies(ctx context.Context, q entity.Querier, deviceID string) (map[string]bool, error) {
	var raw string
	err := q.QueryRowContext(ctx, `SELECT active_policies FROM device_now WHERE device_id = ?`, deviceID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	var ids []string
	if err == nil {
		err = json.Unmarshal([]byte(raw), &ids)
	}
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out, err
}

// LoadInput builds the resolution input for a device and (optionally) a child, with the policies
// whose triggers are met on the device now.
func LoadInput(ctx context.Context, q entity.Querier, s *seal.Sealer, deviceID, childID string, now time.Time, withSecrets bool) (policy.Input, policy.DeviceCaps, error) {
	var in policy.Input
	var caps policy.DeviceCaps
	var err error
	if in.Policies, err = LoadPolicies(ctx, q); err != nil {
		return in, caps, err
	}
	if in.Library, err = LoadLibrary(ctx, q, s, withSecrets); err != nil {
		return in, caps, err
	}
	if in.Device, caps, err = LoadDevice(ctx, q, deviceID); err != nil {
		return in, caps, err
	}
	if childID != "" {
		if in.Child, err = LoadChild(ctx, q, childID); err != nil {
			return in, caps, err
		}
		if in.Temp, err = LoadTemp(ctx, q, childID, now); err != nil {
			return in, caps, err
		}
	}
	if in.Active, err = activePolicies(ctx, q, deviceID); err != nil {
		return in, caps, err
	}
	in.Now = now
	return in, caps, nil
}

// retentionDays is how long each kind of collected data is kept.
func retentionDays(ctx context.Context, q entity.Querier) (map[string]int, error) {
	out := map[string]int{}
	for _, k := range entity.DataKinds {
		out[k.ID] = k.DefaultDays
	}
	rows, err := q.QueryContext(ctx, `SELECT kind, days FROM retention`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out[k] = n
	}
	return out, rows.Err()
}

func loadAccounts(ctx context.Context, q entity.Querier, deviceID string, groups map[string]policy.SoftwareGroup) ([]policy.BundleAccount, error) {
	rows, err := q.QueryContext(ctx, `SELECT key, coalesce(child_id, ''), exempt, coalesce(software_group_id, '') FROM device_user WHERE device_id = ? ORDER BY key`, deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []policy.BundleAccount
	for rows.Next() {
		var a policy.BundleAccount
		var group string
		if err := rows.Scan(&a.Key, &a.ChildID, &a.Exempt, &group); err != nil {
			return nil, err
		}
		if g, ok := groups[group]; ok {
			a.OnlyApps = &policy.OnlyApps{ID: g.ID, Name: g.Name, Packages: append([]string{}, g.Packages...)}
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// LoadBundleInput gathers everything BuildBundle needs for a device.
func LoadBundleInput(ctx context.Context, q entity.Querier, s *seal.Sealer, deviceID string, now time.Time) (policy.BundleInput, error) {
	var bi policy.BundleInput
	base, caps, err := LoadInput(ctx, q, s, deviceID, "", now, true)
	if err != nil {
		return bi, err
	}
	bi.Base, bi.Caps = base, caps
	if err := q.QueryRowContext(ctx, `SELECT revision FROM rules_revision WHERE id = 1`).Scan(&bi.Revision); err != nil {
		return bi, err
	}
	var def sql.NullString
	err = q.QueryRowContext(ctx, `SELECT login_mode, default_child_id FROM device_assignment WHERE device_id = ?`, deviceID).Scan(&bi.LoginMode, &def)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return bi, err
	}
	if bi.LoginMode == "" {
		bi.LoginMode = "default_child"
	}
	bi.DefaultChildID = def.String
	_ = q.QueryRowContext(ctx, `SELECT pin_hash FROM device_override_pin WHERE device_id = (SELECT coalesce(parent_id, id) FROM device WHERE id = ?)`, deviceID).Scan(&bi.OverridePinHash)
	var only sql.NullString
	err = q.QueryRowContext(ctx, `SELECT u.software_group_id FROM device d JOIN device_user u ON u.device_id = coalesce(d.parent_id, d.id)
		AND iif(d.parent_id IS NULL, u.kind = 'main', u.key = d.user_key) WHERE d.id = ?`, deviceID).Scan(&only)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return bi, err
	}
	if g, ok := base.Library.Software[only.String]; ok {
		bi.OnlyApps = &g
	}
	if base.Device.OS != "android" {
		if bi.Accounts, err = loadAccounts(ctx, q, deviceID, base.Library.Software); err != nil {
			return bi, err
		}
	}
	bi.Lockout = policy.Lockout{ExpireDays: 90, NTPServer: "time.android.com"}
	var lk struct {
		ExpireDays   *int    `json:"expireDays"`
		WipeOnExpiry *bool   `json:"wipeOnExpiry"`
		NTPServer    *string `json:"ntpServer"`
	}
	if ok, _ := GetSetting(ctx, q, "lockout", &lk); ok {
		if lk.ExpireDays != nil {
			bi.Lockout.ExpireDays = *lk.ExpireDays
		}
		if lk.WipeOnExpiry != nil {
			bi.Lockout.WipeOnExpiry = *lk.WipeOnExpiry
		}
		if lk.NTPServer != nil {
			bi.Lockout.NTPServer = *lk.NTPServer
		}
	}
	if bi.Branding, err = bundleBranding(ctx, q); err != nil {
		return bi, err
	}
	if bi.Retention, err = retentionDays(ctx, q); err != nil {
		return bi, err
	}
	if bi.CustomGames, err = games.BundleGames(ctx, q); err != nil {
		return bi, err
	}
	var sealed []byte
	if err := q.QueryRowContext(ctx, `SELECT wireguard_sealed FROM device_network WHERE device_id = ?`, deviceID).Scan(&sealed); err == nil && len(sealed) > 0 && s != nil {
		if b, err := s.Open(sealed); err == nil {
			bi.WireGuard = string(b)
		}
	}
	rows, err := q.QueryContext(ctx, `SELECT child_id FROM device_assignment_child WHERE device_id = ? ORDER BY child_id`, deviceID)
	if err != nil {
		return bi, err
	}
	var kids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return bi, err
		}
		kids = append(kids, id)
	}
	rows.Close()
	for _, id := range kids {
		c, err := LoadChild(ctx, q, id)
		if err != nil {
			return bi, err
		}
		ci := policy.BundleChildInput{Child: *c}
		var kind, hash string
		if err := q.QueryRowContext(ctx, `SELECT kind, secret_hash FROM child_credential WHERE child_id = ?`, id).Scan(&kind, &hash); err == nil {
			ci.Credential = &policy.Credential{Kind: kind, Hash: hash}
		}
		_ = q.QueryRowContext(ctx, `SELECT c.color, c.avatar_symbol, coalesce(a.sha256, ''), c.reduced_motion, c.colorblind_mode, c.high_contrast
			FROM child c LEFT JOIN child_avatar a ON a.child_id = c.id AND c.avatar_kind = 'png' WHERE c.id = ?`, id).
			Scan(&ci.Look.Color, &ci.Look.AvatarSymbol, &ci.Look.AvatarHash, &ci.Access.ReducedMotion, &ci.Access.ColorblindMode, &ci.Access.HighContrast)
		if ci.Temp, err = LoadTemp(ctx, q, id, now); err != nil {
			return bi, err
		}
		chores, err := crud.List[Chore](ctx, q, "chore", "id IN (SELECT chore_id FROM chore_child WHERE child_id = ?)", id)
		if err != nil {
			return bi, err
		}
		for _, ch := range chores {
			pc := policy.Chore{ID: ch.ID, Name: ch.Name, RewardSeconds: ch.RewardSeconds, Days: ch.Days}
			if ch.ExpiresAt != nil {
				if t, err := time.Parse(time.RFC3339, *ch.ExpiresAt); err == nil {
					if !t.After(now) {
						continue
					}
					pc.ExpiresAt = &t
				}
			}
			ci.Chores = append(ci.Chores, pc)
		}
		bi.Children = append(bi.Children, ci)
	}
	return bi, nil
}
