package api

import (
	"context"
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
			if _, err := s.d.Devices.Get(ctx, in.ID); err != nil {
				return nil, deviceErr(err)
			}
			list, err := s.d.Devices.Apps(ctx, in.ID)
			out := &InstalledAppsOutput{}
			out.Body.Items = list
			return out, err
		})
	huma.Register(a, deviceOp(huma.Operation{OperationID: "device-set-apps", Method: http.MethodPut, Path: "/api/device/v1/apps",
		Summary: "Replace this device's installed-app list", DefaultStatus: http.StatusNoContent}),
		func(ctx context.Context, in *struct {
			Body struct {
				Apps []devices.InstalledApp `json:"apps" maxItems:"3000"`
			}
		}) (*struct{}, error) {
			id, err := requireDevice(ctx)
			if err != nil {
				return nil, err
			}
			if err := s.d.Devices.SetApps(ctx, id, in.Body.Apps); err != nil {
				return nil, err
			}
			s.d.Hub.Event("device.apps", map[string]any{"id": id, "count": len(in.Body.Apps)})
			return nil, nil
		})
}
