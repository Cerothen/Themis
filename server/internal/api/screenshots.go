package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/devices"
)

type ScreenshotListOutput struct {
	Body struct {
		Items []devices.Screenshot `json:"items"`
	}
}

type ImageOutput struct {
	ContentType  string `header:"Content-Type"`
	CacheControl string `header:"Cache-Control"`
	Body         []byte
}

func (s *Server) registerScreenshots(a huma.API) {
	huma.Register(a, secured(huma.Operation{OperationID: "list-screenshots", Method: http.MethodGet, Path: "/api/v1/screenshots",
		Summary: "Recent screenshots, newest first", Description: "Kept for 30 days.", Tags: []string{"Devices"}}, auth.RoleApprover),
		func(ctx context.Context, in *struct {
			Device string `query:"device"`
			Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"50"`
		}) (*ScreenshotListOutput, error) {
			if _, err := requireRole(ctx, auth.RoleApprover); err != nil {
				return nil, err
			}
			sc, err := s.scope(ctx)
			if err != nil {
				return nil, err
			}
			if !sc.All {
				// Non-admins see screenshots of one tablet at a time, and only tablets their children use.
				if in.Device == "" {
					return nil, huma.Error422UnprocessableEntity("choose a device")
				}
				if err := s.requireDeviceScope(ctx, in.Device); err != nil {
					return nil, err
				}
			}
			list, err := s.d.Devices.Screenshots(ctx, in.Device, in.Limit)
			out := &ScreenshotListOutput{}
			out.Body.Items = list
			return out, err
		})
	huma.Register(a, secured(huma.Operation{OperationID: "get-screenshot", Method: http.MethodGet, Path: "/api/v1/screenshots/{id}",
		Summary: "A screenshot image", Tags: []string{"Devices"},
		Responses: map[string]*huma.Response{"200": {Description: "The image", Content: map[string]*huma.MediaType{"image/jpeg": {}, "image/png": {}}}}}, auth.RoleApprover),
		func(ctx context.Context, in *IDPath) (*ImageOutput, error) {
			if _, err := requireRole(ctx, auth.RoleApprover); err != nil {
				return nil, err
			}
			sh, b, err := s.d.Devices.ScreenshotImage(ctx, s.d.DataDir, in.ID)
			if errors.Is(err, devices.ErrNotFound) {
				return nil, huma.Error404NotFound("no such screenshot")
			}
			if err != nil {
				return nil, err
			}
			if err := s.requireDeviceScope(ctx, sh.DeviceID); err != nil {
				return nil, err
			}
			s.audit(ctx, "screenshot.view", sh.ID)
			return &ImageOutput{ContentType: sh.ContentType, CacheControl: "private, max-age=3600", Body: b}, nil
		})
	huma.Register(a, deviceOp(huma.Operation{OperationID: "device-upload-screenshot", Method: http.MethodPost, Path: "/api/device/v1/screenshots",
		Summary: "Upload a screenshot taken for a command", DefaultStatus: http.StatusCreated, MaxBodyBytes: devices.MaxScreenshotSize}),
		func(ctx context.Context, in *struct {
			Command     string `query:"command" doc:"The screenshot command this answers"`
			ContentType string `header:"Content-Type"`
			RawBody     []byte `contentType:"image/jpeg"`
		}) (*struct{ Body devices.Screenshot }, error) {
			id, err := requireDevice(ctx)
			if err != nil {
				return nil, err
			}
			if in.ContentType != "image/jpeg" && in.ContentType != "image/png" {
				return nil, huma.Error415UnsupportedMediaType("send image/jpeg or image/png")
			}
			if len(in.RawBody) == 0 {
				return nil, huma.Error422UnprocessableEntity("empty image")
			}
			sh, err := s.d.Devices.SaveScreenshot(ctx, s.d.DataDir, id, in.Command, in.ContentType, in.RawBody)
			if err != nil {
				return nil, err
			}
			s.d.Hub.Event("screenshot.created", sh)
			return &struct{ Body devices.Screenshot }{Body: *sh}, nil
		})
}
