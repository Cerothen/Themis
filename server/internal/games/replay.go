package games

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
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
	base := origin + ReplayPrefix
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; script-src "+base+"; style-src "+base+" 'unsafe-inline'; img-src "+base+" data:; media-src "+base+
		"; font-src "+base+"; connect-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors "+origin)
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

// replayBridge gives a replayed game the MDMBridge it expects, forwarding to the console with postMessage,
// and starts the game when the console sends its config.
const replayBridge = `(function () {
  'use strict';
  function post(m) { m.source = 'themis-game'; parent.postMessage(m, '*'); }
  window.MDMBridge = {
    onReady: function () { post({ type: 'ready' }); },
    speak: function (text) {
      text = String(text);
      try { speechSynthesis.cancel(); speechSynthesis.speak(new SpeechSynthesisUtterance(text)); } catch (e) {}
      post({ type: 'speak', text: text });
    },
    submitAnswer: function (passed, replayStateJson) { post({ type: 'submit', passed: !!passed, replayStateJson: String(replayStateJson || '') }); },
    requestSkip: function () { post({ type: 'skip' }); }
  };
  var started = false;
  window.addEventListener('message', function (e) {
    if (e.source !== parent || !e.data || e.data.type !== 'themis-init' || started) return;
    started = true;
    var tries = 0;
    (function go() {
      if (window.MDM && typeof window.MDM.init === 'function') {
        try { window.MDM.init(e.data.config); } catch (err) { post({ type: 'error', message: String(err) }); }
      } else if (++tries < 100) setTimeout(go, 50);
      else post({ type: 'error', message: 'The game never defined window.MDM.init' });
    })();
  });
  window.addEventListener('error', function (e) { post({ type: 'error', message: String(e.message) }); });
  post({ type: 'loaded' });
})();
`
