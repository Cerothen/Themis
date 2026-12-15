package api

import (
	"context"
	"net/http"
	"time"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/rules"
	"github.com/danielgtaylor/huma/v2"
)

// registerExceptions adds holidays and other exception days.
func (s *Server) registerExceptions(a huma.API) {
	r := s.d.Rules
	tags := []string{"Schedules"}
	type list struct {
		Items []rules.DayException `json:"items"`
	}
	huma.Register(a, secured(huma.Operation{OperationID: "list-day-exceptions", Method: http.MethodGet, Path: "/api/v1/day-exceptions",
		Summary: "Holidays and exception days", Description: "Every-child ones plus those of the children the caller looks after. Past ones are left out unless `past` is set.", Tags: tags}, auth.RoleViewer),
		func(ctx context.Context, in *struct {
			Child string `query:"child"`
			Past  bool   `query:"past"`
		}) (*struct{ Body list }, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			kids, err := s.kids(ctx, in.Child)
			if err != nil {
				return nil, err
			}
			since := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
			if in.Past {
				since = ""
			}
			items, err := r.DayExceptions(ctx, kids, since)
			if err != nil {
				return nil, err
			}
			return &struct{ Body list }{Body: list{Items: items}}, nil
		})
	save := func(ctx context.Context, e rules.DayException) (*struct{ Body rules.DayException }, error) {
		if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
			return nil, err
		}
		if err := r.SaveDayException(ctx, &e); err != nil {
			return nil, rulesErr(err)
		}
		s.audit(ctx, "day_exception.save", e.ID)
		return &struct{ Body rules.DayException }{Body: e}, nil
	}
	huma.Register(a, secured(huma.Operation{OperationID: "create-day-exception", Method: http.MethodPost, Path: "/api/v1/day-exceptions",
		Summary: "Add a holiday or exception day", Tags: tags, DefaultStatus: http.StatusCreated}, auth.RoleAdmin),
		func(ctx context.Context, in *struct{ Body rules.DayException }) (*struct{ Body rules.DayException }, error) {
			in.Body.ID = ""
			return save(ctx, in.Body)
		})
	huma.Register(a, secured(huma.Operation{OperationID: "update-day-exception", Method: http.MethodPut, Path: "/api/v1/day-exceptions/{id}",
		Summary: "Change a holiday or exception day", Tags: tags}, auth.RoleAdmin),
		func(ctx context.Context, in *struct {
			IDPath
			Body rules.DayException
		}) (*struct{ Body rules.DayException }, error) {
			in.Body.ID = in.ID
			return save(ctx, in.Body)
		})
	huma.Register(a, secured(huma.Operation{OperationID: "delete-day-exception", Method: http.MethodDelete, Path: "/api/v1/day-exceptions/{id}",
		Summary: "Remove a holiday or exception day", Tags: tags, DefaultStatus: http.StatusNoContent}, auth.RoleAdmin),
		func(ctx context.Context, in *IDPath) (*struct{}, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			s.audit(ctx, "day_exception.delete", in.ID)
			return nil, rulesErr(r.DeleteDayException(ctx, in.ID))
		})
}
