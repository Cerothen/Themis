package app

import (
	"net/http"
	"testing"

	"github.com/Cerothen/themis/server/internal/config"
	"github.com/Cerothen/themis/server/internal/webui"
)

// An open page compares this header with its own version, also before the sign-in.
func TestWebBuildHeader(t *testing.T) {
	_, c := openWith(t, func(*config.Config) {})
	for path, want := range map[string]string{"/api/v1/branding": webui.Build(), "/api/v1/me": webui.Build(), "/healthz": ""} {
		res, err := c.http.Get(c.base + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if got := res.Header.Get("X-Web-Build"); got != want {
			t.Errorf("%s: %q, want %q", path, got, want)
		}
		if _, sent := res.Header[http.CanonicalHeaderKey("X-Web-Build")]; sent && want == "" {
			t.Errorf("%s: an empty header", path)
		}
	}
}
