package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/release"
)

type LibraryListOutput struct {
	Body struct {
		Items []release.LibraryAPK `json:"items"`
	}
}

// installPayload checks an install_app command's payload ({"apkId": ...}) and fills in what the
// tablet needs to download and verify the file.
func (s *Server) installPayload(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
	var in struct {
		APKID string `json:"apkId"`
	}
	if err := json.Unmarshal(raw, &in); err != nil || in.APKID == "" {
		return nil, huma.Error422UnprocessableEntity("install_app needs payload {\"apkId\": ...}")
	}
	a, err := s.d.Library.Get(ctx, in.APKID)
	if errors.Is(err, release.ErrNotFound) {
		return nil, huma.Error422UnprocessableEntity("no uploaded APK with that id")
	}
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"apkId": a.ID, "package": a.Package, "label": a.Label, "versionName": a.VersionName,
		"versionCode": a.VersionCode, "sha256": a.SHA256, "size": a.Size, "minSdk": a.MinSDK})
}

func (s *Server) registerLibrary(a huma.API) {
	tags := []string{"Downloads"}
	huma.Register(a, secured(huma.Operation{OperationID: "list-apks", Method: http.MethodGet, Path: "/api/v1/apks",
		Summary: "APKs uploaded to install on tablets", Tags: tags}, auth.RoleViewer),
		func(ctx context.Context, _ *struct{}) (*LibraryListOutput, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			list, err := s.d.Library.List(ctx)
			out := &LibraryListOutput{}
			out.Body.Items = list
			return out, err
		})
	huma.Register(a, secured(huma.Operation{OperationID: "upload-apk", Method: http.MethodPost, Path: "/api/v1/apks",
		Summary: "Upload an APK to install on tablets", Description: "Raw APK body. The same package and version uploaded again replaces the earlier file.",
		Tags: tags, DefaultStatus: http.StatusCreated, MaxBodyBytes: release.MaxSize}, auth.RoleAdmin),
		func(ctx context.Context, in *struct {
			RawBody []byte `contentType:"application/vnd.android.package-archive"`
		}) (*struct{ Body release.LibraryAPK }, error) {
			p, err := requireRole(ctx, auth.RoleAdmin)
			if err != nil {
				return nil, err
			}
			x, err := s.d.Library.Add(ctx, in.RawBody, p.GuardianID)
			var inv *release.InvalidError
			if errors.As(err, &inv) {
				return nil, huma.Error422UnprocessableEntity(inv.Msg)
			}
			if err != nil {
				return nil, err
			}
			s.audit(ctx, "apk.upload", x.Package+" "+x.VersionName)
			return &struct{ Body release.LibraryAPK }{Body: *x}, nil
		})
	huma.Register(a, secured(huma.Operation{OperationID: "delete-apk", Method: http.MethodDelete, Path: "/api/v1/apks/{id}",
		Summary: "Delete an uploaded APK", Description: "Apps already installed from it stay installed.", Tags: tags, DefaultStatus: http.StatusNoContent}, auth.RoleAdmin),
		func(ctx context.Context, in *IDPath) (*struct{}, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			err := s.d.Library.Delete(ctx, in.ID)
			if errors.Is(err, release.ErrNotFound) {
				return nil, huma.Error404NotFound("no such APK")
			}
			if err == nil {
				s.audit(ctx, "apk.delete", in.ID)
			}
			return nil, err
		})
	huma.Register(a, deviceOp(huma.Operation{OperationID: "device-download-apk", Method: http.MethodGet, Path: "/api/device/v1/apks/{id}",
		Summary:   "Download an uploaded APK for an install_app command",
		Responses: map[string]*huma.Response{"200": {Description: "The APK", Content: map[string]*huma.MediaType{"application/vnd.android.package-archive": {}}}},
	}), func(ctx context.Context, in *IDPath) (*huma.StreamResponse, error) {
		if _, err := requireDevice(ctx); err != nil {
			return nil, err
		}
		if _, err := s.d.Library.Get(ctx, in.ID); err != nil {
			return nil, huma.Error404NotFound("no such APK")
		}
		f, err := os.Open(s.d.Library.File(in.ID))
		if err != nil {
			return nil, huma.Error404NotFound("APK file missing")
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
}
