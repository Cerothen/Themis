// Package webui serves the built web UI embedded in the binary.
//
// dist/ is filled by the web build (web/ "npm run build" copies its output
// here). Without it the server answers with a short notice instead.
package webui

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"
)

//go:embed all:dist
var embedded embed.FS

var buildTag = regexp.MustCompile(`<meta name="web-build" content="([0-9a-f]+)"`)

// Build names the version of the embedded web UI, which its build wrote into index.html; "" without one.
func Build() string {
	page, _ := embedded.ReadFile("dist/index.html")
	if m := buildTag.FindSubmatch(page); m != nil {
		return string(m[1])
	}
	return ""
}

// Handler serves static files and falls back to index.html for client routes.
func Handler() http.Handler {
	sub, _ := fs.Sub(embedded, "dist")
	files := http.FileServer(http.FS(sub))
	if _, err := fs.Stat(sub, "index.html"); err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(notBuilt))
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p == "" {
			p = "index.html"
		}
		if _, err := fs.Stat(sub, p); err != nil {
			// Unknown path: let the SPA router handle it.
			r = r.Clone(r.Context())
			r.URL.Path = "/"
			p = "index.html"
		}
		if p == "index.html" || p == "sw.js" {
			w.Header().Set("Cache-Control", "no-cache")
		} else if strings.HasPrefix(p, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	})
}

const notBuilt = `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><title>Web UI not built</title></head>
<body><p>The web UI is not built into this binary. Run <code>make web</code> and rebuild the server. The API is available under <a href="/api/docs">/api/docs</a>.</p></body></html>`
