package v1

import (
	"context"
	"database/sql"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/ids"
	"github.com/Cerothen/themis/server/internal/policyspec"
)

// The states of the first setup.
const (
	setupNew     = "new"
	setupStarted = "started"
	setupDone    = "done"
)

const settingSetup = "setup"

// Setup is how far the first setup of this server is.
type Setup struct {
	State    string        `json:"state" enum:"new,started,done" doc:"new: nobody has begun, the web app opens it by itself; started: begun or put off; done: finished, or a server from before the setup existed"`
	Examples *SetupExample `json:"examples,omitempty" readOnly:"true" doc:"What the setup made for a start with examples and is still there"`
}

// SetupExample names what a start with examples has made, as far as it still exists.
type SetupExample struct {
	ChildID  string            `json:"childId,omitempty"`
	DeviceID string            `json:"deviceId,omitempty"`
	Policies map[string]string `json:"policies" doc:"Policy ids by the id of their starter template"`
	ChoreIDs []string          `json:"choreIds"`
}

type setupOut struct{ Body *Setup }

// readSetup reads the state without what has been deleted since.
func readSetup(ctx context.Context, q entity.Querier) (*Setup, error) {
	s := &Setup{State: setupNew}
	if _, err := GetSetting(ctx, q, settingSetup, s); err != nil || s.Examples == nil {
		return s, err
	}
	var err error
	has := func(kind, id string) bool {
		if err != nil || id == "" {
			return false
		}
		k, _ := entity.Get(kind)
		var yes bool
		err = q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM `+k.Table+` WHERE id = ?)`, id).Scan(&yes)
		return yes
	}
	e := s.Examples
	if !has("child", e.ChildID) {
		e.ChildID = ""
	}
	if !has("device", e.DeviceID) {
		e.DeviceID = ""
	}
	for t, id := range e.Policies {
		if !has("policy", id) {
			delete(e.Policies, t)
		}
	}
	e.ChoreIDs = slices.DeleteFunc(e.ChoreIDs, func(id string) bool { return !has("chore", id) })
	return s, err
}

type madeItem struct{ kind, id string }

// makeExamples creates the starter policies and an example child, device and chores.
func (d *Deps) makeExamples(ctx context.Context, tx *sql.Tx, p *auth.Principal) (*SetupExample, []madeItem, error) {
	ex, err := policyspec.LoadExamples()
	if err != nil {
		return nil, nil, err
	}
	templates, err := policyspec.Templates()
	if err != nil {
		return nil, nil, err
	}
	var made []madeItem
	out := &SetupExample{Policies: map[string]string{}, ChoreIDs: []string{}}
	for _, t := range templates {
		m, err := d.importPolicy(ctx, tx, p, t)
		if err != nil {
			return nil, nil, err
		}
		for _, x := range m.made {
			made = append(made, madeItem{x.kind, x.id})
		}
		out.Policies[t.ID] = m.out.ID
	}

	child := &Child{Meta: entity.Meta{Name: ex.Child.Name, Color: ex.Child.Color}, Grade: ex.Child.Grade, AvatarKind: "symbol", AvatarSymbol: ex.Child.AvatarSymbol, Arcade: []ArcadeItem{}}
	for _, key := range ex.Child.FreeTime {
		var id string
		if err := tx.QueryRowContext(ctx, `SELECT id FROM game WHERE key = ?`, key).Scan(&id); err != nil {
			return nil, nil, err
		}
		child.Arcade = append(child.Arcade, ArcadeItem{GameID: &id})
	}
	if out.ChildID, err = crud.CreateIn(ctx, d.env, tx, p, "child", child); err != nil {
		return nil, nil, err
	}
	made = append(made, madeItem{"child", out.ChildID})
	for i, t := range ex.Child.Policies {
		if _, err := tx.ExecContext(ctx, `INSERT INTO policy_link (policy_id, child_id, position) VALUES (?, ?, ?)`, out.Policies[t], out.ChildID, i); err != nil {
			return nil, nil, err
		}
	}

	// An empty key: nothing can sign in as this device.
	out.DeviceID = ids.New()
	if _, err := tx.ExecContext(ctx, `INSERT INTO device (id, name, os, manufacturer, model, os_version, sdk, control_tier, public_key, example, created_by, updated_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, x'', 1, ?, ?)`,
		out.DeviceID, ex.Device.Name, ex.Device.OS, ex.Device.Manufacturer, ex.Device.Model, ex.Device.OSVersion, ex.Device.SDK, ex.Device.Tier, p.UserID, p.UserID); err != nil {
		return nil, nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO device_assignment (device_id, login_mode, default_child_id) VALUES (?, 'default_child', ?)`, out.DeviceID, out.ChildID); err != nil {
		return nil, nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO device_assignment_child (device_id, child_id) VALUES (?, ?)`, out.DeviceID, out.ChildID); err != nil {
		return nil, nil, err
	}
	for _, name := range ex.Device.SoftwareGroups {
		if _, err := tx.ExecContext(ctx, `INSERT INTO device_software (device_id, software_group_id) SELECT ?, id FROM software_group WHERE name = ? AND os = ? LIMIT 1`, out.DeviceID, name, ex.Device.OS); err != nil {
			return nil, nil, err
		}
	}
	made = append(made, madeItem{"device", out.DeviceID})

	for _, c := range ex.Chores {
		id, err := crud.CreateIn(ctx, d.env, tx, p, "chore", &Chore{Meta: entity.Meta{Name: c.Name}, RewardSeconds: c.RewardSeconds, Days: c.Days, Kind: c.Kind, Children: []ChildLink{{ChildID: out.ChildID}}})
		if err != nil {
			return nil, nil, err
		}
		out.ChoreIDs = append(out.ChoreIDs, id)
		made = append(made, madeItem{"chore", id})
	}
	return out, made, nil
}

func registerSetup(api huma.API, d *Deps) {
	tags := []string{"Setup"}

	huma.Register(api, huma.Operation{OperationID: "get-setup", Method: http.MethodGet, Path: Prefix + "/setup", Tags: tags, Summary: "How far the first setup is (administrators only)"},
		func(ctx context.Context, _ *struct{}) (*setupOut, error) {
			if _, err := adminOnly(ctx); err != nil {
				return nil, err
			}
			s, err := readSetup(ctx, d.DB)
			return &setupOut{s}, err
		})

	huma.Register(api, huma.Operation{OperationID: "set-setup", Method: http.MethodPut, Path: Prefix + "/setup", Tags: tags, Summary: "Put off, finish or reopen the first setup (administrators only)"},
		func(ctx context.Context, in *struct{ Body Setup }) (*setupOut, error) {
			p, err := adminOnly(ctx)
			if err != nil {
				return nil, err
			}
			tx, err := d.DB.BeginTx(ctx, nil)
			if err != nil {
				return nil, err
			}
			defer tx.Rollback()
			s, err := readSetup(ctx, tx)
			if err != nil {
				return nil, err
			}
			s.State = in.Body.State
			if err := PutSetting(ctx, tx, settingSetup, p.UserID, s, d.Now()); err != nil {
				return nil, err
			}
			return &setupOut{s}, tx.Commit()
		})

	huma.Register(api, huma.Operation{OperationID: "create-examples", Method: http.MethodPost, Path: Prefix + "/setup/examples", Tags: tags, DefaultStatus: http.StatusCreated,
		Summary: "Make the starter policies, an example child, an example device and example chores. 409 not_empty when there is a child or a device already (administrators only)"},
		func(ctx context.Context, _ *struct{}) (*setupOut, error) {
			p, err := adminOnly(ctx)
			if err != nil {
				return nil, err
			}
			tx, err := d.DB.BeginTx(ctx, nil)
			if err != nil {
				return nil, err
			}
			defer tx.Rollback()
			var used bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM child) OR EXISTS (SELECT 1 FROM device)`).Scan(&used); err != nil {
				return nil, err
			}
			if used {
				return nil, huma.Error409Conflict("not_empty")
			}
			ex, made, err := d.makeExamples(ctx, tx, p)
			if err != nil {
				return nil, crud.Err(err)
			}
			s := &Setup{State: setupStarted, Examples: ex}
			if err := PutSetting(ctx, tx, settingSetup, p.UserID, s, d.Now()); err != nil {
				return nil, err
			}
			if err := tx.Commit(); err != nil {
				return nil, err
			}
			for _, m := range made {
				d.env.Created(ctx, m.kind, m.id)
			}
			return &setupOut{s}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "delete-examples", Method: http.MethodDelete, Path: Prefix + "/setup/examples", Tags: tags,
		Summary: "Remove the example child and the example device. Policies and chores stay (administrators only)"},
		func(ctx context.Context, _ *struct{}) (*setupOut, error) {
			p, err := adminOnly(ctx)
			if err != nil {
				return nil, err
			}
			tx, err := d.DB.BeginTx(ctx, nil)
			if err != nil {
				return nil, err
			}
			defer tx.Rollback()
			s, err := readSetup(ctx, tx)
			if err != nil {
				return nil, err
			}
			var gone []madeItem
			if s.Examples != nil {
				gone = []madeItem{{"device", s.Examples.DeviceID}, {"child", s.Examples.ChildID}}
				gone = slices.DeleteFunc(gone, func(m madeItem) bool { return m.id == "" })
				for _, m := range gone {
					if _, err := entity.DeleteIn(ctx, tx, m.kind, m.id); err != nil {
						return nil, crud.Err(err)
					}
				}
				s.Examples.ChildID, s.Examples.DeviceID = "", ""
				if err := PutSetting(ctx, tx, settingSetup, p.UserID, s, d.Now()); err != nil {
					return nil, err
				}
			}
			if err := tx.Commit(); err != nil {
				return nil, err
			}
			for _, m := range gone {
				d.Audit(ctx, m.kind+".deleted", m.kind+"/"+m.id, nil)
				d.Changed(ctx, m.kind, m.id)
			}
			return &setupOut{s}, nil
		})
}
