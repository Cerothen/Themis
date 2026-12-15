package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/rules"
)

func rulesErr(err error) error {
	switch {
	case errors.Is(err, rules.ErrNotFound):
		return huma.Error404NotFound("not found")
	case errors.Is(err, rules.ErrInvalid):
		return huma.Error422UnprocessableEntity(err.Error())
	}
	return err
}

type IDPath struct {
	ID string `path:"id"`
}

type ChildInput struct {
	Body struct {
		Name      string `json:"name" minLength:"1" maxLength:"100"`
		Grade     string `json:"grade,omitempty" enum:",JK,SK,1,2,3,4,5,6,7,8"`
		BirthYear *int   `json:"birthYear,omitempty" minimum:"1990" maximum:"2100"`
		Color     string `json:"color,omitempty" pattern:"^(#[0-9a-fA-F]{6})?$" doc:"#rrggbb"`
		// Accessibility preferences for games; left out keeps the saved value (off for a new child).
		ReducedMotion  *bool `json:"reducedMotion,omitempty" required:"false"`
		ColorblindMode *bool `json:"colorblindMode,omitempty" required:"false"`
		HighContrast   *bool `json:"highContrast,omitempty" required:"false"`
	}
}

// apply copies the input onto c, keeping saved accessibility values the input leaves out.
func (in *ChildInput) apply(c *rules.Child) {
	c.Name, c.Grade, c.BirthYear, c.Color = in.Body.Name, in.Body.Grade, in.Body.BirthYear, in.Body.Color
	for _, f := range []struct {
		v   *bool
		dst *bool
	}{{in.Body.ReducedMotion, &c.ReducedMotion}, {in.Body.ColorblindMode, &c.ColorblindMode}, {in.Body.HighContrast, &c.HighContrast}} {
		if f.v != nil {
			*f.dst = *f.v
		}
	}
}

type ChildUpdateInput struct {
	IDPath
	ChildInput
}

type ChildOutput struct{ Body rules.Child }
type ChildListOutput struct {
	Body struct {
		Items []rules.Child `json:"items"`
	}
}

type ScheduleBody struct {
	Name     string         `json:"name" maxLength:"100"`
	ChildIDs []string       `json:"childIds,omitempty" maxItems:"100" doc:"Children it applies to. On create under /children/{id}, defaults to that child; on update, omitted keeps the current children"`
	Priority int            `json:"priority,omitempty"`
	Enabled  *bool          `json:"enabled,omitempty" doc:"Default true"`
	Windows  []rules.Window `json:"windows" maxItems:"50"`
}

type ScheduleCreateInput struct {
	IDPath
	Body ScheduleBody
}

type ScheduleOutput struct{ Body rules.Schedule }
type ScheduleListOutput struct {
	Body struct {
		Items []rules.Schedule `json:"items"`
	}
}

type GroupBody struct {
	ChildID  string   `json:"childId,omitempty" doc:"Empty for a group shared by every child"`
	Name     string   `json:"name" minLength:"1" maxLength:"100"`
	Packages []string `json:"packages" maxItems:"500"`
}

type GroupOutput struct{ Body rules.AppGroup }
type GroupListOutput struct {
	Body struct {
		Items []rules.AppGroup `json:"items"`
	}
}

type PackagesBody struct {
	Packages []string `json:"packages" maxItems:"500"`
}
type PackagesOutput struct{ Body PackagesBody }

type AssignmentOutput struct{ Body rules.Assignment }

type PinOutput struct {
	Body struct {
		PIN       string `json:"pin"`
		RotatedAt string `json:"rotatedAt" format:"date-time"`
	}
}

func (s *Server) registerRules(a huma.API) {
	s.registerDNS(a)
	s.registerExceptions(a)
	s.registerChores(a)
	s.registerTempWindows(a)
	s.registerCalls(a)
	s.registerAvatars(a)
	r := s.d.Rules
	tagC, tagS, tagG := []string{"Children"}, []string{"Schedules"}, []string{"App groups"}

	// Children
	huma.Register(a, secured(huma.Operation{OperationID: "list-children", Method: http.MethodGet, Path: "/api/v1/children", Summary: "List children", Tags: tagC}, auth.RoleViewer),
		func(ctx context.Context, _ *struct{}) (*ChildListOutput, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			list, err := r.Children(ctx)
			if err != nil {
				return nil, err
			}
			sc, err := s.scope(ctx)
			if err != nil {
				return nil, err
			}
			out := &ChildListOutput{}
			out.Body.Items = []rules.Child{}
			for _, c := range list {
				if sc.Has(c.ID) {
					out.Body.Items = append(out.Body.Items, c)
				}
			}
			return out, nil
		})
	huma.Register(a, secured(huma.Operation{OperationID: "create-child", Method: http.MethodPost, Path: "/api/v1/children", Summary: "Add a child", Tags: tagC, DefaultStatus: http.StatusCreated}, auth.RoleAdmin),
		func(ctx context.Context, in *ChildInput) (*ChildOutput, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			var c rules.Child
			in.apply(&c)
			if err := r.SaveChild(ctx, &c); err != nil {
				return nil, rulesErr(err)
			}
			got, err := r.Child(ctx, c.ID)
			if err != nil {
				return nil, rulesErr(err)
			}
			s.audit(ctx, "create-child", c.ID)
			return &ChildOutput{Body: *got}, nil
		})
	huma.Register(a, secured(huma.Operation{OperationID: "get-child", Method: http.MethodGet, Path: "/api/v1/children/{id}", Summary: "One child", Tags: tagC}, auth.RoleViewer),
		func(ctx context.Context, in *IDPath) (*ChildOutput, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			if err := s.requireChild(ctx, in.ID); err != nil {
				return nil, err
			}
			c, err := r.Child(ctx, in.ID)
			if err != nil {
				return nil, rulesErr(err)
			}
			return &ChildOutput{Body: *c}, nil
		})
	huma.Register(a, secured(huma.Operation{OperationID: "update-child", Method: http.MethodPut, Path: "/api/v1/children/{id}", Summary: "Replace a child's details", Tags: tagC}, auth.RoleAdmin),
		func(ctx context.Context, in *ChildUpdateInput) (*ChildOutput, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			old, err := r.Child(ctx, in.ID)
			if err != nil {
				return nil, rulesErr(err)
			}
			c := *old
			in.apply(&c)
			if err := r.SaveChild(ctx, &c); err != nil {
				return nil, rulesErr(err)
			}
			got, err := r.Child(ctx, c.ID)
			if err != nil {
				return nil, rulesErr(err)
			}
			return &ChildOutput{Body: *got}, nil
		})
	huma.Register(a, secured(huma.Operation{OperationID: "delete-child", Method: http.MethodDelete, Path: "/api/v1/children/{id}", Summary: "Remove a child and their schedules", Tags: tagC, DefaultStatus: http.StatusNoContent}, auth.RoleAdmin),
		func(ctx context.Context, in *IDPath) (*struct{}, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			return nil, rulesErr(r.DeleteChild(ctx, in.ID))
		})

	huma.Register(a, secured(huma.Operation{OperationID: "set-child-credential", Method: http.MethodPut, Path: "/api/v1/children/{id}/credential",
		Summary: "Set what a child enters on a shared tablet", Description: "kind none, pin (4 to 12 digits) or password. The secret is never returned.",
		Tags: tagC, DefaultStatus: http.StatusNoContent}, auth.RoleAdmin),
		func(ctx context.Context, in *struct {
			IDPath
			Body struct {
				Kind   string `json:"kind" enum:"none,pin,password"`
				Secret string `json:"secret,omitempty" maxLength:"128"`
			}
		}) (*struct{}, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			return nil, rulesErr(r.SetCredential(ctx, in.ID, in.Body.Kind, in.Body.Secret))
		})

	// Learning
	huma.Register(a, secured(huma.Operation{OperationID: "list-question-attempts", Method: http.MethodGet, Path: "/api/v1/children/{id}/questions/attempts",
		Summary: "A child's newest earning questions, with what they answered", Tags: tagC}, auth.RoleViewer),
		func(ctx context.Context, in *struct {
			IDPath
			Limit int `query:"limit" minimum:"1" maximum:"500" default:"50"`
		}) (*struct {
			Body struct {
				Items []rules.AttemptView `json:"items"`
			}
		}, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			if err := s.requireChild(ctx, in.ID); err != nil {
				return nil, err
			}
			list, err := r.Attempts(ctx, in.ID, in.Limit)
			if err != nil {
				return nil, rulesErr(err)
			}
			out := &struct {
				Body struct {
					Items []rules.AttemptView `json:"items"`
				}
			}{}
			out.Body.Items = list
			return out, nil
		})
	huma.Register(a, secured(huma.Operation{OperationID: "learning-report", Method: http.MethodGet, Path: "/api/v1/reports/learning",
		Summary: "Earning questions per child and type", Tags: []string{"Reports"}}, auth.RoleViewer),
		func(ctx context.Context, in *struct {
			Child string `query:"child"`
			Days  int    `query:"days" minimum:"1" maximum:"30" default:"7"`
		}) (*struct {
			Body struct {
				Items []rules.LearningRow `json:"items"`
			}
		}, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			kids, err := s.kids(ctx, in.Child)
			if err != nil {
				return nil, err
			}
			list, err := r.Learning(ctx, kids, time.Now().AddDate(0, 0, -in.Days))
			out := &struct {
				Body struct {
					Items []rules.LearningRow `json:"items"`
				}
			}{}
			out.Body.Items = list
			return out, err
		})

	huma.Register(a, secured(huma.Operation{OperationID: "usage-report", Method: http.MethodGet, Path: "/api/v1/reports/usage",
		Summary: "Screen time per child and day, and the most used apps", Tags: []string{"Reports"}}, auth.RoleViewer),
		func(ctx context.Context, in *struct {
			Child string `query:"child"`
			Days  int    `query:"days" minimum:"1" maximum:"30" default:"7" doc:"How many days back from today"`
		}) (*struct{ Body rules.UsageReport }, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			// Days are the tablets' local dates; a day of slack covers time zones ahead of the server.
			from := time.Now().AddDate(0, 0, -in.Days).Format("2006-01-02")
			kids, err := s.kids(ctx, in.Child)
			if err != nil {
				return nil, err
			}
			rep, err := r.Usage(ctx, kids, from, 15)
			if err != nil {
				return nil, err
			}
			return &struct{ Body rules.UsageReport }{Body: *rep}, nil
		})

	huma.Register(a, secured(huma.Operation{OperationID: "web-history", Method: http.MethodGet, Path: "/api/v1/reports/web",
		Summary: "Pages children opened in a browser", Description: "Read from the browser's address bar on tablets with accessibility on. Kept 30 days.",
		Tags: []string{"Reports"}}, auth.RoleViewer),
		func(ctx context.Context, in *struct {
			Child string `query:"child"`
			Host  string `query:"host" doc:"Only visits to this site"`
			Days  int    `query:"days" minimum:"1" maximum:"30" default:"7"`
			Limit int    `query:"limit" minimum:"1" maximum:"1000" default:"300"`
		}) (*struct{ Body rules.WebHistory }, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			kids, err := s.kids(ctx, in.Child)
			if err != nil {
				return nil, err
			}
			h, err := r.WebHistory(ctx, kids, in.Host, time.Now().AddDate(0, 0, -in.Days), in.Limit)
			if err != nil {
				return nil, err
			}
			return &struct{ Body rules.WebHistory }{Body: *h}, nil
		})

	// Daily app limits
	type appLimitsBody struct {
		Items []rules.AppLimit `json:"items" maxItems:"500"`
	}
	huma.Register(a, secured(huma.Operation{OperationID: "get-child-app-limits", Method: http.MethodGet, Path: "/api/v1/children/{id}/app-limits",
		Summary: "A child's daily time limits per app or app group", Tags: tagC}, auth.RoleViewer),
		func(ctx context.Context, in *IDPath) (*struct{ Body appLimitsBody }, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			if err := s.requireChild(ctx, in.ID); err != nil {
				return nil, err
			}
			if _, err := r.Child(ctx, in.ID); err != nil {
				return nil, rulesErr(err)
			}
			l, err := r.AppLimits(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return &struct{ Body appLimitsBody }{Body: appLimitsBody{Items: l}}, nil
		})
	huma.Register(a, secured(huma.Operation{OperationID: "set-child-app-limits", Method: http.MethodPut, Path: "/api/v1/children/{id}/app-limits",
		Summary: "Replace a child's daily app limits", Description: "Each limit names an app or an app group (its apps count together). Always-allowed apps are never limited.", Tags: tagC}, auth.RoleAdmin),
		func(ctx context.Context, in *struct {
			IDPath
			Body appLimitsBody
		}) (*struct{ Body appLimitsBody }, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			if _, err := r.Child(ctx, in.ID); err != nil {
				return nil, rulesErr(err)
			}
			if err := r.SetAppLimits(ctx, in.ID, in.Body.Items); err != nil {
				return nil, rulesErr(err)
			}
			l, err := r.AppLimits(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return &struct{ Body appLimitsBody }{Body: appLimitsBody{Items: l}}, nil
		})

	// Earning
	huma.Register(a, secured(huma.Operation{OperationID: "get-child-earning", Method: http.MethodGet, Path: "/api/v1/children/{id}/earning",
		Summary: "How a child earns minutes", Description: "Defaults apply until settings are saved.", Tags: tagC}, auth.RoleViewer),
		func(ctx context.Context, in *IDPath) (*struct{ Body rules.Earning }, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			if err := s.requireChild(ctx, in.ID); err != nil {
				return nil, err
			}
			e, err := r.Earning(ctx, in.ID)
			if err != nil {
				return nil, rulesErr(err)
			}
			return &struct{ Body rules.Earning }{Body: *e}, nil
		})
	huma.Register(a, secured(huma.Operation{OperationID: "set-child-earning", Method: http.MethodPut, Path: "/api/v1/children/{id}/earning",
		Summary: "Set how a child earns minutes", Tags: tagC}, auth.RoleAdmin),
		func(ctx context.Context, in *struct {
			IDPath
			Body rules.Earning
		}) (*struct{ Body rules.Earning }, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			if err := r.SetEarning(ctx, in.ID, &in.Body); err != nil {
				return nil, rulesErr(err)
			}
			e, err := r.Earning(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return &struct{ Body rules.Earning }{Body: *e}, nil
		})

	// Settings for everyone, which a child overrides with their own.
	tagE := []string{"Everyone"}
	huma.Register(a, secured(huma.Operation{OperationID: "get-global-earning", Method: http.MethodGet, Path: "/api/v1/everyone/earning",
		Summary: "How every child earns minutes unless they have their own settings", Tags: tagE}, auth.RoleViewer),
		func(ctx context.Context, _ *struct{}) (*struct{ Body rules.Earning }, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			e, err := r.GlobalEarning(ctx)
			if err != nil {
				return nil, err
			}
			return &struct{ Body rules.Earning }{Body: *e}, nil
		})
	huma.Register(a, secured(huma.Operation{OperationID: "set-global-earning", Method: http.MethodPut, Path: "/api/v1/everyone/earning",
		Summary: "Set how every child without their own settings earns minutes", Tags: tagE}, auth.RoleAdmin),
		func(ctx context.Context, in *struct{ Body rules.Earning }) (*struct{ Body rules.Earning }, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			if err := r.SetGlobalEarning(ctx, &in.Body); err != nil {
				return nil, rulesErr(err)
			}
			s.audit(ctx, "everyone.earning.set", "")
			e, err := r.GlobalEarning(ctx)
			if err != nil {
				return nil, err
			}
			return &struct{ Body rules.Earning }{Body: *e}, nil
		})
	huma.Register(a, secured(huma.Operation{OperationID: "clear-child-earning", Method: http.MethodDelete, Path: "/api/v1/children/{id}/earning",
		Summary: "Drop a child's own earning settings", Description: "The child follows everyone's settings again.", Tags: tagC}, auth.RoleAdmin),
		func(ctx context.Context, in *IDPath) (*struct{ Body rules.Earning }, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			if err := r.ClearEarning(ctx, in.ID); err != nil {
				return nil, rulesErr(err)
			}
			e, err := r.Earning(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return &struct{ Body rules.Earning }{Body: *e}, nil
		})
	huma.Register(a, secured(huma.Operation{OperationID: "get-global-app-limits", Method: http.MethodGet, Path: "/api/v1/everyone/app-limits",
		Summary: "Daily app limits for every child", Description: "A child's own limit on the same app or group replaces one of these.", Tags: tagE}, auth.RoleViewer),
		func(ctx context.Context, _ *struct{}) (*struct{ Body appLimitsBody }, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			l, err := r.AppLimits(ctx, "")
			if err != nil {
				return nil, err
			}
			return &struct{ Body appLimitsBody }{Body: appLimitsBody{Items: l}}, nil
		})
	huma.Register(a, secured(huma.Operation{OperationID: "set-global-app-limits", Method: http.MethodPut, Path: "/api/v1/everyone/app-limits",
		Summary: "Replace the daily app limits for every child", Tags: tagE}, auth.RoleAdmin),
		func(ctx context.Context, in *struct{ Body appLimitsBody }) (*struct{ Body appLimitsBody }, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			if err := r.SetAppLimits(ctx, "", in.Body.Items); err != nil {
				return nil, rulesErr(err)
			}
			s.audit(ctx, "everyone.app_limits.set", "")
			l, err := r.AppLimits(ctx, "")
			if err != nil {
				return nil, err
			}
			return &struct{ Body appLimitsBody }{Body: appLimitsBody{Items: l}}, nil
		})
	huma.Register(a, secured(huma.Operation{OperationID: "get-global-network", Method: http.MethodGet, Path: "/api/v1/everyone/network",
		Summary: "DNS filter settings for every device without its own", Tags: tagE}, auth.RoleViewer),
		func(ctx context.Context, _ *struct{}) (*struct{ Body rules.NetworkDefaults }, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			n, err := r.GlobalNetwork(ctx)
			if err != nil {
				return nil, err
			}
			return &struct{ Body rules.NetworkDefaults }{Body: *n}, nil
		})
	huma.Register(a, secured(huma.Operation{OperationID: "set-global-network", Method: http.MethodPut, Path: "/api/v1/everyone/network",
		Summary: "Set the DNS filter for every device without its own network settings", Tags: tagE}, auth.RoleAdmin),
		func(ctx context.Context, in *struct{ Body rules.NetworkDefaults }) (*struct{ Body rules.NetworkDefaults }, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			if err := r.SetGlobalNetwork(ctx, in.Body); err != nil {
				return nil, err
			}
			s.audit(ctx, "everyone.network.set", "")
			s.d.Hub.NotifyDevices("rules.updated")
			return &struct{ Body rules.NetworkDefaults }{Body: in.Body}, nil
		})

	// Earning controls per game and grade
	type gameGradesBody struct {
		Items []rules.GameGrade `json:"items" maxItems:"1000"`
	}
	huma.Register(a, secured(huma.Operation{OperationID: "get-game-grades", Method: http.MethodGet, Path: "/api/v1/game-grades",
		Summary: "Earning controls for every game in every grade", Description: "The full matrix, defaults included (on, weight 1, no level shift).", Tags: tagC}, auth.RoleViewer),
		func(ctx context.Context, _ *struct{}) (*struct{ Body gameGradesBody }, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			l, err := r.GameGrades(ctx)
			return &struct{ Body gameGradesBody }{Body: gameGradesBody{Items: l}}, err
		})
	huma.Register(a, secured(huma.Operation{OperationID: "set-game-grades", Method: http.MethodPut, Path: "/api/v1/game-grades",
		Summary: "Change earning controls per game and grade", Description: "Saves the cells given; others keep their value. Answers with the full matrix.", Tags: tagC}, auth.RoleAdmin),
		func(ctx context.Context, in *struct{ Body gameGradesBody }) (*struct{ Body gameGradesBody }, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			if err := r.SetGameGrades(ctx, in.Body.Items); err != nil {
				return nil, rulesErr(err)
			}
			l, err := r.GameGrades(ctx)
			return &struct{ Body gameGradesBody }{Body: gameGradesBody{Items: l}}, err
		})

	// Schedules
	huma.Register(a, secured(huma.Operation{OperationID: "list-schedules", Method: http.MethodGet, Path: "/api/v1/children/{id}/schedules", Summary: "A child's schedules", Tags: tagS}, auth.RoleViewer),
		func(ctx context.Context, in *IDPath) (*ScheduleListOutput, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			if err := s.requireChild(ctx, in.ID); err != nil {
				return nil, err
			}
			if _, err := r.Child(ctx, in.ID); err != nil {
				return nil, rulesErr(err)
			}
			list, err := r.Schedules(ctx, in.ID)
			out := &ScheduleListOutput{}
			out.Body.Items = list
			return out, err
		})
	saveSchedule := func(ctx context.Context, sc rules.Schedule, b ScheduleBody) (*ScheduleOutput, error) {
		if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
			return nil, err
		}
		sc.Name, sc.Priority, sc.Windows, sc.Enabled = b.Name, b.Priority, b.Windows, b.Enabled == nil || *b.Enabled
		if b.ChildIDs != nil {
			sc.ChildIDs = b.ChildIDs
		}
		if sc.Windows == nil {
			sc.Windows = []rules.Window{}
		}
		if err := r.SaveSchedule(ctx, &sc); err != nil {
			return nil, rulesErr(err)
		}
		got, err := r.Schedule(ctx, sc.ID)
		if err != nil {
			return nil, rulesErr(err)
		}
		return &ScheduleOutput{Body: *got}, nil
	}
	huma.Register(a, secured(huma.Operation{OperationID: "create-schedule", Method: http.MethodPost, Path: "/api/v1/children/{id}/schedules", Summary: "Add a schedule for a child", Tags: tagS, DefaultStatus: http.StatusCreated}, auth.RoleAdmin),
		func(ctx context.Context, in *ScheduleCreateInput) (*ScheduleOutput, error) {
			return saveSchedule(ctx, rules.Schedule{ChildIDs: []string{in.ID}}, in.Body)
		})
	huma.Register(a, secured(huma.Operation{OperationID: "list-all-schedules", Method: http.MethodGet, Path: "/api/v1/schedules", Summary: "Every schedule, with the children each applies to", Tags: tagS}, auth.RoleViewer),
		func(ctx context.Context, _ *struct{}) (*ScheduleListOutput, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			list, err := r.Schedules(ctx, "")
			if err != nil {
				return nil, err
			}
			out := &ScheduleListOutput{}
			out.Body.Items = []rules.Schedule{}
			for i := range list {
				if ok, err := s.seesSchedule(ctx, &list[i]); err != nil {
					return nil, err
				} else if ok {
					out.Body.Items = append(out.Body.Items, list[i])
				}
			}
			return out, nil
		})
	huma.Register(a, secured(huma.Operation{OperationID: "create-shared-schedule", Method: http.MethodPost, Path: "/api/v1/schedules", Summary: "Add a schedule for one or more children", Tags: tagS, DefaultStatus: http.StatusCreated}, auth.RoleAdmin),
		func(ctx context.Context, in *struct{ Body ScheduleBody }) (*ScheduleOutput, error) {
			return saveSchedule(ctx, rules.Schedule{}, in.Body)
		})
	huma.Register(a, secured(huma.Operation{OperationID: "get-schedule", Method: http.MethodGet, Path: "/api/v1/schedules/{id}", Summary: "One schedule", Tags: tagS}, auth.RoleViewer),
		func(ctx context.Context, in *IDPath) (*ScheduleOutput, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			sc, err := r.Schedule(ctx, in.ID)
			if err != nil {
				return nil, rulesErr(err)
			}
			if ok, err := s.seesSchedule(ctx, sc); err != nil || !ok {
				return nil, huma.Error404NotFound("not found")
			}
			return &ScheduleOutput{Body: *sc}, nil
		})
	huma.Register(a, secured(huma.Operation{OperationID: "update-schedule", Method: http.MethodPut, Path: "/api/v1/schedules/{id}", Summary: "Replace a schedule and its windows", Tags: tagS}, auth.RoleAdmin),
		func(ctx context.Context, in *ScheduleCreateInput) (*ScheduleOutput, error) {
			cur, err := r.Schedule(ctx, in.ID)
			if err != nil {
				return nil, rulesErr(err)
			}
			return saveSchedule(ctx, *cur, in.Body)
		})
	huma.Register(a, secured(huma.Operation{OperationID: "delete-schedule", Method: http.MethodDelete, Path: "/api/v1/schedules/{id}", Summary: "Remove a schedule", Tags: tagS, DefaultStatus: http.StatusNoContent}, auth.RoleAdmin),
		func(ctx context.Context, in *IDPath) (*struct{}, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			return nil, rulesErr(r.DeleteSchedule(ctx, in.ID))
		})

	// App groups
	huma.Register(a, secured(huma.Operation{OperationID: "list-app-groups", Method: http.MethodGet, Path: "/api/v1/app-groups", Summary: "List app groups", Tags: tagG}, auth.RoleViewer),
		func(ctx context.Context, _ *struct{}) (*GroupListOutput, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			list, err := r.Groups(ctx)
			if err != nil {
				return nil, err
			}
			sc, err := s.scope(ctx)
			if err != nil {
				return nil, err
			}
			out := &GroupListOutput{}
			out.Body.Items = []rules.AppGroup{}
			for _, g := range list {
				if g.ChildID == "" || sc.Has(g.ChildID) {
					out.Body.Items = append(out.Body.Items, g)
				}
			}
			return out, nil
		})
	saveGroup := func(ctx context.Context, id string, b GroupBody) (*GroupOutput, error) {
		if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
			return nil, err
		}
		if b.ChildID != "" {
			if _, err := r.Child(ctx, b.ChildID); err != nil {
				return nil, huma.Error422UnprocessableEntity("unknown child")
			}
		}
		g := rules.AppGroup{ID: id, ChildID: b.ChildID, Name: b.Name, Packages: b.Packages}
		if err := r.SaveGroup(ctx, &g); err != nil {
			return nil, rulesErr(err)
		}
		return &GroupOutput{Body: g}, nil
	}
	huma.Register(a, secured(huma.Operation{OperationID: "create-app-group", Method: http.MethodPost, Path: "/api/v1/app-groups", Summary: "Add an app group", Tags: tagG, DefaultStatus: http.StatusCreated}, auth.RoleAdmin),
		func(ctx context.Context, in *struct{ Body GroupBody }) (*GroupOutput, error) {
			return saveGroup(ctx, "", in.Body)
		})
	huma.Register(a, secured(huma.Operation{OperationID: "update-app-group", Method: http.MethodPut, Path: "/api/v1/app-groups/{id}", Summary: "Replace an app group", Tags: tagG}, auth.RoleAdmin),
		func(ctx context.Context, in *struct {
			IDPath
			Body GroupBody
		}) (*GroupOutput, error) {
			return saveGroup(ctx, in.ID, in.Body)
		})
	huma.Register(a, secured(huma.Operation{OperationID: "delete-app-group", Method: http.MethodDelete, Path: "/api/v1/app-groups/{id}", Summary: "Remove an app group not used by any schedule", Tags: tagG, DefaultStatus: http.StatusNoContent}, auth.RoleAdmin),
		func(ctx context.Context, in *IDPath) (*struct{}, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			return nil, rulesErr(r.DeleteGroup(ctx, in.ID))
		})

	// Always allowed and always blocked: global and per child.
	type pkgList struct {
		get func(context.Context, string) ([]string, error)
		set func(context.Context, string, []string) error
	}
	getPL := func(ctx context.Context, l pkgList, child string) (*PackagesOutput, error) {
		if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
			return nil, err
		}
		if child != "" {
			if err := s.requireChild(ctx, child); err != nil {
				return nil, err
			}
			if _, err := r.Child(ctx, child); err != nil {
				return nil, rulesErr(err)
			}
		}
		p, err := l.get(ctx, child)
		return &PackagesOutput{Body: PackagesBody{Packages: p}}, err
	}
	putPL := func(ctx context.Context, l pkgList, child string, pkgs []string) (*PackagesOutput, error) {
		if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
			return nil, err
		}
		if child != "" {
			if _, err := r.Child(ctx, child); err != nil {
				return nil, rulesErr(err)
			}
		}
		if err := l.set(ctx, child, pkgs); err != nil {
			return nil, err
		}
		return getPL(ctx, l, child)
	}
	for _, l := range []struct {
		pkgList
		slug, what, everyone, one string
	}{
		{pkgList{r.AlwaysAllowed, r.SetAlwaysAllowed}, "always-allowed", "allowed", "Apps never blocked or counted for any child", "Apps never blocked or counted for one child"},
		{pkgList{r.AlwaysBlocked, r.SetAlwaysBlocked}, "always-blocked", "blocked", "Apps never allowed for any child", "Apps never allowed for one child, whatever the schedule"},
	} {
		huma.Register(a, secured(huma.Operation{OperationID: "get-" + l.slug, Method: http.MethodGet, Path: "/api/v1/" + l.slug, Summary: l.everyone, Tags: tagG}, auth.RoleViewer),
			func(ctx context.Context, _ *struct{}) (*PackagesOutput, error) { return getPL(ctx, l.pkgList, "") })
		huma.Register(a, secured(huma.Operation{OperationID: "set-" + l.slug, Method: http.MethodPut, Path: "/api/v1/" + l.slug, Summary: "Replace the apps " + l.what + " for every child", Tags: tagG}, auth.RoleAdmin),
			func(ctx context.Context, in *struct{ Body PackagesBody }) (*PackagesOutput, error) {
				return putPL(ctx, l.pkgList, "", in.Body.Packages)
			})
		huma.Register(a, secured(huma.Operation{OperationID: "get-child-" + l.slug, Method: http.MethodGet, Path: "/api/v1/children/{id}/" + l.slug, Summary: l.one, Tags: tagG}, auth.RoleViewer),
			func(ctx context.Context, in *IDPath) (*PackagesOutput, error) { return getPL(ctx, l.pkgList, in.ID) })
		huma.Register(a, secured(huma.Operation{OperationID: "set-child-" + l.slug, Method: http.MethodPut, Path: "/api/v1/children/{id}/" + l.slug, Summary: "Replace one child's " + l.what + " apps", Tags: tagG}, auth.RoleAdmin),
			func(ctx context.Context, in *struct {
				IDPath
				Body PackagesBody
			}) (*PackagesOutput, error) {
				return putPL(ctx, l.pkgList, in.ID, in.Body.Packages)
			})
	}

	// Device assignment and override PIN
	huma.Register(a, secured(huma.Operation{OperationID: "get-device-assignment", Method: http.MethodGet, Path: "/api/v1/devices/{id}/assignment", Summary: "Which children use a device", Tags: []string{"Devices"}}, auth.RoleViewer),
		func(ctx context.Context, in *IDPath) (*AssignmentOutput, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			if err := s.requireDeviceScope(ctx, in.ID); err != nil {
				return nil, err
			}
			if _, err := s.d.Devices.Get(ctx, in.ID); err != nil {
				return nil, deviceErr(err)
			}
			as, err := r.Assignment(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return &AssignmentOutput{Body: *as}, nil
		})
	huma.Register(a, secured(huma.Operation{OperationID: "set-device-assignment", Method: http.MethodPut, Path: "/api/v1/devices/{id}/assignment", Summary: "Set which children use a device", Tags: []string{"Devices"}}, auth.RoleAdmin),
		func(ctx context.Context, in *struct {
			IDPath
			Body rules.Assignment
		}) (*AssignmentOutput, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			if _, err := s.d.Devices.Get(ctx, in.ID); err != nil {
				return nil, deviceErr(err)
			}
			if err := r.SetAssignment(ctx, in.ID, &in.Body); err != nil {
				return nil, rulesErr(err)
			}
			return &AssignmentOutput{Body: in.Body}, nil
		})
	pinOut := func(ctx context.Context, id string, rotate bool) (*PinOutput, error) {
		if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
			return nil, err
		}
		if _, err := s.d.Devices.Get(ctx, id); err != nil {
			return nil, deviceErr(err)
		}
		if rotate {
			if _, err := r.RotatePIN(ctx, id); err != nil {
				return nil, err
			}
		}
		pin, at, err := r.PIN(ctx, id)
		if err != nil {
			return nil, err
		}
		s.audit(ctx, map[bool]string{false: "device.pin.view", true: "device.pin.rotate"}[rotate], id)
		out := &PinOutput{}
		out.Body.PIN, out.Body.RotatedAt = pin, at
		return out, nil
	}
	huma.Register(a, secured(huma.Operation{OperationID: "get-device-pin", Method: http.MethodGet, Path: "/api/v1/devices/{id}/pin", Summary: "Show a device's override PIN (audited)", Tags: []string{"Devices"}}, auth.RoleAdmin),
		func(ctx context.Context, in *IDPath) (*PinOutput, error) { return pinOut(ctx, in.ID, false) })
	huma.Register(a, secured(huma.Operation{OperationID: "rotate-device-pin", Method: http.MethodPost, Path: "/api/v1/devices/{id}/pin/rotate", Summary: "Set a new random override PIN", Tags: []string{"Devices"}}, auth.RoleAdmin),
		func(ctx context.Context, in *IDPath) (*PinOutput, error) { return pinOut(ctx, in.ID, true) })

	// Device side
	huma.Register(a, deviceOp(huma.Operation{OperationID: "device-rules", Method: http.MethodGet, Path: "/api/device/v1/rules",
		Summary: "The rules bundle for this device", Description: "Returns 304 with no body when `since` equals the current revision."}),
		func(ctx context.Context, in *struct {
			Since string `query:"since" doc:"Revision the device already holds"`
		}) (*struct{ Body *rules.Bundle }, error) {
			id, err := requireDevice(ctx)
			if err != nil {
				return nil, err
			}
			b, err := r.Bundle(ctx, id)
			if err != nil {
				return nil, err
			}
			s.d.Devices.RulesFetched(ctx, id, b.Revision)
			if in.Since != "" && in.Since == strconv.FormatInt(b.Revision, 10) {
				return nil, huma.Status304NotModified()
			}
			return &struct{ Body *rules.Bundle }{Body: b}, nil
		})
	huma.Register(a, deviceOp(huma.Operation{OperationID: "device-shared-time", Method: http.MethodGet, Path: "/api/device/v1/shared-time",
		Summary: "Time from the children's other devices", Description: "Limits and the bank are per child, shared by all their devices. " +
			"A device adds these totals to its own records; it fetches them at check-in and on the time.changed event."}),
		func(ctx context.Context, _ *struct{}) (*struct{ Body *rules.SharedTime }, error) {
			id, err := requireDevice(ctx)
			if err != nil {
				return nil, err
			}
			st, err := r.SharedTime(ctx, id)
			if err != nil {
				return nil, rulesErr(err)
			}
			return &struct{ Body *rules.SharedTime }{st}, nil
		})
	huma.Register(a, deviceOp(huma.Operation{OperationID: "device-events", Method: http.MethodPost, Path: "/api/device/v1/events",
		Summary: "Upload ledger entries", Description: "Entries already received (same device_seq) are ignored, so a device can resend after a failure."}),
		func(ctx context.Context, in *struct {
			Body struct {
				Ledger   []rules.LedgerEntry      `json:"ledger" maxItems:"5000"`
				Attempts []rules.Attempt          `json:"attempts,omitempty" maxItems:"5000" doc:"Earning questions answered or skipped"`
				Usage    []rules.UsageDay         `json:"usage,omitempty" maxItems:"5000" doc:"Foreground time per app, child and local day (absolute totals)"`
				Web      []rules.WebVisit         `json:"web,omitempty" maxItems:"5000" doc:"Pages seen open in a browser"`
				DNS      []rules.DNSDay           `json:"dns,omitempty" maxItems:"5000" doc:"Domains looked up through the DNS filter per child and local day (absolute totals)"`
				Temp     []rules.DeviceTempWindow `json:"temp_windows,omitempty" maxItems:"100" doc:"Temporary windows started from the tablet's admin menu (each stored once; guardians are told)"`
				Calls    []rules.DeviceCall       `json:"calls,omitempty" maxItems:"5000" doc:"Call-log entries (each stored once); an emergency call alerts guardians at once"`
				Overuse  []rules.Overuse          `json:"overuse,omitempty" maxItems:"100" doc:"Limits a child went past because devices were offline; logged once per window as a warning"`
			}
		}) (*struct {
			Body struct {
				Accepted int `json:"accepted"`
			}
		}, error) {
			id, err := requireDevice(ctx)
			if err != nil {
				return nil, err
			}
			n, err := r.AddLedger(ctx, id, in.Body.Ledger)
			if err != nil {
				return nil, rulesErr(err)
			}
			if _, err := r.AddAttempts(ctx, id, in.Body.Attempts); err != nil {
				return nil, rulesErr(err)
			}
			if err := r.SetUsage(ctx, id, in.Body.Usage); err != nil {
				return nil, rulesErr(err)
			}
			if err := r.AddWebVisits(ctx, id, in.Body.Web); err != nil {
				return nil, rulesErr(err)
			}
			if err := r.SetDNS(ctx, id, in.Body.DNS); err != nil {
				return nil, rulesErr(err)
			}
			if err := s.callsFromDevice(ctx, id, in.Body.Calls); err != nil {
				return nil, rulesErr(err)
			}
			if err := s.tempWindowsFromDevice(ctx, id, in.Body.Temp); err != nil {
				return nil, rulesErr(err)
			}
			fresh, err := r.RecordOveruse(ctx, id, in.Body.Overuse)
			if err != nil {
				return nil, rulesErr(err)
			}
			for _, o := range fresh {
				s.d.Hub.EventAbout("child.time_overused", map[string]any{"childId": o.ChildID, "deviceId": id, "ref": o.Ref, "seconds": o.Seconds}, o.ChildID)
			}
			s.d.Devices.Uploaded(ctx, id)
			// Time is shared across a child's devices: let the others count this upload.
			if n > 0 || len(in.Body.Usage) > 0 {
				s.d.Hub.NotifyOtherDevices("time.changed", id)
			}
			out := &struct {
				Body struct {
					Accepted int `json:"accepted"`
				}
			}{}
			out.Body.Accepted = n
			return out, nil
		})
}
