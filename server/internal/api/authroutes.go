package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
)

type ProvidersOutput struct {
	Body struct {
		Builtin bool `json:"builtin"`
		OIDC    bool `json:"oidc"`
		Forward bool `json:"forward"`
	}
}

type LoginInput struct {
	Body struct {
		Username string `json:"username" minLength:"1" maxLength:"64"`
		Password string `json:"password" minLength:"1" maxLength:"256"`
	}
}

type Me struct {
	ID          string   `json:"id"`
	DisplayName string   `json:"displayName"`
	Email       string   `json:"email"`
	Role        string   `json:"role" enum:"admin,approver,viewer,none"`
	Provider    string   `json:"provider,omitempty" enum:"builtin,oidc,forward"`
	Color       string   `json:"color"`
	ChildIDs    []string `json:"childIds" doc:"Children this guardian looks after (admins see every child regardless)"`
}

type MeOutput struct{ Body Me }

func (s *Server) meFrom(ctx context.Context, p *auth.Principal) (Me, error) {
	m := Me{ID: p.GuardianID, DisplayName: p.DisplayName, Email: p.Email, Role: p.Role, Provider: p.Provider}
	_ = s.d.DB.QueryRowContext(ctx, `SELECT color FROM guardian WHERE id = ?`, p.GuardianID).Scan(&m.Color)
	var err error
	m.ChildIDs, err = s.linkedChildren(ctx, p.GuardianID)
	return m, err
}

type OIDCStartInput struct {
	ReturnTo string `query:"returnTo" doc:"Local path to return to after login"`
}

type OIDCCallbackInput struct {
	State string `query:"state"`
	Code  string `query:"code"`
	Error string `query:"error"`
}

func (s *Server) registerAuth(a huma.API) {
	huma.Register(a, huma.Operation{
		OperationID: "get-auth-providers", Method: http.MethodGet, Path: "/api/v1/auth/providers",
		Summary: "Enabled sign-in methods", Tags: []string{"Auth"},
	}, func(ctx context.Context, _ *struct{}) (*ProvidersOutput, error) {
		out := &ProvidersOutput{}
		c := s.d.Auth.Cfg.Auth
		out.Body.Builtin, out.Body.OIDC, out.Body.Forward = c.Builtin.Enabled, c.OIDC.Enabled, c.ForwardAuth.Enabled
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "login", Method: http.MethodPost, Path: "/api/v1/auth/login",
		Summary: "Sign in with a built-in account", Tags: []string{"Auth"},
	}, func(ctx context.Context, in *LoginInput) (*MeOutput, error) {
		if !s.d.Auth.Cfg.Auth.Builtin.Enabled {
			return nil, huma.Error404NotFound("built-in accounts are disabled")
		}
		p, err := s.d.Auth.LoginBuiltin(ctx, in.Body.Username, in.Body.Password)
		if errors.Is(err, auth.ErrBadCredentials) {
			return nil, huma.Error401Unauthorized(err.Error())
		}
		if err != nil {
			return nil, err
		}
		m, err := s.meFrom(ctx, p)
		return &MeOutput{Body: m}, err
	})

	huma.Register(a, huma.Operation{
		OperationID: "logout", Method: http.MethodPost, Path: "/api/v1/auth/logout",
		Summary: "Sign out", Tags: []string{"Auth"}, DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		return nil, s.d.Auth.Logout(ctx)
	})

	huma.Register(a, secured(huma.Operation{
		OperationID: "get-me", Method: http.MethodGet, Path: "/api/v1/me",
		Summary: "The signed-in guardian", Tags: []string{"Auth"},
	}, auth.RoleNone), func(ctx context.Context, _ *struct{}) (*MeOutput, error) {
		p, err := requireRole(ctx, auth.RoleNone)
		if err != nil {
			return nil, err
		}
		m, err := s.meFrom(ctx, p)
		return &MeOutput{Body: m}, err
	})

	huma.Register(a, huma.Operation{
		OperationID: "oidc-start", Method: http.MethodGet, Path: "/api/v1/auth/oidc/start",
		Summary: "Begin OIDC sign-in (redirects to the identity provider)", Tags: []string{"Auth"},
		Responses: map[string]*huma.Response{"302": {Description: "Redirect to the identity provider"}},
	}, func(ctx context.Context, in *OIDCStartInput) (*Redirect, error) {
		to, err := s.d.Auth.StartOIDC(ctx, in.ReturnTo)
		if err != nil {
			return nil, huma.Error404NotFound(err.Error())
		}
		return redirect(to), nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "oidc-callback", Method: http.MethodGet, Path: "/api/v1/auth/oidc/callback",
		Summary: "OIDC redirect target", Tags: []string{"Auth"},
		Responses: map[string]*huma.Response{"302": {Description: "Redirect back into the web UI"}},
	}, func(ctx context.Context, in *OIDCCallbackInput) (*Redirect, error) {
		if in.Error != "" {
			return redirect("/login?error=" + url.QueryEscape(in.Error)), nil
		}
		to, err := s.d.Auth.FinishOIDC(ctx, in.State, in.Code)
		if err != nil {
			return redirect("/login?error=" + url.QueryEscape(err.Error())), nil
		}
		return redirect(to), nil
	})
}
