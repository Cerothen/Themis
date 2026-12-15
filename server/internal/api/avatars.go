package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/rules"
)

func (s *Server) registerAvatars(a huma.API) {
	r := s.d.Rules
	tagC := []string{"Children"}
	img := map[string]*huma.Response{"200": {Description: "The picture", Content: map[string]*huma.MediaType{"image/png": {}}}}
	serve := func(ctx context.Context, childID string) (*ImageOutput, error) {
		b, _, err := r.Avatar(ctx, childID)
		if errors.Is(err, rules.ErrNotFound) {
			return nil, huma.Error404NotFound("no profile picture")
		}
		if err != nil {
			return nil, err
		}
		// The URL does not change with the picture, so clients revalidate; the hash in the
		// child record tells them when to fetch again.
		return &ImageOutput{ContentType: "image/png", CacheControl: "private, no-cache", Body: b}, nil
	}

	huma.Register(a, secured(huma.Operation{OperationID: "get-child-avatar", Method: http.MethodGet, Path: "/api/v1/children/{id}/avatar",
		Summary: "A child's profile picture", Description: "256 x 256 PNG; 404 when there is none.", Tags: tagC, Responses: img}, auth.RoleViewer),
		func(ctx context.Context, in *IDPath) (*ImageOutput, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			if err := s.requireChild(ctx, in.ID); err != nil {
				return nil, err
			}
			return serve(ctx, in.ID)
		})

	huma.Register(a, secured(huma.Operation{OperationID: "set-child-avatar", Method: http.MethodPut, Path: "/api/v1/children/{id}/avatar",
		Summary: "Set a child's profile picture", Description: "PNG, JPEG, GIF or WebP up to 8 MiB. The server keeps the middle square, scaled to 256 x 256, as PNG without metadata. Tablets show it on the child picker.",
		Tags: tagC, MaxBodyBytes: rules.MaxAvatarUpload}, auth.RoleAdmin),
		func(ctx context.Context, in *struct {
			IDPath
			RawBody []byte `contentType:"image/*"`
		}) (*struct {
			Body struct {
				Avatar string `json:"avatar" doc:"The new picture's hash"`
			}
		}, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			p, err := rules.AvatarPNG(in.RawBody)
			if err != nil {
				return nil, rulesErr(err)
			}
			h, err := r.SetAvatar(ctx, in.ID, p)
			if err != nil {
				return nil, rulesErr(err)
			}
			s.d.Hub.EventAbout("child.updated", map[string]string{"id": in.ID}, in.ID)
			out := &struct {
				Body struct {
					Avatar string `json:"avatar" doc:"The new picture's hash"`
				}
			}{}
			out.Body.Avatar = h
			return out, nil
		})

	huma.Register(a, secured(huma.Operation{OperationID: "delete-child-avatar", Method: http.MethodDelete, Path: "/api/v1/children/{id}/avatar",
		Summary: "Remove a child's profile picture", Tags: tagC, DefaultStatus: http.StatusNoContent}, auth.RoleAdmin),
		func(ctx context.Context, in *IDPath) (*struct{}, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			if err := r.DeleteAvatar(ctx, in.ID); err != nil {
				return nil, err
			}
			s.d.Hub.EventAbout("child.updated", map[string]string{"id": in.ID}, in.ID)
			return nil, nil
		})

	huma.Register(a, deviceOp(huma.Operation{OperationID: "device-child-avatar", Method: http.MethodGet, Path: "/api/device/v1/children/{id}/avatar",
		Summary: "Profile picture of a child this device may use", Responses: img}),
		func(ctx context.Context, in *IDPath) (*ImageOutput, error) {
			id, err := requireDevice(ctx)
			if err != nil {
				return nil, err
			}
			// Same rule as the bundle: a device with no chosen children may use every child.
			var chosen, mine int
			if err := s.d.DB.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(child_id = ?), 0) FROM device_assignment_child WHERE device_id = ?`,
				in.ID, id).Scan(&chosen, &mine); err != nil {
				return nil, err
			}
			kids, err := s.deviceChildren(ctx, id)
			if err != nil {
				return nil, err
			}
			if chosen > 0 && mine == 0 && !kids[in.ID] {
				return nil, huma.Error404NotFound("no such child on this device")
			}
			return serve(ctx, in.ID)
		})
}
