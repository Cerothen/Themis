// Package api builds the one Huma API (OpenAPI 3.1 at /api/openapi.yaml):
// the admin API under /api/v1 and the device API under /api/device/v1.
package api

import (
	"reflect"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"github.com/Cerothen/themis/server/internal/api/device"
	v1 "github.com/Cerothen/themis/server/internal/api/v1"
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
	a := humachi.New(r, cfg)
	v1.Register(a, d)
	device.Register(a, d)
	return a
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
