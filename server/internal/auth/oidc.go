package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/Cerothen/themis/server/internal/config"
)

// OIDCProvider performs the authorization-code flow with PKCE against a
// discovered issuer.
type OIDCProvider struct {
	cfg        config.OIDC
	oauth      oauth2.Config
	provider   *oidc.Provider
	verifier   *oidc.IDTokenVerifier
	client     *http.Client
	endSession string
}

// CallbackPath is where the identity provider sends the browser back.
const CallbackPath = "/api/v1/auth/oidc/callback"

// NewOIDC discovers the issuer. An error says what is wrong with the settings,
// in words meant for the administrator.
func NewOIDC(ctx context.Context, c config.OIDC, client *http.Client) (*OIDCProvider, error) {
	switch {
	case c.SecretProblem != "":
		return nil, errors.New(c.SecretProblem)
	case strings.TrimSpace(c.Issuer) == "":
		return nil, errors.New("the issuer address is missing")
	case strings.TrimSpace(c.ClientID) == "":
		return nil, errors.New("the client ID is missing")
	}
	// People paste the discovery address or leave a slash off; both are easy to put right.
	issuer := strings.TrimSuffix(strings.TrimSpace(c.Issuer), "/.well-known/openid-configuration")
	other := strings.TrimSuffix(issuer, "/")
	if other == issuer {
		other += "/"
	}
	// The key set keeps this context, so it must outlive the request that asked.
	ctx = oidc.ClientContext(context.WithoutCancel(ctx), client)
	p, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		var err2 error
		if p, err2 = oidc.NewProvider(ctx, other); err2 != nil {
			return nil, fmt.Errorf("the identity provider at %s did not answer as expected: %w", issuer, err)
		}
	}
	var extra struct {
		EndSession string   `json:"end_session_endpoint"`
		Scopes     []string `json:"scopes_supported"`
	}
	_ = p.Claims(&extra)
	scopes := slices.DeleteFunc(slices.Clone(c.Scopes), func(s string) bool {
		// Some providers refuse the whole sign-in over a scope they don't know.
		return s != oidc.ScopeOpenID && len(extra.Scopes) > 0 && !slices.Contains(extra.Scopes, s)
	})
	if !slices.Contains(scopes, oidc.ScopeOpenID) {
		scopes = append([]string{oidc.ScopeOpenID}, scopes...)
	}
	return &OIDCProvider{
		cfg:        c,
		oauth:      oauth2.Config{ClientID: strings.TrimSpace(c.ClientID), ClientSecret: c.ClientSecret, Endpoint: p.Endpoint(), Scopes: scopes},
		provider:   p,
		verifier:   p.Verifier(&oidc.Config{ClientID: strings.TrimSpace(c.ClientID)}),
		client:     client,
		endSession: extra.EndSession,
	}, nil
}

// Origin is scheme://host of the web app: publicURL, or the address the browser used.
func Origin(publicURL string, r *http.Request) string {
	if u, err := url.Parse(publicURL); err == nil && u.Scheme != "" && u.Host != "" {
		return u.Scheme + "://" + u.Host
	}
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// Errors of a sign-in at the identity provider.
var (
	ErrRefused  = errors.New("the identity provider refused")
	ErrNotFresh = errors.New("the identity provider didn't say that the person signed in just now")
)

const (
	sessOIDCState    = "oidcState"
	sessOIDCVerifier = "oidcVerifier"
	sessOIDCNonce    = "oidcNonce"
	sessOIDCReturn   = "oidcReturn"
	sessOIDCRedirect = "oidcRedirect"
	sessOIDCIDToken  = "oidcIdToken"
	// Set while somebody who is signed in proves it again: who, and when they set out.
	sessOIDCConfirm   = "oidcConfirm"
	sessOIDCConfirmAt = "oidcConfirmAt"
)

// clockSkew is how far the identity provider's clock may be off.
const clockSkew = time.Minute

// StartOIDC stores the flow state in the session and returns the IdP URL. With confirm the person
// p, who is signed in, has to prove it again there: a sign-in the provider remembers won't do.
func (s *Service) StartOIDC(r *http.Request, returnTo string, confirm *Principal) (string, error) {
	ctx := r.Context()
	o, err := s.Provider(ctx)
	if err != nil {
		return "", err
	}
	state, nonce, verifier := randomString(), randomString(), oauth2.GenerateVerifier()
	s.brief(ctx)
	s.Sessions.Put(ctx, sessOIDCState, state)
	s.Sessions.Put(ctx, sessOIDCNonce, nonce)
	s.Sessions.Put(ctx, sessOIDCVerifier, verifier)
	if !strings.HasPrefix(returnTo, "/") || strings.HasPrefix(returnTo, "//") || strings.HasPrefix(returnTo, "/\\") {
		returnTo = "/"
	}
	s.Sessions.Put(ctx, sessOIDCReturn, returnTo)
	oc := o.oauth
	oc.RedirectURL = Origin(s.Cfg.PublicURL, r) + CallbackPath
	s.Sessions.Put(ctx, sessOIDCRedirect, oc.RedirectURL)
	s.Sessions.Remove(ctx, sessOIDCConfirm)
	opts := []oauth2.AuthCodeOption{oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)}
	if confirm != nil {
		s.Sessions.Put(ctx, sessOIDCConfirm, confirm.UserID)
		s.Sessions.Put(ctx, sessOIDCConfirmAt, int(s.Now().Unix()))
		opts = append(opts, oauth2.SetAuthURLParam("prompt", "login"), oauth2.SetAuthURLParam("max_age", "0"))
	}
	return oc.AuthCodeURL(state, opts...), nil
}

// FinishOIDC validates the callback, signs the user in and returns the local
// path to send the browser to. refused is the provider's own error, if it sent one. When the
// person only had to prove who they are, the path says how that went ("confirm").
func (s *Service) FinishOIDC(r *http.Request, state, code, refused string) (string, error) {
	ctx := r.Context()
	confirm, back := s.Sessions.PopString(ctx, sessOIDCConfirm), s.Sessions.GetString(ctx, sessOIDCReturn)
	to, err := "", ErrRefused
	if refused == "" {
		to, err = s.finishOIDC(r, state, code, confirm)
	}
	if confirm == "" {
		return to, err
	}
	result := "done"
	switch {
	case errors.Is(err, ErrNotFresh):
		result = "not_fresh"
	case err != nil:
		result = "failed"
	}
	if err != nil {
		slog.Warn("a person could not be confirmed by single sign-on", "error", err, "refused", refused)
	}
	u, err := url.Parse(back)
	if err != nil {
		return "/", nil
	}
	q := u.Query()
	q.Set("confirm", result)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func (s *Service) finishOIDC(r *http.Request, state, code, confirm string) (string, error) {
	ctx := r.Context()
	o, err := s.Provider(ctx)
	if err != nil {
		return "", err
	}
	want := s.Sessions.PopString(ctx, sessOIDCState)
	nonce := s.Sessions.PopString(ctx, sessOIDCNonce)
	verifier := s.Sessions.PopString(ctx, sessOIDCVerifier)
	returnTo := s.Sessions.PopString(ctx, sessOIDCReturn)
	if want == "" || state != want {
		return "", errors.New("login state mismatch; start again")
	}
	oc := o.oauth
	oc.RedirectURL = s.Sessions.PopString(ctx, sessOIDCRedirect)
	cctx := oidc.ClientContext(ctx, o.client)
	tok, err := oc.Exchange(cctx, code, oauth2.VerifierOption(verifier))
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
	if confirm != "" {
		return "", s.confirmOIDC(ctx, idt, confirm)
	}
	var claims map[string]any
	if err := idt.Claims(&claims); err != nil {
		return "", err
	}
	// Many providers keep email and groups out of the ID token and answer them here.
	if ui, err := o.provider.UserInfo(cctx, oauth2.StaticTokenSource(tok)); err == nil && ui.Subject == idt.Subject {
		var more map[string]any
		if ui.Claims(&more) == nil {
			for k, v := range more {
				if _, ok := claims[k]; !ok {
					claims[k] = v
				}
			}
		}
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

// confirmOIDC notes that the person who is signed in has just signed in at the provider as well.
func (s *Service) confirmOIDC(ctx context.Context, idt *oidc.IDToken, userID string) error {
	started := s.Sessions.PopInt(ctx, sessOIDCConfirmAt)
	var is int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM user_identity WHERE user_id = ? AND provider = 'oidc' AND issuer = ? AND subject = ?`,
		userID, idt.Issuer, idt.Subject).Scan(&is); err != nil {
		return err
	}
	if is == 0 || s.Sessions.GetString(ctx, sessUser) != userID {
		return errors.New("somebody else signed in at the identity provider")
	}
	var c struct {
		AuthTime int64 `json:"auth_time"`
	}
	if err := idt.Claims(&c); err != nil {
		return err
	}
	if started == 0 || c.AuthTime < int64(started)-int64(clockSkew.Seconds()) {
		return ErrNotFresh
	}
	s.Sessions.Put(ctx, sessConfirmed, s.Now().Add(confirmFor).Unix())
	return nil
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
func (s *Service) LogoutOIDC(r *http.Request) (string, error) {
	ctx := r.Context()
	hint := s.Sessions.GetString(ctx, sessOIDCIDToken)
	if err := s.Logout(ctx); err != nil {
		return "", err
	}
	if hint == "" || !s.SignInSettings().OIDC.EndSessionLogout {
		return "", nil
	}
	o, err := s.Provider(ctx)
	if err != nil || o.endSession == "" {
		return "", nil
	}
	u, err := url.Parse(o.endSession)
	if err != nil {
		return "", nil
	}
	q := u.Query()
	q.Set("id_token_hint", hint)
	q.Set("client_id", o.cfg.ClientID)
	q.Set("post_logout_redirect_uri", Origin(s.Cfg.PublicURL, r)+"/")
	u.RawQuery = q.Encode()
	return u.String(), nil
}
