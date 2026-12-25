package guard

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestBlocked(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "10.1.2.3", "192.168.0.1", "172.16.5.5", "169.254.169.254", "::1", "fd00::1", "fe80::1", "0.0.0.0", "100.64.1.1", "0.1.2.3", "64:ff9b::7f00:1", "2002:7f00:1::", "255.255.255.255", "::ffff:127.0.0.1"} {
		if !Blocked(netip.MustParseAddr(s)) {
			t.Errorf("%s must be blocked", s)
		}
	}
	for _, s := range []string{"8.8.8.8", "1.1.1.1", "2606:4700::1111"} {
		if Blocked(netip.MustParseAddr(s)) {
			t.Errorf("%s must be allowed", s)
		}
	}
}

func TestClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "file:///etc/passwd", http.StatusFound)
			return
		}
		w.Write([]byte(strings.Repeat("x", 100)))
	}))
	defer srv.Close()
	ctx := context.Background()
	if _, err := Get(ctx, NewClient(Options{}), srv.URL, 1000); !errors.Is(err, ErrBlocked) {
		t.Errorf("loopback must be refused: %v", err)
	}
	open := NewClient(Options{AllowPrivate: true})
	if b, err := Get(ctx, open, srv.URL, 1000); err != nil || len(b) != 100 {
		t.Errorf("allowed private fetch: %v", err)
	}
	if _, err := Get(ctx, open, srv.URL, 10); !errors.Is(err, ErrTooLarge) {
		t.Errorf("size cap: %v", err)
	}
	if _, err := Get(ctx, open, srv.URL+"/redirect", 1000); err == nil || !strings.Contains(err.Error(), "scheme") {
		t.Errorf("redirect to file: must be refused: %v", err)
	}
	if _, err := Get(ctx, open, "ftp://example.com/x", 10); err == nil {
		t.Error("ftp must be refused")
	}
}

// Libraries that open their own connections are held to the same rule.
func TestDefault(t *testing.T) {
	tr := http.DefaultTransport.(*http.Transport)
	old := tr.DialContext
	defer func() { tr.DialContext = old }()
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	for _, v := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy"} {
		t.Setenv(v, "")
	}
	Default()
	if res, err := http.Get(srv.URL); !errors.Is(err, ErrBlocked) {
		t.Errorf("loopback must be refused: %v %v", res, err)
	}
}
