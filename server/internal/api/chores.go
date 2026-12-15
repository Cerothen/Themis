package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/push"
	"github.com/Cerothen/themis/server/internal/rules"
)

type choresBody struct {
	Items []rules.Chore `json:"items" maxItems:"50"`
}

type ChoreCheckOutput struct{ Body rules.ChoreCheck }

func (s *Server) registerChores(a huma.API) {
	r := s.d.Rules
	tags := []string{"Chores"}

	huma.Register(a, secured(huma.Operation{OperationID: "get-child-chores", Method: http.MethodGet, Path: "/api/v1/children/{id}/chores",
		Summary: "A child's chores", Tags: tags}, auth.RoleViewer),
		func(ctx context.Context, in *IDPath) (*struct{ Body choresBody }, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			if err := s.requireChild(ctx, in.ID); err != nil {
				return nil, err
			}
			l, err := r.Chores(ctx, in.ID)
			return &struct{ Body choresBody }{Body: choresBody{Items: l}}, err
		})
	huma.Register(a, secured(huma.Operation{OperationID: "set-child-chores", Method: http.MethodPut, Path: "/api/v1/children/{id}/chores",
		Summary: "Replace a child's chores", Description: "Items keep their id to keep their history; chores left out are deleted.", Tags: tags}, auth.RoleAdmin),
		func(ctx context.Context, in *struct {
			IDPath
			Body choresBody
		}) (*struct{ Body choresBody }, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			if _, err := r.Child(ctx, in.ID); err != nil {
				return nil, rulesErr(err)
			}
			if err := r.SetChores(ctx, in.ID, in.Body.Items); err != nil {
				return nil, rulesErr(err)
			}
			l, err := r.Chores(ctx, in.ID)
			return &struct{ Body choresBody }{Body: choresBody{Items: l}}, err
		})

	type checksBody struct {
		Items []rules.ChoreCheck `json:"items"`
	}
	huma.Register(a, secured(huma.Operation{OperationID: "list-chore-checks", Method: http.MethodGet, Path: "/api/v1/chore-checks",
		Summary: "Chores children said they did", Description: "Pending ones, or everything from the last week with all=true.", Tags: tags}, auth.RoleViewer),
		func(ctx context.Context, in *struct {
			All bool `query:"all"`
		}) (*struct{ Body checksBody }, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			kids, err := s.kids(ctx, "")
			if err != nil {
				return nil, err
			}
			l, err := r.ChoreChecks(ctx, in.All, kids)
			return &struct{ Body checksBody }{Body: checksBody{Items: l}}, err
		})
	huma.Register(a, secured(huma.Operation{OperationID: "decide-chore-check", Method: http.MethodPost, Path: "/api/v1/chore-checks/{id}/decision",
		Summary: "Approve or deny a chore", Description: "Approving sends the bonus minutes to the tablet the chore was ticked on (or the one the child is using now).", Tags: tags}, auth.RoleApprover),
		func(ctx context.Context, in *struct {
			IDPath
			Body struct {
				Approve bool `json:"approve"`
			}
		}) (*ChoreCheckOutput, error) {
			p, err := requireRole(ctx, auth.RoleApprover)
			if err != nil {
				return nil, err
			}
			cur, err := r.ChoreCheck(ctx, in.ID)
			if err != nil {
				return nil, rulesErr(err)
			}
			if err := s.requireChild(ctx, cur.ChildID); err != nil {
				return nil, err
			}
			dev := cur.DeviceID
			if in.Body.Approve && dev == "" {
				if dev, err = s.d.Devices.DeviceFor(ctx, cur.ChildID); errors.Is(err, devices.ErrNotFound) {
					return nil, huma.Error409Conflict("the tablet this was ticked on is gone and the child is on no other tablet now")
				} else if err != nil {
					return nil, err
				}
			}
			c, err := r.DecideChore(ctx, in.ID, p.GuardianID, in.Body.Approve)
			if errors.Is(err, rules.ErrDecided) {
				return nil, huma.Error409Conflict("already answered")
			}
			if err != nil {
				return nil, rulesErr(err)
			}
			if in.Body.Approve {
				payload, _ := json.Marshal(map[string]any{"childId": c.ChildID, "seconds": int64(c.Minutes * 60), "note": "For: " + c.ChoreName})
				if cmd, err := s.d.Devices.Enqueue(ctx, dev, "adjust_time", payload, p.GuardianID); err == nil {
					s.d.Hub.Deliver(context.WithoutCancel(ctx), cmd)
				}
			}
			s.audit(ctx, "chore."+c.Status, c.ChildID)
			s.d.Hub.EventAbout("chore.updated", c, c.ChildID)
			return &ChoreCheckOutput{Body: *c}, nil
		})

	huma.Register(a, deviceOp(huma.Operation{OperationID: "device-chore-done", Method: http.MethodPost, Path: "/api/device/v1/chores/{id}/done",
		Summary: "A child says they did a chore", Description: "Once per chore and local day; again returns the same tick.", DefaultStatus: http.StatusCreated}),
		func(ctx context.Context, in *struct {
			IDPath
			Body struct {
				ChildID string `json:"child_id"`
				Day     string `json:"day" doc:"The tablet's local date, YYYY-MM-DD"`
			}
		}) (*ChoreCheckOutput, error) {
			dev, err := requireDevice(ctx)
			if err != nil {
				return nil, err
			}
			c, err := r.MarkChoreDone(ctx, dev, in.Body.ChildID, in.ID, in.Body.Day)
			if err != nil {
				return nil, rulesErr(err)
			}
			if c.Status == "pending" {
				s.d.Hub.EventAbout("chore.done", c, c.ChildID)
				if s.d.Push != nil {
					mins := strconv.FormatFloat(c.Minutes, 'f', -1, 64)
					go s.d.Push.SendAboutChild(context.WithoutCancel(ctx), c.ChildID, push.Message{Title: c.ChildName + " did a chore: " + c.ChoreName,
						Body: "Check it to give " + mins + " min", URL: "/", Tag: "chore-" + c.ID}, auth.RoleAdmin, auth.RoleApprover)
				}
			}
			return &ChoreCheckOutput{Body: *c}, nil
		})

	type doneItem struct {
		ChoreID string `json:"chore_id"`
		Status  string `json:"status" enum:"pending,approved,denied"`
	}
	huma.Register(a, deviceOp(huma.Operation{OperationID: "device-chores-done", Method: http.MethodGet, Path: "/api/device/v1/chores/done",
		Summary: "Which of a child's chores are ticked on a day"}),
		func(ctx context.Context, in *struct {
			ChildID string `query:"child_id" required:"true"`
			Day     string `query:"day" required:"true"`
		}) (*struct {
			Body struct {
				Items []doneItem `json:"items"`
			}
		}, error) {
			if _, err := requireDevice(ctx); err != nil {
				return nil, err
			}
			m, err := r.ChoresDoneOn(ctx, in.ChildID, in.Day)
			if err != nil {
				return nil, err
			}
			out := &struct {
				Body struct {
					Items []doneItem `json:"items"`
				}
			}{}
			out.Body.Items = []doneItem{}
			for id, st := range m {
				out.Body.Items = append(out.Body.Items, doneItem{id, st})
			}
			return out, nil
		})
}
