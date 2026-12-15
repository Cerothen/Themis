package api

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
)

type Guardian struct {
	ID          string   `json:"id"`
	DisplayName string   `json:"displayName"`
	Email       string   `json:"email"`
	Role        string   `json:"role" enum:"admin,approver,viewer,none"`
	Disabled    bool     `json:"disabled"`
	Color       string   `json:"color" doc:"#rrggbb, or empty for an automatic colour"`
	ChildIDs    []string `json:"childIds" doc:"Children this guardian looks after. Non-admins see only these"`
	Providers   []string `json:"providers"`
	CreatedAt   string   `json:"createdAt" format:"date-time"`
}

type GuardianListOutput struct {
	Body struct {
		Items []Guardian `json:"items"`
	}
}

type GuardianCreateInput struct {
	Body struct {
		Username    string `json:"username" minLength:"1" maxLength:"64"`
		DisplayName string `json:"displayName,omitempty" maxLength:"100"`
		Password    string `json:"password" minLength:"10" maxLength:"256"`
		Role        string `json:"role" enum:"admin,approver,viewer"`
	}
}

type GuardianPatchInput struct {
	ID   string `path:"id"`
	Body struct {
		DisplayName *string `json:"displayName,omitempty" maxLength:"100"`
		Role        *string `json:"role,omitempty" enum:"admin,approver,viewer,none"`
		Disabled    *bool   `json:"disabled,omitempty"`
		Color       *string `json:"color,omitempty" pattern:"^(#[0-9a-fA-F]{6})?$"`
	}
}

type GuardianOutput struct{ Body Guardian }

func (s *Server) registerGuardians(a huma.API) {
	huma.Register(a, secured(huma.Operation{
		OperationID: "list-guardians", Method: http.MethodGet, Path: "/api/v1/guardians",
		Summary: "List guardians", Tags: []string{"Guardians"},
	}, auth.RoleAdmin), func(ctx context.Context, _ *struct{}) (*GuardianListOutput, error) {
		if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
			return nil, err
		}
		rows, err := s.d.DB.QueryContext(ctx, `
			SELECT g.id, g.display_name, g.email, g.role, g.disabled, g.color, g.created_at,
			       coalesce((SELECT group_concat(provider) FROM guardian_identity WHERE guardian_id = g.id), '')
			FROM guardian g ORDER BY g.display_name`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := &GuardianListOutput{}
		out.Body.Items = []Guardian{}
		for rows.Next() {
			g, err := scanGuardian(rows)
			if err != nil {
				return nil, err
			}
			out.Body.Items = append(out.Body.Items, g)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		rows.Close()
		for i := range out.Body.Items {
			if out.Body.Items[i].ChildIDs, err = s.linkedChildren(ctx, out.Body.Items[i].ID); err != nil {
				return nil, err
			}
		}
		return out, nil
	})

	huma.Register(a, secured(huma.Operation{
		OperationID: "create-guardian", Method: http.MethodPost, Path: "/api/v1/guardians",
		Summary: "Create a built-in account", Tags: []string{"Guardians"}, DefaultStatus: http.StatusCreated,
	}, auth.RoleAdmin), func(ctx context.Context, in *GuardianCreateInput) (*GuardianOutput, error) {
		if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
			return nil, err
		}
		id, err := s.d.Auth.CreateBuiltinUser(ctx, in.Body.Username, in.Body.DisplayName, in.Body.Password, in.Body.Role)
		if err != nil {
			return nil, huma.Error422UnprocessableEntity(err.Error())
		}
		return s.getGuardian(ctx, id)
	})

	huma.Register(a, secured(huma.Operation{
		OperationID: "update-guardian", Method: http.MethodPatch, Path: "/api/v1/guardians/{id}",
		Summary: "Change a guardian's name, role or disabled flag", Tags: []string{"Guardians"},
	}, auth.RoleAdmin), func(ctx context.Context, in *GuardianPatchInput) (*GuardianOutput, error) {
		me, err := requireRole(ctx, auth.RoleAdmin)
		if err != nil {
			return nil, err
		}
		if in.ID == me.GuardianID && ((in.Body.Role != nil && *in.Body.Role != auth.RoleAdmin) || (in.Body.Disabled != nil && *in.Body.Disabled)) {
			return nil, huma.Error422UnprocessableEntity("you can't demote or disable yourself")
		}
		if _, err := s.getGuardian(ctx, in.ID); err != nil {
			return nil, err
		}
		if in.Body.DisplayName != nil {
			if _, err := s.d.DB.ExecContext(ctx, `UPDATE guardian SET display_name = ? WHERE id = ?`, *in.Body.DisplayName, in.ID); err != nil {
				return nil, err
			}
		}
		if in.Body.Role != nil {
			if _, err := s.d.DB.ExecContext(ctx, `UPDATE guardian SET role = ? WHERE id = ?`, *in.Body.Role, in.ID); err != nil {
				return nil, err
			}
		}
		if in.Body.Color != nil {
			if _, err := s.d.DB.ExecContext(ctx, `UPDATE guardian SET color = ? WHERE id = ?`, *in.Body.Color, in.ID); err != nil {
				return nil, err
			}
		}
		if in.Body.Disabled != nil {
			if _, err := s.d.DB.ExecContext(ctx, `UPDATE guardian SET disabled = ? WHERE id = ?`, *in.Body.Disabled, in.ID); err != nil {
				return nil, err
			}
		}
		return s.getGuardian(ctx, in.ID)
	})

	huma.Register(a, secured(huma.Operation{
		OperationID: "set-guardian-children", Method: http.MethodPut, Path: "/api/v1/guardians/{id}/children",
		Summary: "Set which children a guardian looks after", Description: "Non-admins see only these children, their schedules, reports and tablets.", Tags: []string{"Guardians"},
	}, auth.RoleAdmin), func(ctx context.Context, in *struct {
		ID   string `path:"id"`
		Body struct {
			ChildIDs []string `json:"childIds" maxItems:"100"`
		}
	}) (*GuardianOutput, error) {
		if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
			return nil, err
		}
		if _, err := s.getGuardian(ctx, in.ID); err != nil {
			return nil, err
		}
		tx, err := s.d.DB.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, `DELETE FROM guardian_child WHERE guardian_id = ?`, in.ID); err != nil {
			return nil, err
		}
		for _, c := range in.Body.ChildIDs {
			res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO guardian_child (guardian_id, child_id) SELECT ?, id FROM child WHERE id = ?`, in.ID, c)
			if err != nil {
				return nil, err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				var dup int
				_ = tx.QueryRowContext(ctx, `SELECT count(*) FROM guardian_child WHERE guardian_id = ? AND child_id = ?`, in.ID, c).Scan(&dup)
				if dup == 0 {
					return nil, huma.Error422UnprocessableEntity("unknown child " + c)
				}
			}
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		s.audit(ctx, "guardian.children", in.ID)
		return s.getGuardian(ctx, in.ID)
	})
}

type scanner interface{ Scan(...any) error }

func scanGuardian(r scanner) (Guardian, error) {
	var g Guardian
	var providers string
	if err := r.Scan(&g.ID, &g.DisplayName, &g.Email, &g.Role, &g.Disabled, &g.Color, &g.CreatedAt, &providers); err != nil {
		return g, err
	}
	g.Providers = splitComma(providers)
	return g, nil
}

func splitComma(s string) []string {
	out := []string{}
	start := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ',' {
			if i > start {
				out = append(out, s[start:i])
			}
			start = i + 1
		}
	}
	return out
}

func (s *Server) getGuardian(ctx context.Context, id string) (*GuardianOutput, error) {
	row := s.d.DB.QueryRowContext(ctx, `
		SELECT g.id, g.display_name, g.email, g.role, g.disabled, g.color, g.created_at,
		       coalesce((SELECT group_concat(provider) FROM guardian_identity WHERE guardian_id = g.id), '')
		FROM guardian g WHERE g.id = ?`, id)
	g, err := scanGuardian(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, huma.Error404NotFound("guardian not found")
	}
	if err != nil {
		return nil, err
	}
	if g.ChildIDs, err = s.linkedChildren(ctx, g.ID); err != nil {
		return nil, err
	}
	return &GuardianOutput{Body: g}, nil
}
