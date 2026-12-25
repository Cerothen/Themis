package auth

import (
	"context"
	"errors"
)

// ErrTooMuch means a change would give somebody rights that the person making it doesn't have.
var ErrTooMuch = errors.New("auth: more rights than your own")

// GroupRights is what a permission group alone gives, as if somebody were only in it.
func GroupRights(ctx context.Context, q Querier, groupID string) (*Principal, error) {
	gs, err := loadGroups(ctx, q, `SELECT id AS group_id, 0 AS n FROM perm_group WHERE id = ?`, groupID)
	return &Principal{groups: gs}, err
}

// UserRights is what a user's groups give, also when the account is disabled.
func UserRights(ctx context.Context, q Querier, userID string) (*Principal, error) {
	p, err := Load(ctx, q, userID)
	if !errors.Is(err, ErrDisabled) {
		return p, err
	}
	p = &Principal{UserID: userID}
	if err := q.QueryRowContext(ctx, `SELECT is_admin FROM user WHERE id = ?`, userID).Scan(&p.IsAdmin); err != nil {
		return nil, err
	}
	p.groups, err = userGroups(ctx, q, userID)
	return p, err
}

func userGroups(ctx context.Context, q Querier, userID string) ([]group, error) {
	return loadGroups(ctx, q, `SELECT group_id, row_number() OVER (ORDER BY position, group_id) - 1 AS n FROM user_group WHERE user_id = ?`, userID)
}

// Covers returns ErrTooMuch when after holds something that neither before nor p does. Nobody can
// hand out, to others or to themselves, more than they have. before is nil for none.
func (p *Principal) Covers(before, after *Principal) error {
	if p.Admin() {
		return nil
	}
	if before == nil {
		before = &Principal{}
	}
	if after.IsAdmin && !before.IsAdmin {
		return ErrTooMuch
	}
	for perm, about := range applies() {
		if after.Can(perm) && !before.Can(perm) && !p.Can(perm) {
			return ErrTooMuch
		}
		switch about {
		case "child":
			for _, id := range after.ChildrenWith(perm) {
				if !before.CanChild(perm, id) && !p.CanChild(perm, id) {
					return ErrTooMuch
				}
			}
		case "device":
			for _, id := range after.DevicesWith(perm) {
				if !before.CanDevice(perm, id) && !p.CanDevice(perm, id) {
					return ErrTooMuch
				}
			}
		}
	}
	// Seeing a child or device at all comes with the link, whatever the rules say.
	for _, id := range after.ChildIDs() {
		if !before.CanSeeChild(id) && !p.CanSeeChild(id) {
			return ErrTooMuch
		}
	}
	for _, id := range after.DeviceIDs() {
		if !before.CanSeeDevice(id) && !p.CanSeeDevice(id) {
			return ErrTooMuch
		}
	}
	return nil
}
