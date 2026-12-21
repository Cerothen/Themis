package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/Cerothen/themis/server/internal/config"
)

// OIDCProvider performs the authorization-code flow with PKCE against a
// discovered issuer. Every request to the issuer uses the outbound guard client.
type OIDCProvider struct {
	cfg        config.OIDC
	oauth      oauth2.Config
	verifier   *oidc.IDTokenVerifier
	client     *http.Client
	endSession string
	publicURL  string
}

// CallbackPath is where the identity provider sends the browser back.
const CallbackPath = "/api/v1/auth/oidc/callback"

// NewOIDC discovers the issuer. It is also the Settings > Server > OIDC Test
// button: an error says what is wrong with the settings.
func NewOIDC(ctx context.Context, c config.OIDC, publicURL string, client *http.Client) (*OIDCProvider, error) {
	if publicURL == "" {
		return nil, errors.New("publicUrl is required for OIDC redirects")
	}
	if c.Issuer == "" || c.ClientID == "" {
		return nil, errors.New("OIDC needs an issuer and a client id")
	}
	ctx = oidc.ClientContext(ctx, client)
	p, err := oidc.NewProvider(ctx, c.Issuer)
	if err != nil {
		return nil, fmt.Errorf("oidc discovery for %s: %w", c.Issuer, err)
	}
	var extra struct {
		EndSession string `json:"end_session_endpoint"`
	}
	_ = p.Claims(&extra)
	scopes := c.Scopes
	if len(scopes) == 0 {
		scopes = []string{oidc.ScopeOpenID, "profile", "email"}
	}
	return &OIDCProvider{
		cfg: c,
		oauth: oauth2.Config{
			ClientID: c.ClientID, ClientSecret: c.ClientSecret, Endpoint: p.Endpoint(),
			RedirectURL: strings.TrimRight(publicURL, "/") + CallbackPath, Scopes: scopes,
		},
		verifier:   p.Verifier(&oidc.Config{ClientID: c.ClientID}),
		client:     client,
		endSession: extra.EndSession,
		publicURL:  strings.TrimRight(publicURL, "/"),
	}, nil
}

// ButtonLabel is the sign-in button text.
func (o *OIDCProvider) ButtonLabel() string { return o.cfg.ButtonLabel }

const (
	sessOIDCState    = "oidcState"
	sessOIDCVerifier = "oidcVerifier"
	sessOIDCNonce    = "oidcNonce"
	sessOIDCReturn   = "oidcReturn"
	sessOIDCIDToken  = "oidcIdToken"
)

// StartOIDC stores the flow state in the session and returns the IdP URL.
func (s *Service) StartOIDC(ctx context.Context, returnTo string) (string, error) {
	if s.OIDC == nil {
		return "", errors.New("OIDC is not enabled")
	}
	state, nonce, verifier := randomString(), randomString(), oauth2.GenerateVerifier()
	s.Sessions.Put(ctx, sessOIDCState, state)
	s.Sessions.Put(ctx, sessOIDCNonce, nonce)
	s.Sessions.Put(ctx, sessOIDCVerifier, verifier)
	if !strings.HasPrefix(returnTo, "/") || strings.HasPrefix(returnTo, "//") || strings.HasPrefix(returnTo, "/\\") {
		returnTo = "/"
	}
	s.Sessions.Put(ctx, sessOIDCReturn, returnTo)
	return s.OIDC.oauth.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), nil
}

// FinishOIDC validates the callback, signs the user in and returns the local
// path to send the browser to.
func (s *Service) FinishOIDC(r *http.Request, state, code string) (string, error) {
	ctx := r.Context()
	o := s.OIDC
	if o == nil {
		return "", errors.New("OIDC is not enabled")
	}
	want := s.Sessions.PopString(ctx, sessOIDCState)
	nonce := s.Sessions.PopString(ctx, sessOIDCNonce)
	verifier := s.Sessions.PopString(ctx, sessOIDCVerifier)
	returnTo := s.Sessions.PopString(ctx, sessOIDCReturn)
	if want == "" || state != want {
		return "", errors.New("login state mismatch; start again")
	}
	cctx := oidc.ClientContext(ctx, o.client)
	tok, err := o.oauth.Exchange(cctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return "", fmt.Errorf("token exchange: %w", err)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok {
		return "", errors.New("no id_token in response")
	}
	idt, err := o.verifier.Verify(cctx, raw)
	if err != nil {
		return "", fmt.Errorf("verify id_token: %w", err)
	}
	if idt.Nonce != nonce {
		return "", errors.New("nonce mismatch")
	}
	var claims map[string]any
	if err := idt.Claims(&claims); err != nil {
		return "", err
	}
	id := identityFromClaims(o.cfg, idt.Issuer, idt.Subject, claims)
	if !emailAllowed(id.Email, o.cfg.AllowedEmailDomains) {
		return "", ErrDomain
	}
	p, err := s.SignInExternal(ctx, id, o.cfg.AutoCreateUsers, o.cfg.LinkByEmail)
	if err != nil {
		return "", err
	}
	if err := s.StartSession(r, p.UserID, "oidc"); err != nil {
		return "", err
	}
	s.Sessions.Put(ctx, sessOIDCIDToken, raw)
	if returnTo == "" {
		returnTo = "/"
	}
	return returnTo, nil
}

func identityFromClaims(c config.OIDC, issuer, subject string, claims map[string]any) ExternalIdentity {
	str := func(k string) string { v, _ := claims[k].(string); return v }
	id := ExternalIdentity{Provider: "oidc", Issuer: issuer, Subject: subject,
		Name: firstNonEmpty(str("name"), str(c.UsernameClaim)), Username: str(c.UsernameClaim), Email: str(c.EmailClaim)}
	switch v := claims["email_verified"].(type) {
	case bool:
		id.EmailVerified = v
	case string:
		id.EmailVerified = v == "true"
	}
	switch g := claims[c.GroupsClaim].(type) {
	case []any:
		for _, v := range g {
			if sv, ok := v.(string); ok {
				id.Groups = append(id.Groups, sv)
			}
		}
	case string:
		id.Groups = splitGroups(g)
	}
	return id
}

// LogoutOIDC ends the local session and, when endSessionLogout is on and the
// IdP offers it, returns the IdP's end-session URL to send the browser to.
func (s *Service) LogoutOIDC(ctx context.Context) (string, error) {
	hint := s.Sessions.GetString(ctx, sessOIDCIDToken)
	if err := s.Logout(ctx); err != nil {
		return "", err
	}
	o := s.OIDC
	if o == nil || !o.cfg.EndSessionLogout || o.endSession == "" || hint == "" {
		return "", nil
	}
	u, err := url.Parse(o.endSession)
	if err != nil {
		return "", nil
	}
	q := u.Query()
	q.Set("id_token_hint", hint)
	q.Set("client_id", o.cfg.ClientID)
	q.Set("post_logout_redirect_uri", o.publicURL+"/")
	u.RawQuery = q.Encode()
	return u.String(), nil
}
