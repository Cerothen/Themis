package v1

import (
	"context"
	"database/sql"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
)

// Somebody who manages users and groups without being an administrator must not get, or give,
// more than they have. These guards compare what people may do before and after each change.

// guardUser protects administrators from everybody else, and everybody's rights from growing
// beyond those of the person who makes the change.
func guardUser(ctx context.Context, tx *sql.Tx, p *auth.Principal, id string, old, u *User) (func() error, error) {
	if p.Admin() {
		return nil, nil
	}
	if old.IsAdmin {
		return nil, huma.Error403Forbidden("only administrators can change an administrator")
	}
	if u == nil {
		return nil, nil
	}
	before, err := auth.UserRights(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	// An account can be linked to an identity provider by its address, so who changes that could
	// take the account over.
	if !strings.EqualFold(strings.TrimSpace(old.Email), strings.TrimSpace(u.Email)) {
		if err := p.Covers(nil, before); err != nil {
			return nil, err
		}
	}
	if old.Disabled && !u.Disabled {
		before = nil
	}
	return func() error {
		after, err := auth.UserRights(ctx, tx, id)
		if err != nil {
			return err
		}
		return p.Covers(before, after)
	}, nil
}

// guardGroup does the same for everybody in a group, and for the group itself, which others may
// be put into later.
func guardGroup(ctx context.Context, tx *sql.Tx, p *auth.Principal, id string, old, g *Group) (func() error, error) {
	if p.Admin() {
		return nil, nil
	}
	members := map[string]*auth.Principal{}
	var before *auth.Principal
	if old != nil {
		rows, err := tx.QueryContext(ctx, `SELECT user_id FROM user_group WHERE group_id = ?`, id)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var user string
			if err := rows.Scan(&user); err != nil {
				return nil, err
			}
			members[user] = nil
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		rows.Close()
		for user := range members {
			if members[user], err = auth.UserRights(ctx, tx, user); err != nil {
				return nil, err
			}
		}
		// With another claim, other people get everything the group has.
		if g == nil || g.IdpClaim == old.IdpClaim || g.IdpClaim == "" {
			if before, err = auth.GroupRights(ctx, tx, id); err != nil {
				return nil, err
			}
		}
	}
	return func() error {
		for user, had := range members {
			has, err := auth.UserRights(ctx, tx, user)
			if err != nil {
				return err
			}
			if err := p.Covers(had, has); err != nil {
				return err
			}
		}
		if g == nil {
			return nil
		}
		after, err := auth.GroupRights(ctx, tx, id)
		if err != nil {
			return err
		}
		return p.Covers(before, after)
	}, nil
}
