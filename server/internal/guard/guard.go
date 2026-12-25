// Package guard is the one HTTP client for every request the server starts
// itself (domain lists, notification webhooks, map tiles, Nominatim, OIDC
// discovery): http and https only, no private or loopback addresses unless
// allowed, redirects re-checked, and size and time caps.
package guard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"syscall"
	"time"
)

// ErrBlocked is returned for a refused destination.
var ErrBlocked = errors.New("destination not allowed")

// Options tune a client.
type Options struct {
	AllowPrivate bool          // security.allowPrivateFetch
	NoLocal      bool          // with AllowPrivate: still not this machine itself, nor link-local addresses
	Timeout      time.Duration // whole request; 0 = 30 s
	MaxRedirects int           // 0 = 5
}

// Blocked reports whether ip is loopback, private, link-local, multicast or unspecified.
func Blocked(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast() ||
		slices.ContainsFunc(reserved, func(p netip.Prefix) bool { return p.Contains(ip) })
}

// reserved are networks that never hold a public server, or lead to private addresses in disguise.
var reserved = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), // benchmarks
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), // IPv4 addresses behind a translator (NAT64)
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2002::/16"), // and in 6to4
}

// CheckHost resolves a host name and refuses it when any address is blocked.
// It is for libraries that open their own connections; NewClient is stricter,
// because it checks the address it really connects to.
func CheckHost(ctx context.Context, host string) error {
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return err
	}
	for _, a := range addrs {
		if Blocked(a) {
			return fmt.Errorf("%w: %s is a private address", ErrBlocked, a.Unmap())
		}
	}
	return nil
}

func noLocal(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrBlocked, address)
	}
	if ip := ap.Addr().Unmap(); ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsMulticast() {
		return fmt.Errorf("%w: %s is this machine or its own link", ErrBlocked, ip)
	}
	return nil
}

func publicOnly(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrBlocked, address)
	}
	if Blocked(ap.Addr()) {
		return fmt.Errorf("%w: %s is a private address", ErrBlocked, ap.Addr())
	}
	return nil
}

// NewClient returns a guarded client.
func NewClient(o Options) *http.Client {
	if o.Timeout == 0 {
		o.Timeout = 30 * time.Second
	}
	if o.MaxRedirects == 0 {
		o.MaxRedirects = 5
	}
	d := &net.Dialer{Timeout: 10 * time.Second}
	if !o.AllowPrivate {
		// Checked on the resolved address at connect time, so DNS rebinding cannot slip past.
		d.Control = publicOnly
	} else if o.NoLocal {
		d.Control = noLocal
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	tr.DialContext = d.DialContext
	return &http.Client{
		Transport: schemeCheck{tr},
		Timeout:   o.Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= o.MaxRedirects {
				return fmt.Errorf("%w: too many redirects", ErrBlocked)
			}
			return checkScheme(req)
		},
	}
}

// Default puts the check of NewClient on http.DefaultTransport, which libraries use for their own
// connections (the notification services do), so that a redirect or a changed DNS answer can't
// lead them into the home network. A proxy for outgoing requests is left to decide by itself.
func Default() {
	tr := http.DefaultTransport.(*http.Transport)
	for _, v := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy"} {
		if os.Getenv(v) != "" {
			return
		}
	}
	d := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second, Control: publicOnly}
	tr.DialContext = d.DialContext
}

type schemeCheck struct{ next http.RoundTripper }

func (s schemeCheck) RoundTrip(r *http.Request) (*http.Response, error) {
	if err := checkScheme(r); err != nil {
		return nil, err
	}
	return s.next.RoundTrip(r)
}

func checkScheme(r *http.Request) error {
	if r.URL.Scheme != "http" && r.URL.Scheme != "https" {
		return fmt.Errorf("%w: scheme %q", ErrBlocked, r.URL.Scheme)
	}
	return nil
}

// ErrTooLarge means a body passed the size cap.
var ErrTooLarge = errors.New("response too large")

// ReadAll reads at most max bytes of r and fails if there is more.
func ReadAll(r io.Reader, max int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, ErrTooLarge
	}
	return b, nil
}

// Get fetches url with the client and returns at most max bytes of the body.
func Get(ctx context.Context, c *http.Client, url string, max int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "self-hosted-parental-controls")
	res, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, res.Status)
	}
	return ReadAll(res.Body, max)
}
