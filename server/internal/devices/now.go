package devices

import (
	"context"
	"encoding/json"
)

// NowReport is what a tablet sends when its state changes.
type NowReport struct {
	ChildID          string   `json:"childId,omitempty" doc:"Who is using the tablet; empty when no one is"`
	State            string   `json:"state" enum:"screen_off,choose_child,no_rules,paused,locked,limited,unlimited,released"`
	RemainingSeconds *int64   `json:"remainingSeconds,omitempty" minimum:"0" doc:"Time left in the current limited window, with the banked time the child added"`
	BankedSeconds    int64    `json:"bankedSeconds,omitempty" minimum:"0" doc:"How much of it is set aside from the bank, and still part of the bank's balance"`
	UsedSeconds      *int64   `json:"usedSeconds,omitempty" minimum:"0" doc:"What was used so far of the time that remainingSeconds is the rest of"`
	Package          string   `json:"package,omitempty" maxLength:"255" doc:"App in front"`
	Away             bool     `json:"away,omitempty" doc:"Another user account of the device is on its screen"`
	VolumeMax        *int     `json:"volumeMax,omitempty" minimum:"0" maximum:"100" doc:"How loud the rules let it get on the output in use, in percent"`
	Headphones       bool     `json:"headphones,omitempty" doc:"That output is headphones"`
	ActivePolicies   []string `json:"activePolicies,omitempty" maxItems:"100" doc:"Policies whose triggers are met now, by id"`
}

// DeviceNow is a tablet's latest report, as guardians see it.
type DeviceNow struct {
	ChildID          string   `json:"childId,omitempty"`
	State            string   `json:"state"`
	RemainingSeconds *int64   `json:"remainingSeconds,omitempty"`
	BankedSeconds    int64    `json:"bankedSeconds,omitempty" doc:"How much of the time left is set aside from the bank, and still part of the bank's balance"`
	UsedSeconds      *int64   `json:"usedSeconds,omitempty" doc:"What was used so far of the time that remainingSeconds is the rest of. Missing from older apps"`
	Package          string   `json:"package,omitempty"`
	AppLabel         string   `json:"appLabel,omitempty"`
	ReportedAt       string   `json:"reportedAt" format:"date-time"`
	Away             bool     `json:"away,omitempty" doc:"Another user account of the device is on its screen"`
	VolumeMax        *int     `json:"volumeMax,omitempty" doc:"How loud the rules let it get on the output last in use, in percent. Missing from older apps"`
	Headphones       bool     `json:"headphones,omitempty" doc:"That output is headphones"`
	ActivePolicies   []string `json:"activePolicies,omitempty" doc:"Policies whose triggers are met now, by id"`
}

// SetNow replaces a device's current state. A child that no longer exists is stored as none. A
// report without a volume, as of a locked computer, leaves the last one.
func (s *Service) SetNow(ctx context.Context, deviceID string, r NowReport) error {
	active, err := json.Marshal(append([]string{}, r.ActivePolicies...))
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO device_now (device_id, child_id, state, remaining_seconds, package_name, reported_at, away, banked_seconds, used_seconds, volume_max, headphones, active_policies)
		VALUES (?, (SELECT id FROM child WHERE id = ?), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (device_id) DO UPDATE SET child_id = excluded.child_id, state = excluded.state,
		remaining_seconds = excluded.remaining_seconds, package_name = excluded.package_name, reported_at = excluded.reported_at, away = excluded.away, banked_seconds = excluded.banked_seconds, used_seconds = excluded.used_seconds,
		active_policies = excluded.active_policies, volume_max = coalesce(excluded.volume_max, volume_max), headphones = CASE WHEN excluded.volume_max IS NULL THEN headphones ELSE excluded.headphones END`,
		deviceID, r.ChildID, r.State, r.RemainingSeconds, r.Package, ts(s.now()), r.Away, r.BankedSeconds, r.UsedSeconds, r.VolumeMax, r.Headphones, string(active))
	return err
}

// nowByDevice returns every device's latest report.
func (s *Service) nowByDevice(ctx context.Context) (map[string]*DeviceNow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT n.device_id, coalesce(n.child_id, ''), n.state, n.remaining_seconds, n.package_name,
		coalesce(nullif(a.label, ''), n.package_name), n.reported_at, n.away, n.banked_seconds, n.used_seconds, n.volume_max, n.headphones, n.active_policies FROM device_now n LEFT JOIN app a ON a.package_name = n.package_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*DeviceNow{}
	for rows.Next() {
		var id, active string
		n := &DeviceNow{}
		if err := rows.Scan(&id, &n.ChildID, &n.State, &n.RemainingSeconds, &n.Package, &n.AppLabel, &n.ReportedAt, &n.Away, &n.BankedSeconds, &n.UsedSeconds, &n.VolumeMax, &n.Headphones, &active); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(active), &n.ActivePolicies); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

func (s *Service) attachNow(ctx context.Context, list []Device) error {
	now, err := s.nowByDevice(ctx)
	if err != nil {
		return err
	}
	for i := range list {
		list[i].Now = now[list[i].ID]
	}
	return nil
}

// DeviceFor picks the tablet a child is on: the one that last reported them in front,
// else their only assigned tablet. ErrNotFound when neither gives one answer.
func (s *Service) DeviceFor(ctx context.Context, childID string) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT device_id FROM device_now WHERE child_id = ? AND state <> 'screen_off'
		ORDER BY reported_at DESC LIMIT 1`, childID).Scan(&id)
	if err == nil {
		return id, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT device_id FROM device_assignment_child WHERE child_id = ? LIMIT 2`, childID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		if err := rows.Scan(&id); err != nil {
			return "", err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(ids) != 1 {
		return "", ErrNotFound
	}
	return ids[0], nil
}
