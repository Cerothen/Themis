package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/Cerothen/themis/server/internal/config"
)

// SignIn is how people sign in besides built-in accounts. It comes from the
// server's configuration or, where that says nothing, from the web app.
type SignIn struct {
	OIDC    config.OIDC
	Forward config.ForwardAuth
}

type signInState struct {
	SignIn
	forwardProxies []netip.Prefix
}

// oidcRetry is how long a failed discovery is remembered, so a provider that
// is down isn't asked again by every click.
const oidcRetry = 10 * time.Second

// ErrOIDCOff means single sign-on isn't set up.
var ErrOIDCOff = errors.New("single sign-on is turned off")

// ParseProxies reads addresses and networks such as 10.0.0.5 or 10.0.0.0/8.
func ParseProxies(list []string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, c := range list {
		c = strings.TrimSpace(c)
		if !strings.Contains(c, "/") {
			a, err := netip.ParseAddr(c)
			if err != nil {
				return nil, fmt.Errorf("%q is not an IP address or network", c)
			}
			out = append(out, netip.PrefixFrom(a, a.BitLen()))
			continue
		}
		p, err := netip.ParsePrefix(c)
		if err != nil {
			return nil, fmt.Errorf("%q is not an IP address or network", c)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

// Configure puts new sign-in settings in place, without a restart.
func (s *Service) Configure(c SignIn) error {
	px, err := ParseProxies(c.Forward.TrustedProxies)
	if err != nil {
		return err
	}
	s.signIn.Store(&signInState{SignIn: c, forwardProxies: px})
	s.fwdCache.Clear()
	s.oidcMu.Lock()
	defer s.oidcMu.Unlock()
	s.oidc, s.oidcErr = nil, nil
	return nil
}

// SignInSettings are the settings in use.
func (s *Service) SignInSettings() SignIn { return s.signIn.Load().SignIn }

// Provider is the identity provider, looked up when first needed: one that is
// down or wrongly set up must not keep the server from starting.
func (s *Service) Provider(ctx context.Context) (*OIDCProvider, error) {
	s.oidcMu.Lock()
	defer s.oidcMu.Unlock()
	c := s.SignInSettings().OIDC
	if !c.Enabled {
		return nil, ErrOIDCOff
	}
	if s.oidc != nil {
		return s.oidc, nil
	}
	if s.oidcErr != nil && s.Now().Before(s.oidcAgain) {
		return nil, s.oidcErr
	}
	s.oidc, s.oidcErr = NewOIDC(ctx, c, s.oidcClient())
	s.oidcAgain = s.Now().Add(oidcRetry)
	return s.oidc, s.oidcErr
}

// TestOIDC looks the provider up without using the settings.
func (s *Service) TestOIDC(ctx context.Context, c config.OIDC) error {
	_, err := NewOIDC(ctx, c, s.oidcClient())
	return err
}

func (s *Service) oidcClient() *http.Client {
	if s.Client != nil {
		return s.Client
	}
	return http.DefaultClient
}

// fromForwardProxy reports whether the direct peer may set the sign-in headers.
func (s *Service) fromForwardProxy(r *http.Request) bool {
	a := remoteAddr(r)
	for _, p := range s.signIn.Load().forwardProxies {
		if p.Contains(a) {
			return true
		}
	}
	return s.trusted(a)
}
