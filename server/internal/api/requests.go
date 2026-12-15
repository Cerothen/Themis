package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/push"
	"github.com/Cerothen/themis/server/internal/rules"
)

type TimeRequestOutput struct{ Body rules.TimeRequest }

func (s *Server) registerTimeRequests(a huma.API) {
	r := s.d.Rules
	tags := []string{"Time requests"}
	huma.Register(a, deviceOp(huma.Operation{OperationID: "device-ask-time", Method: http.MethodPost, Path: "/api/device/v1/time-requests",
		Summary: "A child asks for more time", Description: "Asking again while a request is pending returns that request.", DefaultStatus: http.StatusCreated}),
		func(ctx context.Context, in *struct {
			Body struct {
				ChildID string `json:"child_id"`
				Minutes int    `json:"minutes" minimum:"5" maximum:"240"`
				Reason  string `json:"reason,omitempty" maxLength:"200"`
			}
		}) (*TimeRequestOutput, error) {
			id, err := requireDevice(ctx)
			if err != nil {
				return nil, err
			}
			req, err := r.AddTimeRequest(ctx, id, in.Body.ChildID, in.Body.Minutes, in.Body.Reason)
			if err != nil {
				return nil, rulesErr(err)
			}
			s.d.Hub.EventAbout("time_request.created", req, req.ChildID)
			if s.d.Push != nil && req.Status == "pending" {
				msg := push.Message{Title: req.ChildName + " asks for " + strconv.Itoa(req.Minutes) + " more minutes",
					Body: req.DeviceName, URL: "/", Tag: "time-request-" + req.ID}
				if req.Reason != "" {
					msg.Body += ": “" + req.Reason + "”"
				}
				go s.d.Push.SendAboutChild(context.WithoutCancel(ctx), req.ChildID, msg, auth.RoleAdmin, auth.RoleApprover)
			}
			return &TimeRequestOutput{Body: *req}, nil
		})

	huma.Register(a, secured(huma.Operation{OperationID: "list-time-requests", Method: http.MethodGet, Path: "/api/v1/time-requests",
		Summary: "Requests for more time", Description: "Pending requests from the last 30 minutes, or everything from the last day with all=true.", Tags: tags}, auth.RoleViewer),
		func(ctx context.Context, in *struct {
			All bool `query:"all"`
		}) (*struct {
			Body struct {
				Items []rules.TimeRequest `json:"items"`
			}
		}, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			kids, err := s.kids(ctx, "")
			if err != nil {
				return nil, err
			}
			list, err := r.TimeRequests(ctx, in.All, kids)
			out := &struct {
				Body struct {
					Items []rules.TimeRequest `json:"items"`
				}
			}{}
			out.Body.Items = list
			return out, err
		})

	huma.Register(a, secured(huma.Operation{OperationID: "decide-time-request", Method: http.MethodPost, Path: "/api/v1/time-requests/{id}/decision",
		Summary: "Approve or deny a request for more time", Description: "Approved minutes are added to the child's current window on that tablet, or unlock its apps for that long when no window is running.", Tags: tags}, auth.RoleApprover),
		func(ctx context.Context, in *struct {
			IDPath
			Body struct {
				Approve bool `json:"approve"`
				Minutes int  `json:"minutes,omitempty" minimum:"0" maximum:"240" doc:"Minutes to grant; defaults to what was asked"`
			}
		}) (*TimeRequestOutput, error) {
			p, err := requireRole(ctx, auth.RoleApprover)
			if err != nil {
				return nil, err
			}
			cur, err := r.TimeRequest(ctx, in.ID)
			if err != nil {
				return nil, rulesErr(err)
			}
			if err := s.requireChild(ctx, cur.ChildID); err != nil {
				return nil, err
			}
			minutes := in.Body.Minutes
			if minutes == 0 {
				minutes = cur.Minutes
			}
			req, err := r.DecideTimeRequest(ctx, in.ID, p.GuardianID, in.Body.Approve, minutes)
			if errors.Is(err, rules.ErrDecided) {
				return nil, huma.Error409Conflict(err.Error())
			}
			if err != nil {
				return nil, rulesErr(err)
			}
			payload, _ := json.Marshal(map[string]any{"requestId": req.ID, "childId": req.ChildID, "approved": in.Body.Approve, "minutes": req.GrantedMinutes})
			if cmd, err := s.d.Devices.Enqueue(ctx, req.DeviceID, "answer_time_request", payload, p.GuardianID); err == nil {
				s.d.Hub.Deliver(context.WithoutCancel(ctx), cmd)
			}
			s.audit(ctx, "time_request."+req.Status, req.ID)
			s.d.Hub.EventAbout("time_request.updated", req, req.ChildID)
			return &TimeRequestOutput{Body: *req}, nil
		})
}
