package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/push"
	"github.com/Cerothen/themis/server/internal/rules"
)

type TempWindowOutput struct {
	Body rules.TempWindow
}

// registerTempWindows adds temporary windows: start now for a set time, above every schedule.
func (s *Server) registerTempWindows(a huma.API) {
	r := s.d.Rules
	tags := []string{"Temporary windows"}

	huma.Register(a, secured(huma.Operation{OperationID: "list-temp-windows", Method: http.MethodGet, Path: "/api/v1/temp-windows",
		Summary: "Temporary windows running now or ended recently", Description: "Newest first.", Tags: tags}, auth.RoleViewer),
		func(ctx context.Context, in *struct {
			Child string `query:"child"`
			Hours int    `query:"hours" minimum:"0" maximum:"720" default:"24" doc:"Also windows that ended this many hours ago"`
		}) (*struct {
			Body struct {
				Items []rules.TempWindow `json:"items"`
			}
		}, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			kids, err := s.kids(ctx, in.Child)
			if err != nil {
				return nil, err
			}
			list, err := r.TempWindows(ctx, kids, time.Now().Add(-time.Duration(in.Hours)*time.Hour))
			if err != nil {
				return nil, err
			}
			out := &struct {
				Body struct {
					Items []rules.TempWindow `json:"items"`
				}
			}{}
			out.Body.Items = list
			return out, nil
		})

	huma.Register(a, secured(huma.Operation{OperationID: "start-temp-window", Method: http.MethodPost, Path: "/api/v1/children/{id}/temp-windows",
		Summary:     "Start a temporary window for a child now",
		Description: "It beats every schedule and exception day until it ends. A window of the child's that is still running ends when this one starts. Mode pause turns restrictions off altogether.",
		Tags:        tags, DefaultStatus: http.StatusCreated}, auth.RoleApprover),
		func(ctx context.Context, in *struct {
			IDPath
			Body rules.NewTempWindow
		}) (*TempWindowOutput, error) {
			p, err := requireRole(ctx, auth.RoleApprover)
			if err != nil {
				return nil, err
			}
			if err := s.requireChild(ctx, in.ID); err != nil {
				return nil, err
			}
			w, err := r.StartTempWindow(ctx, in.ID, p.GuardianID, in.Body)
			if err != nil {
				return nil, rulesErr(err)
			}
			s.audit(ctx, "temp_window.start", w.ID)
			s.d.Hub.EventAbout("temp_window.changed", w, w.ChildID)
			return &TempWindowOutput{Body: *w}, nil
		})

	huma.Register(a, secured(huma.Operation{OperationID: "set-temp-window-end", Method: http.MethodPatch, Path: "/api/v1/temp-windows/{id}",
		Summary: "End a temporary window now or move its end", Description: "An end at or before now ends it now.", Tags: tags}, auth.RoleApprover),
		func(ctx context.Context, in *struct {
			IDPath
			Body struct {
				EndsAt time.Time `json:"endsAt"`
			}
		}) (*TempWindowOutput, error) {
			if _, err := requireRole(ctx, auth.RoleApprover); err != nil {
				return nil, err
			}
			cur, err := r.TempWindow(ctx, in.ID)
			if err != nil {
				return nil, rulesErr(err)
			}
			if err := s.requireChild(ctx, cur.ChildID); err != nil {
				return nil, err
			}
			w, err := r.SetTempWindowEnd(ctx, in.ID, in.Body.EndsAt)
			if err != nil {
				return nil, rulesErr(err)
			}
			s.audit(ctx, "temp_window.end", w.ID)
			s.d.Hub.EventAbout("temp_window.changed", w, w.ChildID)
			return &TempWindowOutput{Body: *w}, nil
		})
}

// tempWindowsFromDevice stores windows a tablet started from its admin menu and tells guardians.
func (s *Server) tempWindowsFromDevice(ctx context.Context, deviceID string, list []rules.DeviceTempWindow) error {
	added, err := s.d.Rules.AddDeviceTempWindows(ctx, deviceID, list)
	if err != nil {
		return err
	}
	for _, w := range added {
		s.d.Hub.EventAbout("temp_window.changed", w, w.ChildID)
		if s.d.Push == nil {
			continue
		}
		name := w.ChildID
		if c, err := s.d.Rules.Child(ctx, w.ChildID); err == nil {
			name = c.Name
		}
		what := map[string]string{"pause": "Restrictions paused", "unlimited": "Unlimited window", "fixed": "Time-limited window",
			"flexible": "Flexible window", "no_access": "No-access window"}[w.Mode]
		body := "Started on " + w.DeviceName
		if left := time.Until(w.EndsAt); left > 0 {
			body += ", " + durationText(left) + " left"
		} else {
			body += ", already over"
		}
		msg := push.Message{Title: what + " for " + name, Body: body, URL: "/", Tag: "temp-window-" + w.ID}
		go s.d.Push.SendAboutChild(context.WithoutCancel(ctx), w.ChildID, msg, auth.RoleAdmin, auth.RoleApprover)
	}
	return nil
}

// durationText is "2 h 5 min" or "40 min".
func durationText(d time.Duration) string {
	m := int(d.Round(time.Minute).Minutes())
	if m < 60 {
		return strconv.Itoa(m) + " min"
	}
	if m%60 == 0 {
		return strconv.Itoa(m/60) + " h"
	}
	return strconv.Itoa(m/60) + " h " + strconv.Itoa(m%60) + " min"
}
