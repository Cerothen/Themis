package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/devices"
)

type InstalledAppsOutput struct {
	Body struct {
		Items []devices.InstalledApp `json:"items"`
	}
}

type CatalogOutput struct {
	Body struct {
		Items []devices.CatalogApp `json:"items"`
	}
}

func (s *Server) registerApps(a huma.API) {
	huma.Register(a, secured(huma.Operation{OperationID: "list-apps", Method: http.MethodGet, Path: "/api/v1/apps",
		Summary: "Every app seen on any device", Tags: []string{"App groups"}}, auth.RoleViewer),
		func(ctx context.Context, _ *struct{}) (*CatalogOutput, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			list, err := s.d.Devices.Catalog(ctx)
			out := &CatalogOutput{}
			out.Body.Items = list
			return out, err
		})
	huma.Register(a, secured(huma.Operation{OperationID: "list-device-apps", Method: http.MethodGet, Path: "/api/v1/devices/{id}/apps",
		Summary: "Apps installed on a device", Tags: []string{"Devices"}}, auth.RoleViewer),
		func(ctx context.Context, in *IDPath) (*InstalledAppsOutput, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			if err := s.requireDeviceScope(ctx, in.ID); err != nil {
				return nil, err
			}
			if _, err := s.d.Devices.Get(ctx, in.ID); err != nil {
				return nil, deviceErr(err)
			}
			list, err := s.d.Devices.Apps(ctx, in.ID)
			out := &InstalledAppsOutput{}
			out.Body.Items = list
			return out, err
		})
	huma.Register(a, secured(huma.Operation{OperationID: "get-app-icon", Method: http.MethodGet, Path: "/api/v1/apps/{package}/icon",
		Summary: "An app's launcher icon", Description: "404 until a device has uploaded it.", Tags: []string{"App groups"},
		Responses: map[string]*huma.Response{"200": {Description: "The icon", Content: map[string]*huma.MediaType{"image/png": {}}}}}, auth.RoleViewer),
		func(ctx context.Context, in *struct {
			Package string `path:"package" maxLength:"255"`
		}) (*ImageOutput, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			b, err := s.d.Devices.Icon(ctx, in.Package)
			if errors.Is(err, devices.ErrNotFound) {
				return nil, huma.Error404NotFound("no icon for this app")
			}
			if err != nil {
				return nil, err
			}
			return &ImageOutput{ContentType: "image/png", CacheControl: "private, max-age=86400", Body: b}, nil
		})
	huma.Register(a, deviceOp(huma.Operation{OperationID: "device-set-apps", Method: http.MethodPut, Path: "/api/device/v1/apps",
		Summary: "Replace this device's installed-app list", Description: "Answers with the launchable apps whose icon the server still needs."}),
		func(ctx context.Context, in *struct {
			Body struct {
				Apps []devices.InstalledApp `json:"apps" maxItems:"3000"`
			}
		}) (*struct {
			Body struct {
				MissingIcons []string `json:"missingIcons"`
			}
		}, error) {
			id, err := requireDevice(ctx)
			if err != nil {
				return nil, err
			}
			if err := s.d.Devices.SetApps(ctx, id, in.Body.Apps); err != nil {
				return nil, err
			}
			s.d.Hub.Event("device.apps", map[string]any{"id": id, "count": len(in.Body.Apps)})
			out := &struct {
				Body struct {
					MissingIcons []string `json:"missingIcons"`
				}
			}{}
			out.Body.MissingIcons, err = s.d.Devices.MissingIcons(ctx, id)
			return out, err
		})
	huma.Register(a, deviceOp(huma.Operation{OperationID: "device-set-app-icon", Method: http.MethodPut, Path: "/api/device/v1/apps/{package}/icon",
		Summary: "Upload an installed app's launcher icon", Description: "PNG, at most 64 KiB; the app must be in this device's list.",
		DefaultStatus: http.StatusNoContent, MaxBodyBytes: devices.MaxIconSize}),
		func(ctx context.Context, in *struct {
			Package string `path:"package" maxLength:"255"`
			RawBody []byte `contentType:"image/png"`
		}) (*struct{}, error) {
			id, err := requireDevice(ctx)
			if err != nil {
				return nil, err
			}
			err = s.d.Devices.SetIcon(ctx, id, in.Package, in.RawBody)
			if errors.Is(err, devices.ErrNotFound) {
				return nil, huma.Error404NotFound("app not installed on this device")
			}
			if err != nil {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			return nil, nil
		})
}
