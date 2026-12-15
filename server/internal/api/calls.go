package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/push"
	"github.com/Cerothen/themis/server/internal/rules"
	"github.com/danielgtaylor/huma/v2"
)

// registerCalls adds call rules (everyone and per child) and the call report.
func (s *Server) registerCalls(a huma.API) {
	r := s.d.Rules
	tags := []string{"Calls"}
	type body = struct{ Body rules.CallSettings }

	get := func(ctx context.Context, child string) (*body, error) {
		if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
			return nil, err
		}
		if child != "" {
			if err := s.requireChild(ctx, child); err != nil {
				return nil, err
			}
		}
		c, err := r.CallSettingsFor(ctx, child)
		if err != nil {
			return nil, err
		}
		return &body{Body: *c}, nil
	}
	set := func(ctx context.Context, child string, c rules.CallSettings) (*body, error) {
		if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
			return nil, err
		}
		if child != "" {
			if err := s.requireChild(ctx, child); err != nil {
				return nil, err
			}
		}
		out, err := r.SetCallSettings(ctx, child, c)
		if err != nil {
			return nil, rulesErr(err)
		}
		s.audit(ctx, "calls.set", child)
		s.d.Hub.NotifyDevices("rules.updated")
		return &body{Body: *out}, nil
	}

	desc := "Applied from the most general to the most specific: all calls, then unknown callers, then a specific number. Emergency numbers are never blocked, and after an emergency call the tablet lifts call rules for 2 hours."
	huma.Register(a, secured(huma.Operation{OperationID: "get-global-calls", Method: http.MethodGet, Path: "/api/v1/everyone/calls",
		Summary: "Call rules for every child without their own", Description: desc, Tags: tags}, auth.RoleViewer),
		func(ctx context.Context, _ *struct{}) (*body, error) { return get(ctx, "") })
	huma.Register(a, secured(huma.Operation{OperationID: "set-global-calls", Method: http.MethodPut, Path: "/api/v1/everyone/calls",
		Summary: "Set call rules for everyone", Description: desc, Tags: tags}, auth.RoleAdmin),
		func(ctx context.Context, in *body) (*body, error) { return set(ctx, "", in.Body) })
	huma.Register(a, secured(huma.Operation{OperationID: "get-child-calls", Method: http.MethodGet, Path: "/api/v1/children/{id}/calls",
		Summary: "A child's call rules", Description: "useEveryone: the child follows everyone's settings; their own numbers still add to everyone's. " + desc, Tags: tags}, auth.RoleViewer),
		func(ctx context.Context, in *IDPath) (*body, error) { return get(ctx, in.ID) })
	huma.Register(a, secured(huma.Operation{OperationID: "set-child-calls", Method: http.MethodPut, Path: "/api/v1/children/{id}/calls",
		Summary: "Set a child's call rules", Description: desc, Tags: tags}, auth.RoleAdmin),
		func(ctx context.Context, in *struct {
			IDPath
			Body rules.CallSettings
		}) (*body, error) {
			return set(ctx, in.ID, in.Body)
		})

	type callsOut = struct {
		Body struct {
			Items []rules.Call `json:"items"`
		}
	}
	huma.Register(a, secured(huma.Operation{OperationID: "call-report", Method: http.MethodGet, Path: "/api/v1/reports/calls",
		Summary: "Calls made and received", Description: "Newest first, at most 5000. Kept 30 days.", Tags: tags}, auth.RoleViewer),
		func(ctx context.Context, in *struct {
			Child  string `query:"child"`
			Device string `query:"device"`
			Days   int    `query:"days" minimum:"1" maximum:"30" default:"7"`
		}) (*callsOut, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			kids, err := s.kids(ctx, in.Child)
			if err != nil {
				return nil, err
			}
			if in.Device != "" {
				if err := s.requireDeviceScope(ctx, in.Device); err != nil {
					return nil, err
				}
			}
			list, err := r.Calls(ctx, kids, in.Device, time.Now().AddDate(0, 0, -in.Days))
			if err != nil {
				return nil, err
			}
			out := &callsOut{}
			out.Body.Items = list
			return out, nil
		})
}

// callsFromDevice stores uploaded calls and raises an urgent alert for each new emergency call.
func (s *Server) callsFromDevice(ctx context.Context, deviceID string, list []rules.DeviceCall) error {
	if len(list) == 0 {
		return nil
	}
	sos, err := s.d.Rules.AddCalls(ctx, deviceID, list)
	if err != nil {
		return err
	}
	if len(sos) == 0 {
		return nil
	}
	name := "a tablet"
	if d, err := s.d.Devices.Get(ctx, deviceID); err == nil {
		name = d.Name
	}
	for _, c := range sos {
		msg := push.Message{
			Title:  "Emergency call from " + name,
			Body:   fmt.Sprintf("%s was just called. Call rules are off on that device for 2 hours.", c.Number),
			URL:    "/reports",
			Tag:    "sos-" + deviceID,
			Urgent: true,
		}
		go s.d.Push.SendAboutChild(context.WithoutCancel(ctx), c.ChildID, msg, auth.RoleAdmin, auth.RoleApprover, auth.RoleViewer)
		s.d.Hub.EventAbout("call.emergency", map[string]any{"deviceId": deviceID, "deviceName": name, "number": c.Number, "startedAt": c.StartedAt}, c.ChildID)
	}
	return nil
}
