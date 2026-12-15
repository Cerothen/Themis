package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/push"
)

func (s *Server) registerPush(a huma.API) {
	tags := []string{"Notifications"}
	huma.Register(a, secured(huma.Operation{OperationID: "get-push-key", Method: http.MethodGet, Path: "/api/v1/push/key",
		Summary: "The server's VAPID public key, for PushManager.subscribe", Tags: tags}, auth.RoleViewer),
		func(ctx context.Context, _ *struct{}) (*struct {
			Body struct {
				PublicKey string `json:"publicKey"`
			}
		}, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			if s.d.Push == nil {
				return nil, huma.Error404NotFound("push notifications are off")
			}
			out := &struct {
				Body struct {
					PublicKey string `json:"publicKey"`
				}
			}{}
			out.Body.PublicKey = s.d.Push.PublicKey
			return out, nil
		})
	huma.Register(a, secured(huma.Operation{OperationID: "add-push-subscription", Method: http.MethodPut, Path: "/api/v1/push/subscriptions",
		Summary: "Send notifications to this browser", Description: "Approvers and admins are notified of requests for more time.",
		Tags: tags, DefaultStatus: http.StatusNoContent}, auth.RoleViewer),
		func(ctx context.Context, in *struct{ Body push.Subscription }) (*struct{}, error) {
			p, err := requireRole(ctx, auth.RoleViewer)
			if err != nil {
				return nil, err
			}
			if s.d.Push == nil {
				return nil, huma.Error404NotFound("push notifications are off")
			}
			if err := s.d.Push.Subscribe(ctx, p.GuardianID, in.Body); errors.Is(err, push.ErrInvalid) {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			} else if err != nil {
				return nil, err
			}
			return nil, nil
		})
	huma.Register(a, secured(huma.Operation{OperationID: "remove-push-subscription", Method: http.MethodDelete, Path: "/api/v1/push/subscriptions",
		Summary: "Stop notifications to a browser", Tags: tags, DefaultStatus: http.StatusNoContent}, auth.RoleViewer),
		func(ctx context.Context, in *struct {
			Endpoint string `query:"endpoint" required:"true"`
		}) (*struct{}, error) {
			p, err := requireRole(ctx, auth.RoleViewer)
			if err != nil {
				return nil, err
			}
			if s.d.Push != nil {
				return nil, s.d.Push.Unsubscribe(ctx, p.GuardianID, in.Endpoint)
			}
			return nil, nil
		})
}
