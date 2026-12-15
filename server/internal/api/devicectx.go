package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/devices"
)

type deviceKey struct{}

// DeviceMiddleware resolves a device bearer token into the request context.
func DeviceMiddleware(d *devices.Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok && d != nil {
				if id, err := d.Authenticate(r.Context(), tok); err == nil {
					r = r.WithContext(context.WithValue(r.Context(), deviceKey{}, id))
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// DeviceFromContext returns the authenticated device id, or "".
func DeviceFromContext(ctx context.Context) string {
	id, _ := ctx.Value(deviceKey{}).(string)
	return id
}

func requireDevice(ctx context.Context) (string, error) {
	id := DeviceFromContext(ctx)
	if id == "" {
		return "", huma.Error401Unauthorized("device token required")
	}
	return id, nil
}

func deviceOp(op huma.Operation) huma.Operation {
	op.Security = []map[string][]string{{"device": {}}}
	op.Tags = []string{"Device API"}
	return op
}
