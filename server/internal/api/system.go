package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/capabilities"
	"github.com/Cerothen/themis/server/internal/version"
)

type VersionOutput struct {
	Body struct {
		Server  string `json:"server" doc:"Server version, e.g. s26.12.142002" example:"s26.12.142002"`
		Commit  string `json:"commit"`
		BuiltAt string `json:"builtAt"`
		Product string `json:"product" doc:"Configured product name for branding"`
		TLS     struct {
			Mode          string `json:"mode" enum:"proxy,self-signed,files"`
			CAFingerprint string `json:"caFingerprint,omitempty" doc:"SHA-256 of the self-signed CA, for devices to pin"`
		} `json:"tls"`
	}
}

type CapabilitiesOutput struct {
	Body capabilities.Matrix
}

type SetupStatusOutput struct {
	Body struct {
		NeedsSetup bool `json:"needsSetup" doc:"True until the first admin account exists"`
	}
}

type SetupInput struct {
	Body struct {
		Username    string `json:"username" minLength:"1" maxLength:"64"`
		DisplayName string `json:"displayName,omitempty" maxLength:"100"`
		Password    string `json:"password" minLength:"10" maxLength:"256"`
	}
}

type GuardianIDOutput struct {
	Body struct {
		ID string `json:"id"`
	}
}

func (s *Server) registerSystem(a huma.API) {
	huma.Register(a, huma.Operation{
		OperationID: "get-version", Method: http.MethodGet, Path: "/api/v1/system/version",
		Summary: "Server version and TLS info", Tags: []string{"System"},
	}, func(ctx context.Context, _ *struct{}) (*VersionOutput, error) {
		out := &VersionOutput{}
		out.Body.Server, out.Body.Commit, out.Body.BuiltAt = version.Version, version.Commit, version.BuiltAt
		out.Body.Product = s.d.ProductName
		out.Body.TLS.Mode, out.Body.TLS.CAFingerprint = s.d.TLSMode, s.d.CAFingerprint
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-capabilities", Method: http.MethodGet, Path: "/api/v1/system/capabilities",
		Summary: "Device capability matrix", Description: "What each feature supports per control tier, Android version and iPadOS.",
		Tags: []string{"System"},
	}, func(ctx context.Context, _ *struct{}) (*CapabilitiesOutput, error) {
		return &CapabilitiesOutput{Body: capabilities.Get()}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-setup", Method: http.MethodGet, Path: "/api/v1/system/setup",
		Summary: "Whether first-run setup is needed", Tags: []string{"System"},
	}, func(ctx context.Context, _ *struct{}) (*SetupStatusOutput, error) {
		n, err := s.d.Auth.GuardianCount(ctx)
		if err != nil {
			return nil, err
		}
		out := &SetupStatusOutput{}
		out.Body.NeedsSetup = n == 0
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "post-setup", Method: http.MethodPost, Path: "/api/v1/system/setup",
		Summary: "Create the first admin", Description: "Only works while no guardian exists. Signs the new admin in.",
		Tags: []string{"System"}, DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *SetupInput) (*GuardianIDOutput, error) {
		n, err := s.d.Auth.GuardianCount(ctx)
		if err != nil {
			return nil, err
		}
		if n > 0 {
			return nil, huma.Error409Conflict("setup is already complete")
		}
		id, err := s.d.Auth.CreateBuiltinUser(ctx, in.Body.Username, in.Body.DisplayName, in.Body.Password, "admin")
		if err != nil {
			return nil, huma.Error422UnprocessableEntity(err.Error())
		}
		if err := s.d.Auth.StartSession(ctx, id); err != nil {
			return nil, err
		}
		out := &GuardianIDOutput{}
		out.Body.ID = id
		return out, nil
	})
}
