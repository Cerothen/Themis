package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// OIDCProvider performs the authorization code flow with PKCE.
type OIDCProvider struct {
	oauth       oauth2.Config
	verifier    *oidc.IDTokenVerifier
	groupsClaim string
}

// CallbackPath is where the IdP sends the user back.
const CallbackPath = "/api/v1/auth/oidc/callback"

// NewOIDC discovers the issuer and prepares the client.
func NewOIDC(ctx context.Context, issuer, clientID, clientSecret, publicURL string, scopes []string, groupsClaim string) (*OIDCProvider, error) {
	if publicURL == "" {
		return nil, errors.New("publicUrl is required for OIDC redirects")
	}
	p, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, fmt.Errorf("oidc discovery for %s: %w", issuer, err)
	}
	return &OIDCProvider{
		oauth: oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			Endpoint:     p.Endpoint(),
			RedirectURL:  strings.TrimRight(publicURL, "/") + CallbackPath,
			Scopes:       scopes,
		},
		verifier:    p.Verifier(&oidc.Config{ClientID: clientID}),
		groupsClaim: groupsClaim,
	}, nil
}

const (
	sessOIDCState    = "oidcState"
	sessOIDCVerifier = "oidcVerifier"
	sessOIDCNonce    = "oidcNonce"
	sessOIDCReturn   = "oidcReturn"
)

func randomString() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// StartOIDC stores state in the session and returns the IdP URL.
func (s *Service) StartOIDC(ctx context.Context, returnTo string) (string, error) {
	if s.OIDC == nil {
		return "", errors.New("OIDC is not enabled")
	}
	state, nonce, verifier := randomString(), randomString(), oauth2.GenerateVerifier()
	s.Sessions.Put(ctx, sessOIDCState, state)
	s.Sessions.Put(ctx, sessOIDCNonce, nonce)
	s.Sessions.Put(ctx, sessOIDCVerifier, verifier)
	if !strings.HasPrefix(returnTo, "/") || strings.HasPrefix(returnTo, "//") {
		returnTo = "/"
	}
	s.Sessions.Put(ctx, sessOIDCReturn, returnTo)
	return s.OIDC.oauth.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), nil
}

// FinishOIDC validates the callback, signs the guardian in and returns the
// local path to send the browser to.
func (s *Service) FinishOIDC(ctx context.Context, state, code string) (string, error) {
	if s.OIDC == nil {
		return "", errors.New("OIDC is not enabled")
	}
	want := s.Sessions.PopString(ctx, sessOIDCState)
	nonce := s.Sessions.PopString(ctx, sessOIDCNonce)
	verifier := s.Sessions.PopString(ctx, sessOIDCVerifier)
	returnTo := s.Sessions.PopString(ctx, sessOIDCReturn)
	if want == "" || state != want {
		return "", errors.New("login state mismatch; start again")
	}
	tok, err := s.OIDC.oauth.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return "", fmt.Errorf("token exchange: %w", err)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok {
		return "", errors.New("no id_token in response")
	}
	idt, err := s.OIDC.verifier.Verify(ctx, raw)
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
	str := func(k string) string { v, _ := claims[k].(string); return v }
	var groups []string
	switch g := claims[s.OIDC.groupsClaim].(type) {
	case []any:
		for _, v := range g {
			if sv, ok := v.(string); ok {
				groups = append(groups, sv)
			}
		}
	case string:
		groups = splitGroups(g)
	}
	name := str("name")
	if name == "" {
		name = str("preferred_username")
	}
	p, err := s.upsertExternal(ctx, "oidc", idt.Subject, name, str("email"), groups)
	if err != nil {
		return "", err
	}
	if err := s.StartSession(ctx, p.GuardianID); err != nil {
		return "", err
	}
	if returnTo == "" {
		returnTo = "/"
	}
	return returnTo, nil
}
