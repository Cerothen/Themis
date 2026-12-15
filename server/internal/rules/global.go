package rules

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// Settings for everyone, which a child (earning, app limits) or a device (network) can override.
// Each setting has one owner: child settings fall back to everyone's, device settings likewise.

func (s *Service) getGlobal(ctx context.Context, kind string, out any) (bool, error) {
	var v string
	err := s.DB.QueryRowContext(ctx, `SELECT value_json FROM global_setting WHERE kind = ?`, kind).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal([]byte(v), out)
}

func (s *Service) setGlobal(ctx context.Context, kind string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO global_setting (kind, value_json) VALUES (?, ?)
		ON CONFLICT (kind) DO UPDATE SET value_json = excluded.value_json, updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')`, kind, string(b)); err != nil {
		return err
	}
	return s.bump(ctx)
}

// GlobalEarning is how every child earns unless the child has their own settings.
func (s *Service) GlobalEarning(ctx context.Context) (*Earning, error) {
	e := DefaultEarning()
	ok, err := s.getGlobal(ctx, "earning", &e)
	if err != nil {
		return nil, err
	}
	customs, err := s.customGames(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		// Nothing saved: every game, built-in and custom, equally often.
		for _, c := range customs {
			e.QuestionTypes = append(e.QuestionTypes, QuestionWeight{CustomPrefix + c.id, 1})
		}
		return &e, nil
	}
	e.QuestionTypes = keepKnownTypes(e.QuestionTypes, customs)
	if len(e.QuestionTypes) == 0 {
		e.QuestionTypes = DefaultEarning().QuestionTypes
	}
	e.Inherited = false
	return &e, nil
}

// SetGlobalEarning replaces everyone's earning settings.
func (s *Service) SetGlobalEarning(ctx context.Context, e *Earning) error {
	if err := s.checkEarning(ctx, e); err != nil {
		return err
	}
	e.Inherited = false
	return s.setGlobal(ctx, "earning", e)
}

// ClearEarning drops a child's own earning settings, so everyone's apply again.
func (s *Service) ClearEarning(ctx context.Context, childID string) error {
	if _, err := s.Child(ctx, childID); err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM earning_question_type WHERE child_id = ?`, childID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM earning_config WHERE child_id = ?`, childID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.bump(ctx)
}

// keepKnownTypes drops built-in types this server no longer has and custom games since deleted.
func keepKnownTypes(list []QuestionWeight, customs []customGameInfo) []QuestionWeight {
	out := []QuestionWeight{}
	for _, q := range list {
		if id, ok := strings.CutPrefix(q.Type, CustomPrefix); ok {
			if slices.ContainsFunc(customs, func(c customGameInfo) bool { return c.id == id }) {
				out = append(out, q)
			}
		} else if slices.Contains(QuestionTypes, q.Type) {
			out = append(out, q)
		}
	}
	return out
}

// NetworkDefaults are the DNS filter settings for every device without its own. A WireGuard
// tunnel is always per device, since each needs its own keys.
type NetworkDefaults struct {
	DNSFilter bool `json:"dnsFilter" doc:"Run the on-device DNS filter on every device without its own network settings"`
	Lockdown  bool `json:"lockdown" doc:"Device Owner: always-on with lockdown"`
}

// GlobalNetwork returns everyone's network settings (all off when never set).
func (s *Service) GlobalNetwork(ctx context.Context) (*NetworkDefaults, error) {
	n := &NetworkDefaults{}
	_, err := s.getGlobal(ctx, "network", n)
	return n, err
}

// SetGlobalNetwork replaces everyone's network settings.
func (s *Service) SetGlobalNetwork(ctx context.Context, n NetworkDefaults) error {
	return s.setGlobal(ctx, "network", n)
}

// ClearNetwork drops a device's own network settings (and any stored tunnel), so everyone's apply.
func (s *Service) ClearNetwork(ctx context.Context, deviceID string) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM device_network WHERE device_id = ?`, deviceID); err != nil {
		return err
	}
	return s.bump(ctx)
}

// EffectiveAppLimits are everyone's limits with the child's own on top: a child's limit on the
// same app or group replaces everyone's.
func (s *Service) EffectiveAppLimits(ctx context.Context, childID string) ([]AppLimit, error) {
	all, err := s.AppLimits(ctx, "")
	if err != nil {
		return nil, err
	}
	own, err := s.AppLimits(ctx, childID)
	if err != nil {
		return nil, err
	}
	mine := map[string]bool{}
	for _, l := range own {
		mine[l.Package+"\x00"+l.GroupID] = true
	}
	out := own
	for _, l := range all {
		if !mine[l.Package+"\x00"+l.GroupID] {
			out = append(out, l)
		}
	}
	return out, nil
}
