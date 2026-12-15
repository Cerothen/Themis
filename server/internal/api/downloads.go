package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/apkstamp"
	"github.com/Cerothen/themis/server/internal/auth"
)

// ReleaseAPK is the file the server stamps, inside dataDir.
const ReleaseAPK = "apk/release.apk"

type APKStatusOutput struct {
	Body struct {
		Available bool   `json:"available" doc:"A release APK is present in the data directory"`
		Path      string `json:"path" doc:"Where the server looks for it"`
		Size      int64  `json:"size,omitempty"`
	}
}

type StampInput struct {
	Body struct {
		Preset json.RawMessage `json:"preset,omitempty" doc:"Settings for the device, e.g. child assignment and control type"`
	}
}

type APKFileOutput struct {
	ContentType        string `header:"Content-Type"`
	ContentDisposition string `header:"Content-Disposition"`
	Body               []byte
}

// StampedConfig is what the app reads from its own signing block.
type StampedConfig struct {
	V             int             `json:"v"`
	URL           string          `json:"url"`
	Token         string          `json:"token"`
	CAFingerprint string          `json:"ca,omitempty"`
	Preset        json.RawMessage `json:"preset,omitempty"`
}

func (s *Server) registerDownloads(a huma.API) {
	huma.Register(a, secured(huma.Operation{
		OperationID: "get-apk-status", Method: http.MethodGet, Path: "/api/v1/downloads/apk",
		Summary: "Whether a release APK is available to hand out", Tags: []string{"Downloads"},
	}, auth.RoleApprover), func(ctx context.Context, _ *struct{}) (*APKStatusOutput, error) {
		if _, err := requireRole(ctx, auth.RoleApprover); err != nil {
			return nil, err
		}
		out := &APKStatusOutput{}
		out.Body.Path = filepath.Join(s.d.DataDir, ReleaseAPK)
		if fi, err := os.Stat(out.Body.Path); err == nil {
			out.Body.Available, out.Body.Size = true, fi.Size()
		}
		return out, nil
	})

	huma.Register(a, secured(huma.Operation{
		OperationID: "download-stamped-apk", Method: http.MethodPost, Path: "/api/v1/downloads/apk/stamped",
		Summary:     "Download the app preconfigured for this server",
		Description: "Creates a single-use enrollment token and writes it, the server URL, the CA pin and the preset into the APK's signing block. The APK signature stays valid.",
		Tags:        []string{"Downloads"},
		Responses:   map[string]*huma.Response{"200": {Description: "The stamped APK", Content: map[string]*huma.MediaType{"application/vnd.android.package-archive": {}}}},
	}, auth.RoleApprover), func(ctx context.Context, in *StampInput) (*APKFileOutput, error) {
		p, err := requireRole(ctx, auth.RoleApprover)
		if err != nil {
			return nil, err
		}
		src, err := os.ReadFile(filepath.Join(s.d.DataDir, ReleaseAPK))
		if errors.Is(err, os.ErrNotExist) {
			return nil, huma.Error404NotFound("no release APK in the data directory (" + ReleaseAPK + ")")
		}
		if err != nil {
			return nil, err
		}
		e, err := s.d.Devices.CreateEnrollment(ctx, p.GuardianID, in.Body.Preset)
		if err != nil {
			return nil, err
		}
		cfg, _ := json.Marshal(StampedConfig{V: 1, URL: s.baseURL(ctx), Token: e.Token, CAFingerprint: s.d.CAFingerprint, Preset: e.Preset})
		out, err := apkstamp.Stamp(src, cfg)
		if err != nil {
			return nil, huma.Error422UnprocessableEntity(err.Error())
		}
		return &APKFileOutput{
			ContentType:        "application/vnd.android.package-archive",
			ContentDisposition: `attachment; filename="app-preconfigured.apk"`,
			Body:               out,
		}, nil
	})
}
