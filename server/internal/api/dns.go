package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/rules"
	"github.com/danielgtaylor/huma/v2"
)

// registerDNS adds the DNS filter's settings, domain lists and report.
func (s *Server) registerDNS(a huma.API) {
	r := s.d.Rules
	tags := []string{"DNS filter"}

	getRules := func(ctx context.Context, child string) (*struct{ Body rules.DomainRules }, error) {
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
		d, err := r.DomainRulesFor(ctx, child)
		if err != nil {
			return nil, err
		}
		return &struct{ Body rules.DomainRules }{Body: *d}, nil
	}
	putRules := func(ctx context.Context, child string, body rules.DomainRules) (*struct{ Body rules.DomainRules }, error) {
		if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
			return nil, err
		}
		if child != "" {
			if _, err := r.Child(ctx, child); err != nil {
				return nil, rulesErr(err)
			}
		}
		if err := r.SetDomainRules(ctx, child, body); err != nil {
			return nil, err
		}
		s.audit(ctx, "domains.set", child)
		return getRules(ctx, child)
	}
	huma.Register(a, secured(huma.Operation{OperationID: "get-domain-rules", Method: http.MethodGet, Path: "/api/v1/domain-rules",
		Summary: "Domains blocked or allowed for every child", Tags: tags}, auth.RoleViewer),
		func(ctx context.Context, _ *struct{}) (*struct{ Body rules.DomainRules }, error) {
			return getRules(ctx, "")
		})
	huma.Register(a, secured(huma.Operation{OperationID: "set-domain-rules", Method: http.MethodPut, Path: "/api/v1/domain-rules",
		Summary:     "Replace the domains blocked or allowed for every child",
		Description: "Entries are cleaned (scheme, path, port and a leading `*.` removed); invalid ones are dropped. A domain covers its subdomains.",
		Tags:        tags}, auth.RoleAdmin),
		func(ctx context.Context, in *struct{ Body rules.DomainRules }) (*struct{ Body rules.DomainRules }, error) {
			return putRules(ctx, "", in.Body)
		})
	huma.Register(a, secured(huma.Operation{OperationID: "get-child-domain-rules", Method: http.MethodGet, Path: "/api/v1/children/{id}/domain-rules",
		Summary: "Domains blocked or allowed for one child", Tags: tags}, auth.RoleViewer),
		func(ctx context.Context, in *IDPath) (*struct{ Body rules.DomainRules }, error) {
			return getRules(ctx, in.ID)
		})
	huma.Register(a, secured(huma.Operation{OperationID: "set-child-domain-rules", Method: http.MethodPut, Path: "/api/v1/children/{id}/domain-rules",
		Summary: "Replace the domains blocked or allowed for one child", Tags: tags}, auth.RoleAdmin),
		func(ctx context.Context, in *struct {
			IDPath
			Body rules.DomainRules
		}) (*struct{ Body rules.DomainRules }, error) {
			return putRules(ctx, in.ID, in.Body)
		})

	huma.Register(a, secured(huma.Operation{OperationID: "get-device-network", Method: http.MethodGet, Path: "/api/v1/devices/{id}/network",
		Summary: "A device's DNS filter and WireGuard settings", Description: "The tunnel configuration is returned to admins only.", Tags: tags}, auth.RoleViewer),
		func(ctx context.Context, in *IDPath) (*struct{ Body rules.DeviceNetwork }, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			if err := s.requireDeviceScope(ctx, in.ID); err != nil {
				return nil, err
			}
			if _, err := s.d.Devices.Get(ctx, in.ID); err != nil {
				return nil, deviceErr(err)
			}
			p := auth.FromContext(ctx)
			n, err := r.Network(ctx, in.ID, p != nil && auth.AtLeast(p.Role, auth.RoleAdmin))
			if err != nil {
				return nil, err
			}
			return &struct{ Body rules.DeviceNetwork }{Body: *n}, nil
		})
	huma.Register(a, secured(huma.Operation{OperationID: "set-device-network", Method: http.MethodPut, Path: "/api/v1/devices/{id}/network",
		Summary: "Set a device's DNS filter or WireGuard tunnel", Description: "The device applies it at its next rules fetch (at once when connected). The tablet app's own connection to this server never goes through either VPN.", Tags: tags}, auth.RoleAdmin),
		func(ctx context.Context, in *struct {
			IDPath
			Body rules.DeviceNetwork
		}) (*struct{ Body rules.DeviceNetwork }, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			if _, err := s.d.Devices.Get(ctx, in.ID); err != nil {
				return nil, deviceErr(err)
			}
			if err := r.SetNetwork(ctx, in.ID, in.Body); errors.Is(err, rules.ErrNetwork) {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			} else if err != nil {
				return nil, err
			}
			s.audit(ctx, "device.network.set", in.ID)
			n, err := r.Network(ctx, in.ID, true)
			if err != nil {
				return nil, err
			}
			return &struct{ Body rules.DeviceNetwork }{Body: *n}, nil
		})

	huma.Register(a, secured(huma.Operation{OperationID: "clear-device-network", Method: http.MethodDelete, Path: "/api/v1/devices/{id}/network",
		Summary: "Drop a device's own network settings", Description: "The device follows everyone's network settings again. Its stored WireGuard configuration is deleted.", Tags: tags}, auth.RoleAdmin),
		func(ctx context.Context, in *IDPath) (*struct{ Body rules.DeviceNetwork }, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			if _, err := s.d.Devices.Get(ctx, in.ID); err != nil {
				return nil, deviceErr(err)
			}
			if err := r.ClearNetwork(ctx, in.ID); err != nil {
				return nil, err
			}
			s.audit(ctx, "device.network.clear", in.ID)
			n, err := r.Network(ctx, in.ID, true)
			if err != nil {
				return nil, err
			}
			return &struct{ Body rules.DeviceNetwork }{Body: *n}, nil
		})

	huma.Register(a, secured(huma.Operation{OperationID: "domain-report", Method: http.MethodGet, Path: "/api/v1/reports/domains",
		Summary: "Domains children's tablets looked up", Description: "From tablets with the DNS filter on, one row per domain and app (the app is known on Android 10 and later). Domains matching a hidden pattern are left out unless all is set. Kept 30 days.", Tags: []string{"Reports"}}, auth.RoleViewer),
		func(ctx context.Context, in *struct {
			Child   string `query:"child"`
			Q       string `query:"q" doc:"Only domains containing this text"`
			Blocked bool   `query:"blocked" doc:"Only domains with blocked lookups"`
			All     bool   `query:"all" doc:"Include domains matching a hidden pattern"`
			Days    int    `query:"days" minimum:"1" maximum:"30" default:"7"`
			Limit   int    `query:"limit" minimum:"1" maximum:"1000" default:"300"`
		}) (*struct {
			Body struct {
				Items []rules.DomainTotal `json:"items"`
			}
		}, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			kids, err := s.kids(ctx, in.Child)
			if err != nil {
				return nil, err
			}
			list, err := r.Domains(ctx, kids, rules.DomainQuery{From: time.Now().AddDate(0, 0, -in.Days).Format("2006-01-02"), Q: in.Q,
				BlockedOnly: in.Blocked, ShowHidden: in.All, Limit: in.Limit})
			if err != nil {
				return nil, err
			}
			out := &struct {
				Body struct {
					Items []rules.DomainTotal `json:"items"`
				}
			}{}
			out.Body.Items = list
			return out, nil
		})

	huma.Register(a, secured(huma.Operation{OperationID: "get-hidden-domains", Method: http.MethodGet, Path: "/api/v1/reports/domains/hidden",
		Summary: "Domain patterns left out of the domain report", Tags: []string{"Reports"}}, auth.RoleViewer),
		func(ctx context.Context, _ *struct{}) (*struct{ Body rules.HiddenDomains }, error) {
			if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
				return nil, err
			}
			h, err := r.HiddenDomainPatterns(ctx)
			if err != nil {
				return nil, err
			}
			return &struct{ Body rules.HiddenDomains }{Body: *h}, nil
		})
	huma.Register(a, secured(huma.Operation{OperationID: "set-hidden-domains", Method: http.MethodPut, Path: "/api/v1/reports/domains/hidden",
		Summary:     "Replace the domain patterns left out of the domain report",
		Description: "Only hides rows in the report: lookups are still counted and filtered. `*` matches any characters; `*.example.com` also covers example.com. Patterns are lower-cased; a pattern of only `*` is dropped.",
		Tags:        []string{"Reports"}}, auth.RoleAdmin),
		func(ctx context.Context, in *struct{ Body rules.HiddenDomains }) (*struct{ Body rules.HiddenDomains }, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			if err := r.SetHiddenDomainPatterns(ctx, in.Body); err != nil {
				return nil, err
			}
			s.audit(ctx, "domains.hidden.set", "")
			h, err := r.HiddenDomainPatterns(ctx)
			if err != nil {
				return nil, err
			}
			return &struct{ Body rules.HiddenDomains }{Body: *h}, nil
		})
}
