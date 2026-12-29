package v1

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/policy"
)

// Rules that applied, for the timeline of the usage report. The rules only say what holds from now
// on, so what held is written down when it changes: windows as far ahead as they are known, which
// also covers the time a device or the server is off, and policies with an open end.

// ruleSpan is a row of rule_time. End is empty for a policy that still applies.
type ruleSpan struct {
	Kind, Ref, Name string
	Position        int
	Triggers        *string
	Mode            string
	Start, End      string
}

// same reports whether two rows tell the same thing about different times.
func (s ruleSpan) same(o ruleSpan) bool {
	return s.Kind == o.Kind && s.Ref == o.Ref && s.Name == o.Name && s.Mode == o.Mode && s.Position == o.Position && (s.Triggers == nil) == (o.Triggers == nil) && (s.Triggers == nil || *s.Triggers == *o.Triggers)
}

// NoteRules writes down what applies to each child of a device from now on, if that is news.
func (d *Deps) NoteRules(ctx context.Context, deviceID string) error {
	d.noting.Lock()
	defer d.noting.Unlock()
	now := d.Now()
	in, _, err := LoadInput(ctx, d.DB, nil, deviceID, "", now, false)
	if err != nil {
		return err
	}
	met, err := d.Devices.MetTriggers(ctx, deviceID)
	if err != nil {
		return err
	}
	kids, err := query(ctx, d, func(v *string) []any { return []any{v} }, `SELECT child_id FROM device_assignment_child WHERE device_id = ?1
		UNION SELECT child_id FROM rule_time WHERE device_id = ?1 AND (ended_at IS NULL OR ended_at > ?2)`, deviceID, entity.Timestamp(now))
	if err != nil {
		return err
	}
	mine, err := query(ctx, d, func(v *string) []any { return []any{v} }, `SELECT child_id FROM device_assignment_child WHERE device_id = ?`, deviceID)
	if err != nil {
		return err
	}
	for _, child := range kids {
		var want []ruleSpan
		if slices.Contains(mine, child) {
			if in.Child, err = LoadChild(ctx, d.DB, child); err != nil {
				return err
			}
			if in.Temp, err = LoadTemp(ctx, d.DB, child, now); err != nil {
				return err
			}
			e, err := policy.Resolve(d.Spec, in)
			if err != nil {
				return err
			}
			want = ruleSpans(in, e, met, now)
		}
		if err := d.noteChild(ctx, deviceID, child, want, now); err != nil {
			return err
		}
	}
	return nil
}

// ruleSpans are the rows that say what applies from now on.
func ruleSpans(in policy.Input, e policy.Effective, met []devices.MetTrigger, now time.Time) []ruleSpan {
	at := entity.Timestamp(now)
	var out []ruleSpan
	// The place among all that are linked, so it stays when one with triggers comes or goes.
	order := slices.Clone(in.Device.Policies)
	if in.Child != nil {
		order = slices.Concat(in.Child.Policies, order)
	}
	for _, s := range e.Chain {
		place := slices.Index(order, s.PolicyID)
		if place < 0 { // the default
			place = len(order)
		}
		row := ruleSpan{Kind: "policy", Ref: s.PolicyID, Name: s.PolicyName, Position: place, Start: at}
		if t := in.Policies[s.PolicyID].Triggers; t != nil {
			by := []devices.MetTrigger{}
			for _, m := range met {
				if m.PolicyID == s.PolicyID {
					by = append(by, devices.MetTrigger{Kind: m.Kind, Name: m.Name})
				}
			}
			// An app that doesn't tell: a single trigger is known anyway.
			if l := t.Leaves(); len(by) == 0 && len(l) == 1 {
				by = append(by, devices.MetTrigger{Kind: l[0].Kind, Name: l[0].Name})
			}
			b, _ := json.Marshal(by)
			text := string(b)
			row.Triggers = &text
		}
		out = append(out, row)
	}
	for _, s := range e.Segments {
		if !s.End.After(now) {
			continue
		}
		row := ruleSpan{Kind: "window", Ref: s.WindowRef, Mode: s.Mode, Start: max(at, entity.Timestamp(s.Start)), End: entity.Timestamp(s.End)}
		if s.Source != nil {
			row.Name = s.Source.BlockName
		}
		if row.End > row.Start {
			out = append(out, row)
		}
	}
	return out
}

// noteChild makes what is written down for the time from now on say want.
func (d *Deps) noteChild(ctx context.Context, deviceID, child string, want []ruleSpan, now time.Time) error {
	at := entity.Timestamp(now)
	have, err := query(ctx, d, func(v *ruleSpan) []any {
		return []any{&v.Kind, &v.Ref, &v.Name, &v.Position, &v.Triggers, &v.Mode, &v.Start, &v.End}
	}, `SELECT kind, ref, name, position, triggers_json, mode, started_at, coalesce(ended_at, '') FROM rule_time WHERE device_id = ? AND child_id = ? AND (ended_at IS NULL OR ended_at > ?)`, deviceID, child, at)
	if err != nil {
		return err
	}
	// Rows that already say what is wanted stay as they are, with the start they have.
	const key = `device_id = ? AND child_id = ? AND kind = ? AND ref = ? AND started_at = ?`
	var q []func(*sql.Tx) error
	do := func(sqlText string, args ...any) {
		q = append(q, func(tx *sql.Tx) error { _, err := tx.ExecContext(ctx, sqlText, args...); return err })
	}
	for _, h := range have {
		i := slices.IndexFunc(want, func(w ruleSpan) bool { return h.same(w) && max(h.Start, at) == w.Start })
		switch {
		case i >= 0:
			if want[i].End != h.End {
				do(`UPDATE rule_time SET ended_at = ? WHERE `+key, want[i].End, deviceID, child, h.Kind, h.Ref, h.Start)
			}
			want = slices.Delete(want, i, i+1)
		case h.Start >= at:
			do(`DELETE FROM rule_time WHERE `+key, deviceID, child, h.Kind, h.Ref, h.Start)
		default:
			do(`UPDATE rule_time SET ended_at = ? WHERE `+key, at, deviceID, child, h.Kind, h.Ref, h.Start)
		}
	}
	for _, w := range want {
		do(`INSERT INTO rule_time (device_id, child_id, kind, ref, name, position, triggers_json, mode, started_at, ended_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, nullif(?, ''))`,
			deviceID, child, w.Kind, w.Ref, w.Name, w.Position, w.Triggers, w.Mode, w.Start, w.End)
	}
	if len(q) == 0 {
		return nil
	}
	tx, err := d.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, f := range q {
		if err := f(tx); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// NoteAllRules does [NoteRules] for every device when the rules changed since the last time, and
// once a day, as the windows are only known some days ahead. seen is what it returned then.
func (d *Deps) NoteAllRules(ctx context.Context, seen string) (string, error) {
	var state string
	if err := d.DB.QueryRowContext(ctx, `SELECT (SELECT revision FROM rules_revision WHERE id = 1) || '|' ||
		coalesce((SELECT group_concat(id || starts_at || ends_at || stopped) FROM temp_window WHERE ends_at > ?1), '') || '|' ||
		coalesce((SELECT group_concat(id || timezone) FROM device), '')`, entity.Timestamp(d.Now().Add(-time.Hour))).Scan(&state); err != nil {
		return seen, err
	}
	state = d.Now().UTC().Format(time.DateOnly) + state
	if state == seen {
		return seen, nil
	}
	list, err := query(ctx, d, func(v *string) []any { return []any{v} }, `SELECT id FROM device`)
	if err != nil {
		return seen, err
	}
	var failed error
	for _, id := range list {
		if err := d.NoteRules(ctx, id); err != nil {
			failed = errors.Join(failed, fmt.Errorf("device %s: %w", id, err))
		}
	}
	return state, failed
}

// PolicyTime is a stretch of time in which a policy applied to a child on a device.
type PolicyTime struct {
	ChildID   string               `json:"childId"`
	DeviceID  string               `json:"deviceId"`
	PolicyID  string               `json:"policyId"`
	Name      string               `json:"name" doc:"Empty, like the names of triggers, for who can see neither policies nor the child's page"`
	Position  int                  `json:"position" doc:"Its place among the linked policies; the lowest decides first"`
	Triggered bool                 `json:"triggered" doc:"It applies only while its triggers are met"`
	Triggers  []devices.MetTrigger `json:"triggers,omitempty" doc:"Those that were met; missing when the device's app is too old to tell"`
	Start     string               `json:"start" format:"date-time"`
	End       string               `json:"end" format:"date-time" doc:"Now, when it still applies"`
}

// WindowTime is a stretch of time in which a window was in force for a child on a device.
type WindowTime struct {
	ChildID  string `json:"childId"`
	DeviceID string `json:"deviceId"`
	Ref      string `json:"ref" doc:"The same for all parts of a window that others interrupt: <schedule>/<number>/<date>, temp/<id>, or outside/<date> outside every window"`
	Name     string `json:"name,omitempty" doc:"The schedule's name"`
	Mode     string `json:"mode" enum:"unlimited,time_limited,no_access,pause"`
	Start    string `json:"start" format:"date-time"`
	End      string `json:"end" format:"date-time"`
}

// ruleTimes reads what applied to the children between two moments.
func (d *Deps) ruleTimes(ctx context.Context, children, since, before string) (policies []PolicyTime, windows []WindowTime, err error) {
	type row struct {
		child, device string
		ruleSpan
	}
	list, err := query(ctx, d, func(v *row) []any {
		return []any{&v.child, &v.device, &v.Kind, &v.Ref, &v.Name, &v.Position, &v.Triggers, &v.Mode, &v.Start, &v.End}
	}, `SELECT child_id, device_id, kind, ref, name, position, triggers_json, mode, started_at, coalesce(ended_at, ?1) FROM rule_time
		WHERE child_id IN (SELECT value FROM json_each(?2)) AND started_at < ?3 AND (ended_at IS NULL OR ended_at > ?4) ORDER BY started_at, position`, entity.Timestamp(d.Now()), children, before, since)
	if err != nil {
		return nil, nil, err
	}
	policies, windows = []PolicyTime{}, []WindowTime{}
	for _, r := range list {
		if r.Kind == "window" {
			windows = append(windows, WindowTime{r.child, r.device, r.Ref, r.Name, r.Mode, r.Start, r.End})
			continue
		}
		p := PolicyTime{ChildID: r.child, DeviceID: r.device, PolicyID: r.Ref, Name: r.Name, Position: r.Position, Triggered: r.Triggers != nil, Start: r.Start, End: r.End}
		if r.Triggers != nil {
			if err := json.Unmarshal([]byte(*r.Triggers), &p.Triggers); err != nil {
				return nil, nil, err
			}
		}
		policies = append(policies, p)
	}
	return policies, windows, nil
}
