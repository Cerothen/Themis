// Package crud turns an entity declaration and a tagged struct into the
// standard routes: list, get, create, update, delete, usage, bulk update and
// bulk delete. Saves need the caller's edit lock; deletes remove references
// and report them; list rows carry usedBy.
package crud

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/ids"
)

// Env is what every route needs.
type Env struct {
	DB  *sql.DB
	Now func() time.Time
	// Audit records a change in the activity log.
	Audit func(ctx context.Context, action, target string, details any)
	// Changed is called after any change (bumps the rules revision, pushes a web event).
	Changed func(ctx context.Context, kind, id string)

	defs map[string]any // kind to its Def[T], for CreateIn
	api  huma.API
}

// Known leaves out the items whose names p may not learn: a rule that somebody may read can be
// used by children, devices and people that they may not see.
func Known(p *auth.Principal, uses []entity.Use) []entity.Use {
	out := []entity.Use{}
	for _, u := range uses {
		var may bool
		switch u.Kind {
		case "child":
			may = p.CanSeeChild(u.ID)
		case "device":
			may = p.CanSeeDevice(u.ID)
		case "user", "group":
			may = p.Can("users.manage")
		case "chore":
			may = p.Can("children.view")
		default:
			may = p.Can("policies.view")
		}
		if may {
			out = append(out, u)
		}
	}
	return out
}

// UsedBy summarises what links to a row: how many items, and up to three names the reader may know.
type UsedBy struct {
	Count int          `json:"count"`
	First []entity.Use `json:"first"`
}

// Def declares the routes for one entity kind.
type Def[T any] struct {
	Kind   string // entity kind id
	Path   string // e.g. /software-groups
	Tag    string
	Plural string // e.g. software-groups (operation ids)
	View   string // permission to read
	// Filters maps list query names (os, kind) to columns.
	Filters  map[string]string
	NoCreate bool
	NoDelete bool
	// Scope limits rows to those the user holds perm for (child and device scoping); "" for all.
	Scope func(p *auth.Principal, perm string) (string, []any)
	// Listed is a condition for the rows that lists show; the others can only be read by id.
	Listed string
	// Prepare validates and fills an item before it is written. old is nil on create.
	Prepare func(ctx context.Context, tx *sql.Tx, p *auth.Principal, old, item *T) error
	// Guard looks at every change before it is written: a create (old is nil), an update or a
	// delete (item is nil). The function it returns, if any, runs after the write, in the same
	// transaction; an error from either undoes the change.
	Guard func(ctx context.Context, tx *sql.Tx, p *auth.Principal, id string, old, item *T) (func() error, error)
	// Saved runs after the row is written, in the same transaction.
	Saved func(ctx context.Context, tx *sql.Tx, p *auth.Principal, created bool, item *T) error
	// Loaded adjusts an item after reading (e.g. hides sealed values).
	Loaded func(ctx context.Context, q entity.Querier, item *T) error
}

// ListInput holds the common list filters.
type ListInput struct {
	OS     string `query:"os" enum:"android,ios,windows,macos" doc:"Only items for this operating system"`
	Kind   string `query:"kind" doc:"Only items of this kind"`
	Search string `query:"q" doc:"Name contains"`
}

type listOutput[T any] struct{ Body []T }
type oneOutput[T any] struct{ Body *T }
type idInput struct {
	ID string `path:"id"`
}
type createInput[T any] struct{ Body T }
type updateInput[T any] struct {
	ID   string `path:"id"`
	Body T
}

// DeleteResult lists the items the deleted one was removed from.
type DeleteResult struct {
	RemovedFrom []entity.Use `json:"removedFrom"`
}
type deleteOutput struct{ Body DeleteResult }
type usageOutput struct{ Body []entity.Use }

type bulkInput struct {
	IDs  []string       `query:"ids" required:"true" doc:"Comma-separated ids"`
	Body map[string]any `doc:"Fields to set on every item, by JSON name"`
}
type bulkDeleteInput struct {
	IDs []string `query:"ids" required:"true" doc:"Comma-separated ids"`
}

// BulkResult reports a bulk operation.
type BulkResult struct {
	Done   int         `json:"done"`
	Failed []BulkError `json:"failed"`
}

// BulkError is one item a bulk operation skipped.
type BulkError struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}
type bulkOutput struct{ Body BulkResult }

// Register adds the routes for d.
func Register[T any](api huma.API, env *Env, d Def[T]) {
	if env.defs == nil {
		env.defs, env.api = map[string]any{}, api
	}
	env.defs[d.Kind] = d
	k, ok := entity.Get(d.Kind)
	if !ok {
		panic("crud: unknown kind " + d.Kind)
	}
	s := shapeOf(reflect.TypeFor[T]())
	tags := []string{d.Tag}
	one := strings.TrimSuffix(d.Plural, "s")
	if strings.HasSuffix(d.Plural, "ies") {
		one = strings.TrimSuffix(d.Plural, "ies") + "y"
	}
	scope := func(p *auth.Principal, perm, where string, args []any) (string, []any) {
		if d.Scope == nil {
			return where, args
		}
		w, a := d.Scope(p, perm)
		if w == "" {
			return where, args
		}
		if where != "" {
			where += " AND "
		}
		return where + "(" + w + ")", append(args, a...)
	}
	finish := func(ctx context.Context, items []T) error {
		for i := range items {
			v := reflect.ValueOf(&items[i]).Elem()
			if d.Loaded != nil {
				if err := d.Loaded(ctx, env.DB, &items[i]); err != nil {
					return err
				}
			}
			if s.usedBy != nil {
				id, _ := field(v, "id", s.cols)
				uses, err := entity.Usage(ctx, env.DB, d.Kind, id.String())
				if err != nil {
					return err
				}
				named := Known(auth.FromContext(ctx), uses)
				u := UsedBy{Count: len(uses), First: named[:min(3, len(named))]}
				if u.First == nil {
					u.First = []entity.Use{}
				}
				v.FieldByIndex(s.usedBy).Set(reflect.ValueOf(&u))
			}
		}
		return nil
	}
	read := func(ctx context.Context, where string, args ...any) (*T, error) {
		list, err := List[T](ctx, env.DB, k.Table, where, args...)
		if err != nil {
			return nil, err
		}
		if len(list) == 0 {
			return nil, entity.ErrNotFound
		}
		if err := finish(ctx, list); err != nil {
			return nil, err
		}
		return &list[0], nil
	}
	// get reads an item that p holds perm for; one that p may only view is forbidden.
	get := func(ctx context.Context, p *auth.Principal, perm, id string) (*T, error) {
		where, args := scope(p, perm, "id = ?", []any{id})
		item, err := read(ctx, where, args...)
		if errors.Is(err, entity.ErrNotFound) && perm != d.View && d.Scope != nil && p.Can(d.View) {
			where, args = scope(p, d.View, "id = ?", []any{id})
			if _, seen := read(ctx, where, args...); seen == nil {
				return nil, auth.ErrForbidden
			}
		}
		return item, err
	}

	huma.Register(api, huma.Operation{OperationID: "list-" + d.Plural, Method: http.MethodGet, Path: d.Path, Tags: tags, Summary: "List " + d.Plural},
		func(ctx context.Context, in *ListInput) (*listOutput[T], error) {
			p := auth.FromContext(ctx)
			if err := auth.Require(p, d.View); err != nil {
				return nil, Err(err)
			}
			var conds []string
			var args []any
			for q, v := range map[string]string{"os": in.OS, "kind": in.Kind} {
				if col, ok := d.Filters[q]; ok && v != "" {
					conds, args = append(conds, col+" = ?"), append(args, v)
				}
			}
			if d.Listed != "" {
				conds = append(conds, d.Listed)
			}
			if in.Search != "" {
				conds, args = append(conds, "name LIKE ?"), append(args, "%"+in.Search+"%")
			}
			where, args := scope(p, d.View, strings.Join(conds, " AND "), args)
			list, err := List[T](ctx, env.DB, k.Table, where, args...)
			if err == nil {
				err = finish(ctx, list)
			}
			if err != nil {
				return nil, Err(err)
			}
			return &listOutput[T]{Body: list}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "get-" + one, Method: http.MethodGet, Path: d.Path + "/{id}", Tags: tags, Summary: "Get one of " + d.Plural},
		func(ctx context.Context, in *idInput) (*oneOutput[T], error) {
			p := auth.FromContext(ctx)
			if err := auth.Require(p, d.View); err != nil {
				return nil, Err(err)
			}
			item, err := get(ctx, p, d.View, in.ID)
			if err != nil {
				return nil, Err(err)
			}
			return &oneOutput[T]{Body: item}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "usage-" + one, Method: http.MethodGet, Path: d.Path + "/{id}/usage", Tags: tags, Summary: "List what links to one of " + d.Plural},
		func(ctx context.Context, in *idInput) (*usageOutput, error) {
			p := auth.FromContext(ctx)
			if err := auth.Require(p, d.View); err != nil {
				return nil, Err(err)
			}
			if _, err := get(ctx, p, d.View, in.ID); err != nil {
				return nil, Err(err)
			}
			uses, err := entity.Usage(ctx, env.DB, d.Kind, in.ID)
			return &usageOutput{Body: Known(p, uses)}, Err(err)
		})

	// save writes an item: a new one without an id. bulk only needs that nobody else is editing it.
	save := func(ctx context.Context, p *auth.Principal, id string, item *T, bulk map[string]any) (*T, error) {
		create := id == ""
		v := reflect.ValueOf(item).Elem()
		var old *T
		var err error
		if create {
			id = ids.New()
		} else {
			// Read before the transaction: the database has one connection.
			if old, err = get(ctx, p, k.Permission, id); err != nil {
				return nil, err
			}
			if bulk != nil {
				if item, err = merged(env, old, bulk); err != nil {
					return nil, err
				}
				v = reflect.ValueOf(item).Elem()
				if l, held, err := entity.LockHolder(ctx, env.DB, d.Kind, id, env.Now()); err != nil {
					return nil, err
				} else if held && l.SessionID != LockSession(p) {
					return nil, &entity.LockedError{Holder: l}
				}
			} else if err := CheckLock(ctx, env, p, d.Kind, id); err != nil {
				return nil, err
			}
		}
		tx, err := env.DB.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
		idf, _ := field(v, "id", s.cols)
		idf.SetString(id)
		if m := v.FieldByName("Meta"); m.IsValid() {
			if meta, ok := m.Addr().Interface().(*entity.Meta); ok {
				meta.Stamp(p.UserID, env.Now(), create)
			}
		}
		if d.Prepare != nil {
			if err := d.Prepare(ctx, tx, p, old, item); err != nil {
				return nil, err
			}
		}
		var after func() error
		if d.Guard != nil {
			if after, err = d.Guard(ctx, tx, p, id, old, item); err != nil {
				return nil, err
			}
		}
		if create {
			err = Insert(ctx, tx, k.Table, item)
		} else {
			err = Update(ctx, tx, k.Table, id, item)
		}
		if err != nil {
			return nil, err
		}
		if d.Saved != nil {
			if err := d.Saved(ctx, tx, p, create, item); err != nil {
				return nil, err
			}
		}
		if after != nil {
			if err := after(); err != nil {
				return nil, err
			}
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		action := d.Kind + ".updated"
		if create {
			action = d.Kind + ".created"
		}
		var details any
		if bulk != nil {
			details = bulk
		}
		env.audit(ctx, action, d.Kind+"/"+id, details)
		env.changed(ctx, d.Kind, id)
		// Without a scope: p was read before the save, which may have linked the item to p.
		return read(ctx, "id = ?", id)
	}

	if !d.NoCreate {
		huma.Register(api, huma.Operation{OperationID: "create-" + one, Method: http.MethodPost, Path: d.Path, Tags: tags, Summary: "Create one of " + d.Plural, DefaultStatus: http.StatusCreated},
			func(ctx context.Context, in *createInput[T]) (*oneOutput[T], error) {
				p := auth.FromContext(ctx)
				if err := auth.Require(p, k.Permission); err != nil {
					return nil, Err(err)
				}
				item, err := save(ctx, p, "", &in.Body, nil)
				if err != nil {
					return nil, Err(err)
				}
				return &oneOutput[T]{Body: item}, nil
			})
	}

	huma.Register(api, huma.Operation{OperationID: "update-" + one, Method: http.MethodPut, Path: d.Path + "/{id}", Tags: tags, Summary: "Replace one of " + d.Plural + " (needs the edit lock)"},
		func(ctx context.Context, in *updateInput[T]) (*oneOutput[T], error) {
			p := auth.FromContext(ctx)
			if err := auth.Require(p, k.Permission); err != nil {
				return nil, Err(err)
			}
			item, err := save(ctx, p, in.ID, &in.Body, nil)
			if err != nil {
				return nil, Err(err)
			}
			return &oneOutput[T]{Body: item}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "bulk-update-" + d.Plural, Method: http.MethodPatch, Path: d.Path, Tags: tags, Summary: "Set fields on several " + d.Plural},
		func(ctx context.Context, in *bulkInput) (*bulkOutput, error) {
			p := auth.FromContext(ctx)
			if err := auth.Require(p, k.Permission); err != nil {
				return nil, Err(err)
			}
			for f := range in.Body {
				if _, ok := columnByJSON(reflect.TypeFor[T](), s, f); !ok {
					return nil, Err(fmt.Errorf("%w: %s cannot be bulk edited", ErrBadField, f))
				}
			}
			res := BulkResult{Failed: []BulkError{}}
			if len(in.Body) == 0 {
				return &bulkOutput{Body: res}, nil
			}
			// One by one, each with the checks of a single save.
			for _, id := range in.IDs {
				if _, err := save(ctx, p, id, nil, in.Body); err != nil {
					res.Failed = append(res.Failed, BulkError{id, Err(err).Error()})
					continue
				}
				res.Done++
			}
			return &bulkOutput{Body: res}, nil
		})

	if d.NoDelete {
		return
	}
	del := func(ctx context.Context, p *auth.Principal, id string) ([]entity.Use, error) {
		old, err := get(ctx, p, k.Permission, id)
		if err != nil {
			return nil, err
		}
		if l, held, err := entity.LockHolder(ctx, env.DB, d.Kind, id, env.Now()); err == nil && held && l.SessionID != LockSession(p) {
			return nil, &entity.LockedError{Holder: l}
		}
		tx, err := env.DB.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
		var after func() error
		if d.Guard != nil {
			if after, err = d.Guard(ctx, tx, p, id, old, nil); err != nil {
				return nil, err
			}
		}
		uses, err := entity.DeleteIn(ctx, tx, d.Kind, id)
		if err != nil {
			return nil, err
		}
		if after != nil {
			if err := after(); err != nil {
				return nil, err
			}
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		if uses == nil {
			uses = []entity.Use{}
		}
		env.audit(ctx, d.Kind+".deleted", d.Kind+"/"+id, map[string]any{"removedFrom": uses})
		env.changed(ctx, d.Kind, id)
		return uses, nil
	}
	huma.Register(api, huma.Operation{OperationID: "delete-" + one, Method: http.MethodDelete, Path: d.Path + "/{id}", Tags: tags, Summary: "Delete one of " + d.Plural + " and every link to it"},
		func(ctx context.Context, in *idInput) (*deleteOutput, error) {
			p := auth.FromContext(ctx)
			if err := auth.Require(p, k.Permission); err != nil {
				return nil, Err(err)
			}
			uses, err := del(ctx, p, in.ID)
			if err != nil {
				return nil, Err(err)
			}
			return &deleteOutput{Body: DeleteResult{RemovedFrom: Known(p, uses)}}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "bulk-delete-" + d.Plural, Method: http.MethodDelete, Path: d.Path, Tags: tags, Summary: "Delete several " + d.Plural},
		func(ctx context.Context, in *bulkDeleteInput) (*bulkOutput, error) {
			p := auth.FromContext(ctx)
			if err := auth.Require(p, k.Permission); err != nil {
				return nil, Err(err)
			}
			res := BulkResult{Failed: []BulkError{}}
			for _, id := range in.IDs {
				if _, err := del(ctx, p, id); err != nil {
					res.Failed = append(res.Failed, BulkError{id, Err(err).Error()})
					continue
				}
				res.Done++
			}
			return &bulkOutput{Body: res}, nil
		})
}

// CreateIn creates one item inside the caller's transaction with the same checks
// as the create route. Call env.Created for it after the commit.
func CreateIn[T any](ctx context.Context, env *Env, tx *sql.Tx, p *auth.Principal, kind string, item *T) (string, error) {
	d, ok := env.defs[kind].(Def[T])
	if !ok {
		return "", fmt.Errorf("crud: no kind %q for %T", kind, item)
	}
	k, _ := entity.Get(kind)
	if err := auth.Require(p, k.Permission); err != nil {
		return "", err
	}
	if _, err := merged(env, item, nil); err != nil {
		return "", err
	}
	s := shapeOf(reflect.TypeFor[T]())
	v := reflect.ValueOf(item).Elem()
	id := ids.New()
	idf, err := field(v, "id", s.cols)
	if err != nil {
		return "", err
	}
	idf.SetString(id)
	if meta, ok := v.FieldByName("Meta").Addr().Interface().(*entity.Meta); ok {
		meta.Stamp(p.UserID, env.Now(), true)
	}
	if d.Prepare != nil {
		if err := d.Prepare(ctx, tx, p, nil, item); err != nil {
			return "", err
		}
	}
	var after func() error
	if d.Guard != nil {
		var err error
		if after, err = d.Guard(ctx, tx, p, id, nil, item); err != nil {
			return "", err
		}
	}
	if err := Insert(ctx, tx, k.Table, item); err != nil {
		return "", err
	}
	if after != nil {
		if err := after(); err != nil {
			return "", err
		}
	}
	if d.Saved != nil {
		return id, d.Saved(ctx, tx, p, true, item)
	}
	return id, nil
}

// merged is a copy of item with some fields changed, by JSON name, checked against the schema
// that the update route uses.
func merged[T any](env *Env, item *T, fields map[string]any) (*T, error) {
	b, err := json.Marshal(item)
	if err != nil {
		return nil, err
	}
	var plain map[string]any
	if err := json.Unmarshal(b, &plain); err != nil {
		return nil, err
	}
	maps.Copy(plain, fields)
	reg := env.api.OpenAPI().Components.Schemas
	res := huma.ValidateResult{}
	huma.Validate(reg, reg.Schema(reflect.TypeFor[T](), true, ""), huma.NewPathBuffer([]byte{}, 0), huma.ModeWriteToServer, plain, &res)
	if len(res.Errors) > 0 {
		return nil, huma.Error422UnprocessableEntity("validation failed", res.Errors...)
	}
	if b, err = json.Marshal(plain); err != nil {
		return nil, err
	}
	out := new(T)
	return out, json.Unmarshal(b, out)
}

// Created records an item made with CreateIn and tells devices and browsers.
func (e *Env) Created(ctx context.Context, kind, id string) {
	e.audit(ctx, kind+".created", kind+"/"+id, nil)
	e.changed(ctx, kind, id)
}

func hasColumn(s *shape, name string) bool {
	for _, c := range s.cols {
		if c.name == name {
			return true
		}
	}
	return false
}

func (e *Env) audit(ctx context.Context, action, target string, details any) {
	if e.Audit != nil {
		e.Audit(ctx, action, target, details)
	}
}

func (e *Env) changed(ctx context.Context, kind, id string) {
	if e.Changed != nil {
		e.Changed(ctx, kind, id)
	}
}

// LockSession is the lock owner key for a principal: the browser session,
// the token, or the forward-auth user.
func LockSession(p *auth.Principal) string {
	switch {
	case p.SessionID != "":
		return p.SessionID
	case p.TokenID != "":
		return "token:" + p.TokenID
	}
	return "user:" + p.UserID
}

// CheckLock enforces edit locks on a save: browsers must hold the lock;
// personal tokens only need nobody else to hold it.
func CheckLock(ctx context.Context, env *Env, p *auth.Principal, kind, id string) error {
	if p.TokenID != "" {
		if l, held, err := entity.LockHolder(ctx, env.DB, kind, id, env.Now()); err != nil {
			return err
		} else if held && l.SessionID != LockSession(p) {
			return &entity.LockedError{Holder: l}
		}
		return nil
	}
	return entity.CheckLock(ctx, env.DB, kind, id, LockSession(p), env.Now())
}

// Err maps package errors to HTTP errors.
func Err(err error) error {
	if err == nil {
		return nil
	}
	var se huma.StatusError
	if errors.As(err, &se) {
		return err
	}
	var le *entity.LockedError
	switch {
	case errors.Is(err, auth.ErrUnauthenticated):
		return huma.Error401Unauthorized("sign in required")
	case errors.Is(err, auth.ErrTooMuch):
		return huma.Error403Forbidden("more_than_yours: you can't give rights that you don't have yourself")
	case errors.Is(err, auth.ErrForbidden):
		return huma.Error403Forbidden("permission denied")
	case errors.Is(err, entity.ErrNotFound), errors.Is(err, sql.ErrNoRows):
		return huma.Error404NotFound("not found")
	case errors.As(err, &le):
		return huma.Error409Conflict("locked", &huma.ErrorDetail{Location: "lock", Message: le.Holder.UserID, Value: le.Holder.ExpiresAt})
	case errors.Is(err, entity.ErrNoLock):
		return huma.Error409Conflict("no_lock: open the item for editing first")
	case errors.Is(err, entity.ErrProtected):
		return huma.Error409Conflict(err.Error())
	case errors.Is(err, ErrBadField):
		return huma.Error422UnprocessableEntity(err.Error())
	case isConstraint(err):
		// Checks before the write should have caught this. The person gets the place and
		// a plain reason; the database's own words go to the log.
		slog.Warn("the database refused a save", "error", err)
		where, code, m := "body", "not_accepted", err.Error()
		var re *RowError
		if errors.As(err, &re) {
			where += "." + re.Field
		}
		switch {
		case strings.Contains(m, "UNIQUE"):
			code = "duplicate"
		case strings.Contains(m, "FOREIGN KEY"):
			code = "gone"
		case strings.Contains(m, "does not match"):
			code = "wrong_kind"
		}
		return huma.Error422UnprocessableEntity("invalid", &huma.ErrorDetail{Location: where, Message: code})
	}
	return err
}

func isConstraint(err error) bool {
	m := err.Error()
	return strings.Contains(m, "constraint failed") || strings.Contains(m, "RAISE") || strings.Contains(m, "cannot be deleted") ||
		strings.Contains(m, "does not match")
}
