package rules

import (
	"context"
	"fmt"
	"strings"
)

// AppLimit is a daily time limit on one app or one app group for a child.
type AppLimit struct {
	Package string `json:"package,omitempty" maxLength:"255" doc:"The app; give this or groupId"`
	GroupID string `json:"groupId,omitempty" doc:"An app group, whose apps count together; give this or package"`
	Minutes int    `json:"minutes" minimum:"0" maximum:"1440" doc:"Minutes a day; 0 blocks it every day"`
}

// AppLimits lists a child's own daily app limits, or everyone's when childID is empty.
func (s *Service) AppLimits(ctx context.Context, childID string) ([]AppLimit, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT ifnull(package_name, ''), ifnull(group_id, ''), minutes FROM app_limit WHERE child_id IS ?
		ORDER BY package_name IS NULL, package_name, group_id`, nullable(childID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AppLimit{}
	for rows.Next() {
		var l AppLimit
		if err := rows.Scan(&l.Package, &l.GroupID, &l.Minutes); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// SetAppLimits replaces a child's daily app limits, or everyone's when childID is empty.
func (s *Service) SetAppLimits(ctx context.Context, childID string, list []AppLimit) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM app_limit WHERE child_id IS ?`, nullable(childID)); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, l := range list {
		pkg, group := strings.TrimSpace(l.Package), strings.TrimSpace(l.GroupID)
		if (pkg == "") == (group == "") {
			return fmt.Errorf("%w: each limit needs either an app or an app group", ErrInvalid)
		}
		key := pkg + "\x00" + group
		if seen[key] {
			continue
		}
		seen[key] = true
		if group != "" {
			var n int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM app_group WHERE id = ?`, group).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				return fmt.Errorf("%w: unknown app group %s", ErrInvalid, group)
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO app_limit (child_id, package_name, group_id, minutes) VALUES (?, ?, ?, ?)`,
			nullable(childID), nullable(pkg), nullable(group), l.Minutes); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.bump(ctx)
}
