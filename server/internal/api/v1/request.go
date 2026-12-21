package v1

import (
	"context"
	"net/http"
)

type reqKey struct{}

// RequestMiddleware keeps the *http.Request in the context for handlers that
// need it (sessions, redirects, client address).
func RequestMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), reqKey{}, r)))
	})
}

func requestFrom(ctx context.Context) *http.Request {
	r, _ := ctx.Value(reqKey{}).(*http.Request)
	if r == nil {
		r, _ = http.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
	}
	return r.WithContext(ctx)
}
