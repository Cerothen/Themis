// Package api defines the HTTP API with Huma, which also produces the
// OpenAPI 3.1 document served at /api/openapi.yaml.
package api

import (
	"context"
	"database/sql"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/games"
	"github.com/Cerothen/themis/server/internal/hub"
	"github.com/Cerothen/themis/server/internal/push"
	"github.com/Cerothen/themis/server/internal/release"
	"github.com/Cerothen/themis/server/internal/rules"
	"github.com/Cerothen/themis/server/internal/version"
	"github.com/Cerothen/themis/server/internal/wake"
)

// Deps are the services handlers use. They may be nil when the API is built
// only to print the OpenAPI document.
type Deps struct {
	DB            *sql.DB
	Auth          *auth.Service
	TLSMode       string
	CAFingerprint string
	ProductName   string
	PublicURL     string
	DataDir       string
	Devices       *devices.Service
	Hub           *hub.Hub
	Rules         *rules.Service
	Release       *release.Store   // defaults to the APK in DataDir
	Push          *push.Service    // nil turns push off
	Library       *release.Library // APKs to install on tablets; defaults to DataDir
	Wake          *wake.Service    // nil turns wake-ups off
	Games         *games.Store     // custom game packages
}

// Server holds the handlers.
type Server struct {
	d    Deps
	live liveFrames
}

// Title is the API title in the OpenAPI document.
const Title = "Parental control server API"

// New registers every operation on r and returns the Huma API.
func New(r chi.Router, d Deps) huma.API {
	cfg := huma.DefaultConfig(Title, version.Version)
	cfg.OpenAPIPath = "/api/openapi"
	cfg.DocsPath = "/api/docs"
	cfg.SchemasPath = "/api/schemas"
	cfg.Info.Description = "Single API used by the web UI and any other client. Guardian routes are under /api/v1; device routes under /api/device/v1."
	cfg.Info.License = &huma.License{Name: "Apache-2.0", Identifier: "Apache-2.0"}
	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"session": {Type: "apiKey", In: "cookie", Name: "session"},
		"device":  {Type: "http", Scheme: "bearer", Description: "Short-lived device token from /api/device/v1/auth/token"},
	}
	a := humachi.New(r, cfg)
	if d.Release == nil {
		d.Release = &release.Store{DataDir: d.DataDir}
	}
	if d.Library == nil {
		d.Library = &release.Library{DB: d.DB, DataDir: d.DataDir}
	}
	if d.Games == nil {
		d.Games = &games.Store{DB: d.DB} // OpenAPI generation only
	}
	s := &Server{d: d}
	a.UseMiddleware(s.auditMiddleware)
	s.registerSystem(a)
	s.registerAudit(a)
	s.registerBackup(a)
	s.registerAuth(a)
	s.registerGuardians(a)
	s.registerDevices(a)
	s.registerDeviceAPI(a)
	s.registerDownloads(a)
	s.registerRules(a)
	s.registerApps(a)
	s.registerScreenshots(a)
	s.registerLive(a)
	s.registerTimeRequests(a)
	s.registerPush(a)
	s.registerLibrary(a)
	s.registerCustomGames(a)
	return a
}

// requireRole returns a 401 or 403 error unless the caller has at least min.
func requireRole(ctx context.Context, min string) (*auth.Principal, error) {
	p := auth.FromContext(ctx)
	if p == nil {
		return nil, huma.Error401Unauthorized("sign in required")
	}
	if !auth.AtLeast(p.Role, min) {
		return nil, huma.Error403Forbidden("requires role " + min)
	}
	return p, nil
}

// secured marks an operation as needing a session and records its minimum role.
func secured(op huma.Operation, role string) huma.Operation {
	op.Security = []map[string][]string{{"session": {}}}
	if op.Extensions == nil {
		op.Extensions = map[string]any{}
	}
	op.Extensions["x-themis-role"] = role
	return op
}

// Redirect is an output that sends the browser elsewhere.
type Redirect struct {
	Status   int
	Location string `header:"Location"`
}

func redirect(to string) *Redirect { return &Redirect{Status: http.StatusFound, Location: to} }
