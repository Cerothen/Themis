// Package api builds the one Huma API (OpenAPI 3.1 at /api/openapi.yaml):
// the admin API under /api/v1 and the device API under /api/device/v1.
package api

import (
	"errors"
	"log/slog"
	"net/http"
	"reflect"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"github.com/Cerothen/themis/server/internal/api/device"
	v1 "github.com/Cerothen/themis/server/internal/api/v1"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/version"
)

// Title is the API title in the OpenAPI document.
const Title = "Parental control server API"

// New registers every operation on r and returns the Huma API. Registration
// touches no service, so New(chi.NewRouter(), &v1.Deps{...}) prints the document.
func New(r chi.Router, d *v1.Deps) huma.API {
	cfg := huma.DefaultConfig(Title, version.Version)
	cfg.OpenAPIPath = "/api/openapi"
	cfg.DocsPath = "/api/docs"
	cfg.SchemasPath = "/api/schemas"
	cfg.Info.Description = "Single API used by the web UI and any other client. Admin routes are under /api/v1; device routes under /api/device/v1."
	cfg.Info.License = &huma.License{Name: "Apache-2.0", Identifier: "Apache-2.0"}
	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"session": {Type: "apiKey", In: "cookie", Name: "session"},
		"token":   {Type: "http", Scheme: "bearer", Description: "Personal access token (thm_...)"},
		"device":  {Type: "http", Scheme: "bearer", Description: "Short-lived device token from POST /api/device/v1/session"},
	}
	cfg.Components.Schemas = huma.NewMapRegistry("#/components/schemas/", schemaNamer)
	huma.NewErrorWithContext = hideInternals
	a := humachi.New(r, cfg)
	a.UseMiddleware(gate(a))
	v1.Register(a, d)
	device.Register(a, d)
	return a
}

// hideInternals keeps the database's and the system's own words out of answers; the log has them.
func hideInternals(c huma.Context, status int, msg string, errs ...error) huma.StatusError {
	if status == http.StatusInternalServerError {
		slog.Error("a request failed", "operation", c.Operation().OperationID, "error", errors.Join(errs...))
		errs = nil
	}
	return huma.NewError(status, msg, errs...)
}

// open names the operations that answer without a sign-in or a device's token.
var open = map[string]bool{
	"first-run": true, "login": true, "login-second-step": true, "login-passkey": true, "login-passkey-start": true,
	"oidc-start": true, "oidc-callback": true, "logout": true,
	"get-auth-config": true, "get-branding": true, "get-branding-logo": true, "get-branding-wordmark": true, "get-branding-background": true,
	"device-server-identity": true, "device-enroll": true, "device-session": true, "device-logo": true, "device-branding-picture": true,
}

// gate turns away strangers before their request's body is read, so that nobody without an
// account or an enrolled device can fill the disk or the memory. An operation that takes large
// files names its permission in Metadata[v1.Needs], which is checked here for the same reason.
// The operations still check for themselves.
func gate(a huma.API) func(huma.Context, func(huma.Context)) {
	return func(c huma.Context, next func(huma.Context)) {
		op := c.Operation()
		if !open[op.OperationID] {
			p := auth.FromContext(c.Context())
			perm, _ := op.Metadata[v1.Needs].(string)
			switch {
			case p == nil && device.FromContext(c.Context()) == "":
				_ = huma.WriteErr(a, c, http.StatusUnauthorized, "sign in required")
				return
			case perm != "" && !p.Can(perm):
				_ = huma.WriteErr(a, c, http.StatusForbidden, "not allowed")
				return
			}
		}
		next(c)
	}
}

var renamed = map[string]string{"devices.Device": "DeviceStatus", "devices.Command": "Command", "devices.Capability": "ReportedCapability"}

// schemaNamer keeps API types' plain names and prefixes types from other
// packages (policy.Place becomes PolicyPlace) so names never collide.
func schemaNamer(t reflect.Type, hint string) string {
	name := huma.DefaultSchemaNamer(t, hint)
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Map {
		t = t.Elem()
	}
	pkg := t.PkgPath()
	if pkg == "" || strings.HasSuffix(pkg, "/api/v1") || strings.HasSuffix(pkg, "/api/crud") || strings.HasSuffix(pkg, "/api/device") {
		return name
	}
	base := pkg[strings.LastIndex(pkg, "/")+1:]
	if n, ok := renamed[base+"."+name]; ok {
		return n
	}
	prefix := strings.ToUpper(base[:1]) + base[1:]
	if strings.HasPrefix(name, prefix) {
		return name
	}
	return prefix + name
}
