package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"

	"github.com/Cerothen/themis/server/internal/apkstamp"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/release"
)

// ReleaseAPK is the file the server stamps and devices update from, inside dataDir.
const ReleaseAPK = release.Path

type APKStatusOutput struct {
	Body APKStatus
}

type APKStatus struct {
	Available bool          `json:"available" doc:"A release APK is present in the data directory"`
	Path      string        `json:"path" doc:"Where the server looks for it"`
	Size      int64         `json:"size,omitempty"`
	Release   *release.Info `json:"release,omitempty" doc:"Package and version of the release, when it could be read"`
	Error     string        `json:"error,omitempty" doc:"Why the file could not be read as an APK"`
}

func (s *Server) apkStatus() APKStatus {
	st := APKStatus{Path: s.d.Release.File()}
	if fi, err := os.Stat(st.Path); err == nil {
		st.Available, st.Size = true, fi.Size()
		if info, err := s.d.Release.Info(); err == nil {
			st.Release = info
		} else {
			st.Error = err.Error()
		}
	}
	return st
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
		return &APKStatusOutput{Body: s.apkStatus()}, nil
	})

	huma.Register(a, secured(huma.Operation{
		OperationID: "upload-release-apk", Method: http.MethodPut, Path: "/api/v1/downloads/apk",
		Summary:     "Replace the app release that tablets enroll with and update to",
		Description: "Send the signed release APK as the raw body. It must have the same package ID as the current release. Tablets update to it at their next check-in (silently as Device Owner). It must also be signed with the same key, or Android refuses the update.",
		Tags:        []string{"Downloads"}, MaxBodyBytes: release.MaxSize,
	}, auth.RoleAdmin), func(ctx context.Context, in *struct {
		RawBody []byte `contentType:"application/vnd.android.package-archive"`
	}) (*APKStatusOutput, error) {
		if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
			return nil, err
		}
		dir := filepath.Dir(s.d.Release.File())
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
		tmp, err := os.CreateTemp(dir, "upload-*.apk")
		if err != nil {
			return nil, err
		}
		defer os.Remove(tmp.Name())
		_, werr := tmp.Write(in.RawBody)
		if cerr := tmp.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			return nil, werr
		}
		info, err := s.d.Release.Replace(tmp.Name())
		if err != nil {
			return nil, huma.Error422UnprocessableEntity(err.Error())
		}
		s.audit(ctx, "release.upload", info.VersionName)
		s.d.Hub.NotifyDevices("app.updated")
		return &APKStatusOutput{Body: s.apkStatus()}, nil
	})

	huma.Register(a, deviceOp(huma.Operation{
		OperationID: "device-latest-app", Method: http.MethodGet, Path: "/api/device/v1/app/latest",
		Summary: "The app release this server offers", Description: "404 when the server has none.",
	}), func(ctx context.Context, _ *struct{}) (*struct{ Body release.Info }, error) {
		if _, err := requireDevice(ctx); err != nil {
			return nil, err
		}
		info, err := s.d.Release.Info()
		if errors.Is(err, release.ErrNone) {
			return nil, huma.Error404NotFound("no release APK on this server")
		}
		if err != nil {
			return nil, err
		}
		return &struct{ Body release.Info }{Body: *info}, nil
	})

	huma.Register(a, deviceOp(huma.Operation{
		OperationID: "device-download-app", Method: http.MethodGet, Path: "/api/device/v1/app/apk",
		Summary:   "Download the release APK for a self-update",
		Responses: map[string]*huma.Response{"200": {Description: "The APK", Content: map[string]*huma.MediaType{"application/vnd.android.package-archive": {}}}},
	}), func(ctx context.Context, _ *struct{}) (*huma.StreamResponse, error) {
		if _, err := requireDevice(ctx); err != nil {
			return nil, err
		}
		f, err := os.Open(s.d.Release.File())
		if errors.Is(err, os.ErrNotExist) {
			return nil, huma.Error404NotFound("no release APK on this server")
		}
		if err != nil {
			return nil, err
		}
		return &huma.StreamResponse{Body: func(hc huma.Context) {
			defer f.Close()
			if fi, err := f.Stat(); err == nil {
				hc.SetHeader("Content-Length", strconv.FormatInt(fi.Size(), 10))
			}
			hc.SetHeader("Content-Type", "application/vnd.android.package-archive")
			io.Copy(hc.BodyWriter(), f)
		}}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "download-app", Method: http.MethodGet, Path: "/app",
		Summary:     "Download the current tablet app release",
		Description: "Public, so a tablet's browser can fetch it before it has any account: the plain uploaded release, with no enrollment token or server settings in it (use the preconfigured download for that). Supports range requests. 404 when no release has been uploaded.",
		Tags:        []string{"Downloads"},
		Responses:   map[string]*huma.Response{"200": {Description: "The APK", Content: map[string]*huma.MediaType{"application/vnd.android.package-archive": {}}}},
	}, func(ctx context.Context, _ *struct{}) (*huma.StreamResponse, error) {
		f, err := os.Open(s.d.Release.File())
		if errors.Is(err, os.ErrNotExist) {
			return nil, huma.Error404NotFound("no app release has been uploaded to this server")
		}
		if err != nil {
			return nil, err
		}
		name := "app.apk"
		if info, err := s.d.Release.Info(); err == nil && info.VersionName != "" {
			name = "app-" + safeFileName(info.VersionName) + ".apk"
		}
		return &huma.StreamResponse{Body: func(hc huma.Context) {
			defer f.Close()
			fi, err := f.Stat()
			if err != nil {
				hc.SetStatus(http.StatusInternalServerError)
				return
			}
			r, w := humachi.Unwrap(hc)
			w.Header().Set("Content-Type", "application/vnd.android.package-archive")
			w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeContent(w, r, name, fi.ModTime(), f)
		}}, nil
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
		src, err := os.ReadFile(s.d.Release.File())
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

// safeFileName keeps letters, digits, '.', '-' and '_' for a download's file name.
func safeFileName(v string) string {
	b := []byte{}
	for _, c := range []byte(v) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-' || c == '_' {
			b = append(b, c)
		}
	}
	return string(b)
}
