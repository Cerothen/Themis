// Package entity declares the editable things of the data model once: their
// table, permission and what links to them. The declarations drive usage
// lists ("Used by"), safe deletes, edit locks and, from phase 5, the CRUD API.
package entity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"
)

// Querier is satisfied by *sql.DB and *sql.Tx.
type Querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Meta holds the common columns every editable item has.
type Meta struct {
	Name      string  `json:"name" db:"name" minLength:"1" maxLength:"120"`
	Note      string  `json:"note,omitempty" db:"note" maxLength:"4000"`
	Color     string  `json:"color,omitempty" db:"color" pattern:"^(#[0-9a-fA-F]{6})?$"`
	CreatedAt string  `json:"createdAt,omitempty" db:"created_at,create" readOnly:"true"`
	UpdatedAt string  `json:"updatedAt,omitempty" db:"updated_at" readOnly:"true"`
	CreatedBy *string `json:"createdBy,omitempty" db:"created_by,create" readOnly:"true"`
	UpdatedBy *string `json:"updatedBy,omitempty" db:"updated_by" readOnly:"true"`
}

// MetaColumns are the common columns in table order.
const MetaColumns = "name, note, color, created_at, updated_at, created_by, updated_by"

// Stamp sets the audit columns for a create (create = true) or an update by user.
func (m *Meta) Stamp(user string, now time.Time, create bool) {
	ts := Timestamp(now)
	var by *string
	if user != "" {
		by = &user
	}
	if create {
		m.CreatedAt, m.CreatedBy = ts, by
	}
	m.UpdatedAt, m.UpdatedBy = ts, by
}

// Timestamp formats t like the schema's strftime default.
func Timestamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// Ref is one place another item links to this kind: rows of Link whose
// Column holds the id belong to the owner kind through OwnerColumn.
type Ref struct {
	Link, Column, Owner, OwnerColumn string
}

// Kind declares one editable entity.
type Kind struct {
	ID         string // API and lock name, e.g. "software-group"
	Table      string
	Permission string // permission needed to edit
	Refs       []Ref
	// Protect refuses a delete that must not happen (nil = always allowed).
	Protect func(ctx context.Context, q Querier, id string) error
}

// ErrProtected is wrapped by Protect errors.
var ErrProtected = errors.New("cannot be deleted")

// ErrNotFound means the item does not exist.
var ErrNotFound = errors.New("not found")

func refs(owner string, pairs ...string) []Ref {
	out := make([]Ref, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, Ref{Link: pairs[i], Column: pairs[i+1], Owner: owner, OwnerColumn: ownerColumn(pairs[i])})
	}
	return out
}

// ownerColumn is the column of a link table that names its owner.
func ownerColumn(link string) string {
	switch link {
	case "policy_item":
		return "policy_id"
	case "schedule_window", "schedule_holiday":
		return "schedule_id"
	case "earning_item":
		return "earning_id"
	case "game_group_member":
		return "group_id"
	case "child_arcade", "chore_child", "group_child", "child":
		return "child_id"
	case "user_group":
		return "user_id"
	case "device_assignment_child", "device_user", "device_software", "device":
		return "device_id"
	}
	panic("entity: no owner column for " + link)
}

var kinds = []Kind{
	{ID: "child", Table: "child", Permission: "children.edit", Refs: []Ref{
		{Link: "device_assignment_child", Column: "child_id", Owner: "device", OwnerColumn: "device_id"},
		{Link: "chore_child", Column: "child_id", Owner: "chore", OwnerColumn: "chore_id"},
		{Link: "group_child", Column: "child_id", Owner: "group", OwnerColumn: "group_id"},
	}},
	{ID: "device", Table: "device", Permission: "devices.edit", Refs: []Ref{
		{Link: "device_assignment_child", Column: "device_id", Owner: "child", OwnerColumn: "child_id"},
		{Link: "group_device", Column: "device_id", Owner: "group", OwnerColumn: "group_id"},
	}},
	{ID: "policy", Table: "policy", Permission: "policies.edit", Protect: protectDefaultPolicy, Refs: []Ref{
		{Link: "policy_link", Column: "policy_id", Owner: "child", OwnerColumn: "child_id"},
		{Link: "policy_link", Column: "policy_id", Owner: "device", OwnerColumn: "device_id"},
	}},
	{ID: "software-group", Table: "software_group", Permission: "primitives.edit", Refs: append(
		refs("policy", "policy_item", "software_group_id"),
		append(refs("schedule", "schedule_window", "software_group_id"), refs("device", "device_user", "software_group_id", "device_software", "software_group_id")...)...)},
	{ID: "hardware-group", Table: "hardware_group", Permission: "primitives.edit", Refs: refs("policy", "policy_item", "hardware_group_id")},
	{ID: "wifi-group", Table: "wifi_group", Permission: "primitives.edit", Refs: refs("policy", "policy_item", "wifi_group_id")},
	{ID: "schedule", Table: "schedule", Permission: "primitives.edit", Refs: refs("policy", "policy_item", "schedule_id")},
	{ID: "holiday", Table: "holiday", Permission: "primitives.edit", Refs: refs("schedule", "schedule_holiday", "holiday_id")},
	{ID: "domain-group", Table: "domain_group", Permission: "primitives.edit", Refs: refs("policy", "policy_item", "domain_group_id")},
	{ID: "phone-group", Table: "phone_group", Permission: "primitives.edit", Refs: refs("policy", "policy_item", "phone_group_id")},
	{ID: "place", Table: "place", Permission: "primitives.edit", Refs: refs("policy", "policy_item", "place_id")},
	{ID: "game", Table: "game", Permission: "learning.edit", Refs: append(append(
		refs("game-group", "game_group_member", "game_id"),
		refs("earning", "earning_item", "game_id")...),
		refs("child", "child_arcade", "game_id")...)},
	{ID: "game-group", Table: "game_group", Permission: "learning.edit", Refs: append(
		refs("earning", "earning_item", "game_group_id"),
		refs("child", "child_arcade", "game_group_id")...)},
	{ID: "earning", Table: "earning", Permission: "learning.edit", Refs: []Ref{
		{Link: "schedule_window", Column: "earning_id", Owner: "schedule", OwnerColumn: "schedule_id"},
		{Link: "child", Column: "earning_override_id", Owner: "child", OwnerColumn: "id"},
	}},
	{ID: "chore", Table: "chore", Permission: "chores.manage", Refs: []Ref{
		{Link: "chore_child", Column: "chore_id", Owner: "child", OwnerColumn: "child_id"},
	}},
	{ID: "user", Table: "user", Permission: "users.manage", Protect: protectLastAdmin, Refs: []Ref{
		{Link: "user_group", Column: "user_id", Owner: "group", OwnerColumn: "group_id"},
	}},
	{ID: "group", Table: "perm_group", Permission: "users.manage", Refs: []Ref{
		{Link: "user_group", Column: "group_id", Owner: "user", OwnerColumn: "user_id"},
		{Link: "group_child", Column: "group_id", Owner: "child", OwnerColumn: "child_id"},
		{Link: "group_device", Column: "group_id", Owner: "device", OwnerColumn: "device_id"},
	}},
	{ID: "notify-target", Table: "notify_target", Permission: "notify.global"},
	{ID: "agent-package", Table: "agent_package", Permission: "agents.manage", Refs: []Ref{
		{Link: "device", Column: "agent_package_id", Owner: "device", OwnerColumn: "id"},
	}},
}

// All returns every declared kind.
func All() []Kind { return slices.Clone(kinds) }

// Get returns the kind with id.
func Get(id string) (Kind, bool) {
	for _, k := range kinds {
		if k.ID == id {
			return k, true
		}
	}
	return Kind{}, false
}

// Use is one item that links to another.
type Use struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Usage lists the items that link to kind/id, deduplicated, by kind then name.
func Usage(ctx context.Context, q Querier, kindID, id string) ([]Use, error) {
	k, ok := Get(kindID)
	if !ok {
		return nil, fmt.Errorf("entity: unknown kind %q", kindID)
	}
	var out []Use
	seen := map[string]bool{}
	for _, r := range k.Refs {
		owner, _ := Get(r.Owner)
		query := fmt.Sprintf(`SELECT DISTINCT o.id, o.name FROM %s l JOIN %s o ON o.id = l.%s WHERE l.%s = ?`,
			r.Link, owner.Table, r.OwnerColumn, r.Column)
		if r.Link == owner.Table { // a column on the owner itself (child.earning_override_id)
			query = fmt.Sprintf(`SELECT o.id, o.name FROM %s o WHERE o.%s = ?`, owner.Table, r.Column)
		}
		if owner.ID == "device" { // its other user accounts have the same links
			query += ` AND o.parent_id IS NULL`
		}
		rows, err := q.QueryContext(ctx, query, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			u := Use{Kind: r.Owner}
			if err := rows.Scan(&u.ID, &u.Name); err != nil {
				rows.Close()
				return nil, err
			}
			if key := u.Kind + "/" + u.ID; !seen[key] {
				seen[key] = true
				out = append(out, u)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	slices.SortStableFunc(out, func(a, b Use) int {
		if a.Kind != b.Kind {
			return cmpStr(a.Kind, b.Kind)
		}
		return cmpStr(a.Name, b.Name)
	})
	return out, nil
}

func cmpStr(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// Delete removes kind/id and every reference to it, in one transaction, and
// returns what linked to it (for the confirmation and the activity log).
// Link tables cascade in the schema; windows using a deleted Earning lose
// earning through a trigger.
func Delete(ctx context.Context, db *sql.DB, kindID, id string) ([]Use, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	uses, err := DeleteIn(ctx, tx, kindID, id)
	if err != nil {
		return uses, err
	}
	return uses, tx.Commit()
}

// DeleteIn is Delete inside the caller's transaction.
func DeleteIn(ctx context.Context, tx *sql.Tx, kindID, id string) ([]Use, error) {
	k, ok := Get(kindID)
	if !ok {
		return nil, fmt.Errorf("entity: unknown kind %q", kindID)
	}
	uses, err := Usage(ctx, tx, kindID, id)
	if err != nil {
		return nil, err
	}
	if k.Protect != nil {
		if err := k.Protect(ctx, tx, id); err != nil {
			return uses, err
		}
	}
	res, err := tx.ExecContext(ctx, "DELETE FROM "+k.Table+" WHERE id = ?", id)
	if err != nil {
		return uses, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	return uses, nil
}

func protectDefaultPolicy(ctx context.Context, q Querier, id string) error {
	var def bool
	err := q.QueryRowContext(ctx, `SELECT is_default FROM policy WHERE id = ?`, id).Scan(&def)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if def {
		return fmt.Errorf("a default device policy %w", ErrProtected)
	}
	return nil
}

func protectLastAdmin(ctx context.Context, q Querier, id string) error {
	var others int
	var admin bool
	err := q.QueryRowContext(ctx, `SELECT is_admin AND NOT disabled,
		(SELECT count(*) FROM user WHERE is_admin = 1 AND disabled = 0 AND id <> ?1) FROM user WHERE id = ?1`, id).Scan(&admin, &others)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if admin && others == 0 {
		return fmt.Errorf("the last administrator %w", ErrProtected)
	}
	return nil
}
