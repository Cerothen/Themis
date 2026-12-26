package app

import (
	"net/http"
	"net/url"
	"strings"

	v1 "github.com/Cerothen/themis/server/internal/api/v1"
	"github.com/Cerothen/themis/server/internal/config"
	"github.com/Cerothen/themis/server/internal/games"
	"github.com/Cerothen/themis/server/internal/webui"
)

// securityHeaders tells browsers what pages of this server may do, so that a hole in one place
// isn't enough: no scripts but the web app's own files, no framing by other sites, no guessing of
// file types, no addresses of pages in requests to other sites. A handler that needs something
// else, such as the games and the API reference, sets its own policy.
func securityHeaders(cfg config.Config) func(http.Handler) http.Handler {
	tiles := ""
	if u, err := url.Parse(strings.ReplaceAll(cfg.Maps.TileURL, "{s}", "x")); err == nil && u.Host != "" {
		// Tile servers are often numbered: https://{s}.tile.example.org.
		tiles = " " + u.Scheme + "://" + u.Host
		if strings.Contains(cfg.Maps.TileURL, "://{s}.") {
			tiles = " " + u.Scheme + "://*" + strings.TrimPrefix(u.Host, "x")
		}
	}
	build := webui.Build()
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Referrer-Policy", "strict-origin-when-cross-origin") // map servers ask for the origin
			h.Set("Cross-Origin-Opener-Policy", "same-origin")
			if r.TLS != nil || strings.HasPrefix(cfg.PublicURL, "https://") {
				h.Set("Strict-Transport-Security", "max-age=31536000")
			}
			if strings.HasPrefix(r.URL.Path, games.ReplayPrefix) {
				next.ServeHTTP(w, r)
				return
			}
			h.Set("X-Frame-Options", "SAMEORIGIN")
			if strings.HasPrefix(r.URL.Path, "/api/") {
				if build != "" && strings.HasPrefix(r.URL.Path, v1.Prefix+"/") {
					h.Set("X-Web-Build", build) // an open page sees that it is out of date
				}
				h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			} else {
				host := ""
				if !strings.ContainsAny(r.Host, " ;,'") {
					host = " ws://" + r.Host + " wss://" + r.Host // some browsers don't count these as 'self'
				}
				// Styles are set by the components as they draw. Games run in frames of this server, which
				// must not be able to go to another site.
				h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:"+tiles+
					"; font-src 'self' data:; media-src 'self' data: blob:; connect-src 'self'"+host+
					"; worker-src 'self'; frame-src 'self'; frame-ancestors 'self'; object-src 'none'; base-uri 'none'; form-action 'self'")
			}
			next.ServeHTTP(w, r)
		})
	}
}
