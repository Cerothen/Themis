package games

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ReplayPrefix is where the replay viewer loads package files from.
const ReplayPrefix = "/api/replay-assets/"

// ReplayTTL is how long a replay URL works.
const ReplayTTL = time.Hour

// hostScript is the file name of the bridge injected into index.html for replays.
const hostScript = "__themis_host.js"

// replayBridge is shared/games/host.js (copied here by go generate; a test checks the copy):
// window.MDMBridge for the game, posting to the console, and the console's commands for the game.
//
//go:generate cp ../../../shared/games/host.js host.js
//go:embed host.js
var replayBridge string

func loadKey(p string) ([]byte, error) {
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		b = make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return nil, err
		}
		return b, os.WriteFile(p, b, 0o600)
	}
	if err == nil && len(b) < 32 {
		err = errors.New(p + " is too short")
	}
	return b, err
}

func (s *Store) sig(id, version string, exp int64) string {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte(id + "\n" + version + "\n" + strconv.FormatInt(exp, 10)))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:18])
}

// ReplayURL returns a signed path to a version's index.html, good for ReplayTTL. The replay iframe
// has an opaque origin and sends no cookies, so the signature is its only credential.
func (s *Store) ReplayURL(id, version string, now time.Time) (string, time.Time) {
	exp := now.Add(ReplayTTL)
	tok := strconv.FormatInt(exp.Unix(), 10) + "." + s.sig(id, version, exp.Unix())
	return ReplayPrefix + url.PathEscape(id) + "/" + url.PathEscape(version) + "/" + tok + "/index.html", exp
}

func (s *Store) verify(id, version, tok string, now time.Time) bool {
	e, sig, ok := strings.Cut(tok, ".")
	exp, err := strconv.ParseInt(e, 10, 64)
	if !ok || err != nil || now.Unix() > exp {
		return false
	}
	return hmac.Equal([]byte(sig), []byte(s.sig(id, version, exp)))
}

// csp lets a game do anything a page can with its own files, and reach only the hosts a parent allowed.
// The app sends the same one (CustomGameRuntime.kt).
func (s *Store) csp(ctx context.Context, id, version, base string) string {
	net := ""
	if v, err := s.Version(ctx, id, version); err == nil {
		if a, err := s.allowed(ctx); err == nil {
			_, hosts := v.Manifest.Granted(a[id])
			for _, h := range hosts {
				net += " https://" + h + " wss://" + h
			}
		}
	}
	from := base + " data: blob:" + net
	return "default-src " + from + "; script-src " + base + " blob: 'unsafe-inline' 'unsafe-eval' 'wasm-unsafe-eval'; style-src " + from + " 'unsafe-inline'; worker-src " + base +
		" blob:; connect-src " + from + "; frame-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'"
}

// Not every system knows these, and browsers refuse some files served without their type.
func init() {
	for ext, t := range map[string]string{".mjs": "text/javascript", ".wasm": "application/wasm", ".webp": "image/webp", ".avif": "image/avif", ".woff": "font/woff", ".woff2": "font/woff2",
		".ttf": "font/ttf", ".otf": "font/otf", ".mp3": "audio/mpeg", ".ogg": "audio/ogg", ".wav": "audio/wav", ".m4a": "audio/mp4", ".mp4": "video/mp4", ".webm": "video/webm", ".glb": "model/gltf-binary"} {
		_ = mime.AddExtensionType(ext, t)
	}
}

var headRe = regexp.MustCompile(`(?i)<head[^>]*>`)

// ServeReplay serves package files under ReplayPrefix with a CSP that names only that path.
// origin is the console's scheme://host as the browser sees it.
func (s *Store) ServeReplay(w http.ResponseWriter, r *http.Request, origin string) {
	rest := strings.TrimPrefix(r.URL.EscapedPath(), ReplayPrefix)
	parts := strings.SplitN(rest, "/", 4)
	if len(parts) < 3 {
		http.NotFound(w, r)
		return
	}
	id, err1 := url.PathUnescape(parts[0])
	version, err2 := url.PathUnescape(parts[1])
	if err1 != nil || err2 != nil || !s.verify(id, version, parts[2], time.Now()) {
		http.Error(w, "replay link expired or invalid", http.StatusForbidden)
		return
	}
	name := "index.html"
	if len(parts) == 4 && parts[3] != "" {
		n, err := url.PathUnescape(parts[3])
		if err != nil {
			http.NotFound(w, r)
			return
		}
		name = n
	}
	// Only this version's own files, under this link. The frame's origin is opaque, so 'self' would match nothing.
	base := origin + ReplayPrefix + strings.Join(parts[:3], "/") + "/"
	h := w.Header()
	h.Set("Content-Security-Policy", s.csp(r.Context(), id, version, base)+"; frame-ancestors "+origin)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "private, max-age=300")
	h.Set("Access-Control-Allow-Origin", "*") // the sandboxed frame's origin is "null"
	h.Set("Referrer-Policy", "no-referrer")
	if name == hostScript {
		h.Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write([]byte(replayBridge))
		return
	}
	clean, ok := cleanName(name)
	if !ok || clean == "" {
		http.NotFound(w, r)
		return
	}
	dir := s.unpackedDir(id, version)
	p := filepath.Join(dir, filepath.FromSlash(clean))
	if !strings.HasPrefix(p, dir+string(filepath.Separator)) {
		http.NotFound(w, r)
		return
	}
	b, err := os.ReadFile(p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ct := mime.TypeByExtension(path.Ext(clean))
	if ct == "" {
		ct = "application/octet-stream"
	}
	h.Set("Content-Type", ct)
	if clean == "index.html" {
		tag := []byte(`<script src="` + hostScript + `"></script>`)
		if loc := headRe.FindIndex(b); loc != nil {
			b = append(b[:loc[1]:loc[1]], append(tag, b[loc[1]:]...)...)
		} else {
			b = append(tag, b...)
		}
		h.Set("Content-Type", "text/html; charset=utf-8")
	}
	_, _ = w.Write(bytes.Clone(b))
}
