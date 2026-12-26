package v1

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/config"
	"github.com/Cerothen/themis/server/internal/entity"
)

// OIDCSettings connect an identity provider.
type OIDCSettings struct {
	Enabled             bool     `json:"enabled"`
	Issuer              string   `json:"issuer" maxLength:"500"`
	ClientID            string   `json:"clientId" maxLength:"200"`
	ClientSecret        *string  `json:"clientSecret,omitempty" maxLength:"500" doc:"Never sent back; leave out to keep the stored one"`
	HasSecret           bool     `json:"hasSecret,omitempty" readOnly:"true"`
	Scopes              []string `json:"scopes" maxItems:"30"`
	GroupsClaim         string   `json:"groupsClaim" maxLength:"100"`
	UsernameClaim       string   `json:"usernameClaim" maxLength:"100"`
	EmailClaim          string   `json:"emailClaim" maxLength:"100"`
	ButtonLabel         string   `json:"buttonLabel" maxLength:"80"`
	AutoCreateUsers     bool     `json:"autoCreateUsers"`
	LinkByEmail         bool     `json:"linkByEmail"`
	AllowedEmailDomains []string `json:"allowedEmailDomains" maxItems:"50"`
	EndSessionLogout    bool     `json:"endSessionLogout"`
}

// ForwardAuthSettings trust sign-in headers from a reverse proxy.
type ForwardAuthSettings struct {
	Enabled        bool     `json:"enabled"`
	UserHeader     string   `json:"userHeader" maxLength:"100"`
	EmailHeader    string   `json:"emailHeader" maxLength:"100"`
	GroupsHeader   string   `json:"groupsHeader" maxLength:"100"`
	NameHeader     string   `json:"nameHeader" maxLength:"100"`
	TrustedProxies []string `json:"trustedProxies" maxItems:"50" doc:"Addresses or networks that may set these headers, besides the configuration file's trustedProxies"`
}

// SignInSettings is the sign-in page of the settings.
type SignInSettings struct {
	OIDC          OIDCSettings        `json:"oidc"`
	OIDCLocked    bool                `json:"oidcLocked" doc:"Set in the configuration file, environment or flags: shown, not editable"`
	OIDCProblem   string              `json:"oidcProblem,omitempty" doc:"Why single sign-on doesn't work now"`
	RedirectURL   string              `json:"redirectUrl" doc:"The address to register at the identity provider"`
	ForwardAuth   ForwardAuthSettings `json:"forwardAuth"`
	ForwardLocked bool                `json:"forwardLocked"`
	ServerProxies []string            `json:"serverProxies" doc:"trustedProxies from the configuration file"`
}

const (
	oidcKey    = "signin.oidc"
	forwardKey = "signin.forward"
)

// storedOIDC is what the database holds: the secret only sealed.
type storedOIDC struct {
	OIDCSettings
	Sealed []byte `json:"sealed,omitempty"`
}

func (o OIDCSettings) config(secret string) config.OIDC {
	return config.OIDC{Enabled: o.Enabled, Issuer: strings.TrimSpace(o.Issuer), ClientID: strings.TrimSpace(o.ClientID), ClientSecret: secret, Scopes: o.Scopes,
		GroupsClaim: o.GroupsClaim, UsernameClaim: o.UsernameClaim, EmailClaim: o.EmailClaim, ButtonLabel: o.ButtonLabel,
		AutoCreateUsers: o.AutoCreateUsers, LinkByEmail: o.LinkByEmail, AllowedEmailDomains: o.AllowedEmailDomains, EndSessionLogout: o.EndSessionLogout}
}

// LoadSignIn puts the settings made in the web app in place, where the
// configuration file leaves them open.
func (d *Deps) LoadSignIn(ctx context.Context) error {
	c := auth.SignIn{OIDC: d.Cfg.Auth.OIDC, Forward: d.Cfg.Auth.ForwardAuth}
	if !d.Cfg.Locked.OIDC {
		var s storedOIDC
		ok, err := GetSetting(ctx, d.DB, oidcKey, &s)
		if err != nil {
			return err
		}
		if ok {
			secret := ""
			problem := ""
			if len(s.Sealed) > 0 {
				b, err := d.Sealer.Open(s.Sealed)
				if err != nil {
					problem = "the stored client secret can't be read; enter it again"
				}
				secret = string(b)
			}
			c.OIDC = s.config(secret)
			c.OIDC.SecretProblem = problem
		}
	}
	if !d.Cfg.Locked.ForwardAuth {
		var s ForwardAuthSettings
		ok, err := GetSetting(ctx, d.DB, forwardKey, &s)
		if err != nil {
			return err
		}
		if ok {
			c.Forward = config.ForwardAuth{Enabled: s.Enabled, UserHeader: s.UserHeader, EmailHeader: s.EmailHeader, GroupsHeader: s.GroupsHeader, NameHeader: s.NameHeader, TrustedProxies: s.TrustedProxies}
		}
	}
	// Only one of the two is ever on. A server from before that rule, or a file that sets one, may
	// say otherwise: the file wins, else single sign-on, which trusts nobody's headers.
	if c.OIDC.Enabled && c.Forward.Enabled {
		off := forwardKey
		if d.Cfg.Locked.ForwardAuth && !d.Cfg.Locked.OIDC {
			off = oidcKey
			c.OIDC.Enabled = false
		} else {
			c.Forward.Enabled = false
		}
		slog.Warn("single sign-on and forward auth can't both be on; one was turned off", "off", off)
		if err := turnOff(ctx, d.DB, off); err != nil {
			return err
		}
	}
	return d.Auth.Configure(c)
}

func turnOff(ctx context.Context, q entity.Querier, key string) error {
	_, err := q.ExecContext(ctx, `UPDATE setting SET value_json = json_set(value_json, '$.enabled', json('false')) WHERE key = ?`, key)
	return err
}

// putSignIn stores one way to sign in; turning it on turns the other one off.
func (d *Deps) putSignIn(ctx context.Context, key, other, user string, v any, on bool) error {
	tx, err := d.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := PutSetting(ctx, tx, key, user, v, d.Now()); err != nil {
		return err
	}
	if on {
		if err := turnOff(ctx, tx, other); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func some(l []string) []string {
	out := []string{}
	for _, v := range l {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func (d *Deps) signInSettings(ctx context.Context) SignInSettings {
	s := d.Auth.SignInSettings()
	o, f := s.OIDC, s.Forward
	out := SignInSettings{
		OIDC: OIDCSettings{Enabled: o.Enabled, Issuer: o.Issuer, ClientID: o.ClientID, HasSecret: o.ClientSecret != "", Scopes: some(o.Scopes),
			GroupsClaim: o.GroupsClaim, UsernameClaim: o.UsernameClaim, EmailClaim: o.EmailClaim, ButtonLabel: o.ButtonLabel,
			AutoCreateUsers: o.AutoCreateUsers, LinkByEmail: o.LinkByEmail, AllowedEmailDomains: some(o.AllowedEmailDomains), EndSessionLogout: o.EndSessionLogout},
		OIDCLocked:    d.Cfg.Locked.OIDC,
		RedirectURL:   auth.Origin(d.Cfg.PublicURL, requestFrom(ctx)) + auth.CallbackPath,
		ForwardAuth:   ForwardAuthSettings{Enabled: f.Enabled, UserHeader: f.UserHeader, EmailHeader: f.EmailHeader, GroupsHeader: f.GroupsHeader, NameHeader: f.NameHeader, TrustedProxies: some(f.TrustedProxies)},
		ForwardLocked: d.Cfg.Locked.ForwardAuth,
		ServerProxies: some(d.Cfg.TrustedProxies),
	}
	if o.Enabled {
		if _, err := d.Auth.Provider(ctx); err != nil {
			out.OIDCProblem = err.Error()
		}
	}
	return out
}

func adminOnly(ctx context.Context) (*auth.Principal, error) {
	p, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	if !p.Admin() {
		return nil, huma.Error403Forbidden("only administrators can do this")
	}
	return p, nil
}

func registerSignIn(api huma.API, d *Deps) {
	tags := []string{"Settings"}
	type out struct{ Body SignInSettings }
	huma.Register(api, huma.Operation{OperationID: "get-sign-in-settings", Method: http.MethodGet, Path: Prefix + "/settings/sign-in", Tags: tags, Summary: "Single sign-on and forward auth (administrators)"},
		func(ctx context.Context, _ *struct{}) (*out, error) {
			if _, err := adminOnly(ctx); err != nil {
				return nil, err
			}
			return &out{d.signInSettings(ctx)}, nil
		})

	// secret is the one just typed, or the stored one.
	secret := func(s OIDCSettings) string {
		if s.ClientSecret != nil {
			return strings.TrimSpace(*s.ClientSecret)
		}
		return d.Auth.SignInSettings().OIDC.ClientSecret
	}
	huma.Register(api, huma.Operation{OperationID: "update-oidc-settings", Method: http.MethodPut, Path: Prefix + "/settings/sign-in/oidc", Tags: tags, Summary: "Set up single sign-on; turning it on turns forward auth off (administrators; refused when the configuration file sets it)"},
		func(ctx context.Context, in *struct{ Body OIDCSettings }) (*out, error) {
			p, err := adminOnly(ctx)
			if err != nil {
				return nil, err
			}
			if d.Cfg.Locked.OIDC {
				return nil, huma.Error409Conflict("set_in_file")
			}
			b := in.Body
			if b.Enabled && strings.TrimSpace(b.Issuer) == "" {
				return nil, fieldError("issuer", "required")
			}
			if b.Enabled && strings.TrimSpace(b.ClientID) == "" {
				return nil, fieldError("clientId", "required")
			}
			def := config.Defaults().Auth.OIDC
			for f, v := range map[*string]string{&b.GroupsClaim: def.GroupsClaim, &b.UsernameClaim: def.UsernameClaim, &b.EmailClaim: def.EmailClaim, &b.ButtonLabel: def.ButtonLabel} {
				if strings.TrimSpace(*f) == "" {
					*f = v
				}
			}
			b.Scopes, b.AllowedEmailDomains = some(b.Scopes), some(b.AllowedEmailDomains)
			st := storedOIDC{OIDCSettings: b}
			if s := secret(b); s != "" {
				st.Sealed = d.Sealer.Seal([]byte(s))
			}
			st.ClientSecret, st.HasSecret = nil, false
			if b.Enabled && d.Cfg.Locked.ForwardAuth && d.Auth.SignInSettings().Forward.Enabled {
				return nil, huma.Error409Conflict("other_in_file")
			}
			if err := d.putSignIn(ctx, oidcKey, forwardKey, p.UserID, st, b.Enabled); err != nil {
				return nil, crud.Err(err)
			}
			if err := d.LoadSignIn(ctx); err != nil {
				return nil, err
			}
			d.Audit(ctx, "settings.oidc", "settings/sign-in", st.OIDCSettings)
			return &out{d.signInSettings(ctx)}, nil
		})
	type testOut struct {
		Body struct {
			OK      bool   `json:"ok"`
			Problem string `json:"problem,omitempty"`
		}
	}
	huma.Register(api, huma.Operation{OperationID: "test-oidc-settings", Method: http.MethodPost, Path: Prefix + "/settings/sign-in/oidc/test", Tags: tags, Summary: "Check that the identity provider answers (administrators)"},
		func(ctx context.Context, in *struct{ Body OIDCSettings }) (*testOut, error) {
			if _, err := adminOnly(ctx); err != nil {
				return nil, err
			}
			o := &testOut{}
			c := in.Body.config(secret(in.Body))
			if d.Cfg.Locked.OIDC {
				c = d.Auth.SignInSettings().OIDC
			}
			err := d.Auth.TestOIDC(ctx, c)
			if o.Body.OK = err == nil; err != nil {
				o.Body.Problem = err.Error()
			}
			return o, nil
		})
	huma.Register(api, huma.Operation{OperationID: "update-forward-auth-settings", Method: http.MethodPut, Path: Prefix + "/settings/sign-in/forward-auth", Tags: tags, Summary: "Set up sign-in by the reverse proxy; turning it on turns single sign-on off (administrators; refused when the configuration file sets it)"},
		func(ctx context.Context, in *struct{ Body ForwardAuthSettings }) (*out, error) {
			p, err := adminOnly(ctx)
			if err != nil {
				return nil, err
			}
			if d.Cfg.Locked.ForwardAuth {
				return nil, huma.Error409Conflict("set_in_file")
			}
			b := in.Body
			def := config.Defaults().Auth.ForwardAuth
			for f, v := range map[*string]string{&b.UserHeader: def.UserHeader, &b.EmailHeader: def.EmailHeader, &b.GroupsHeader: def.GroupsHeader, &b.NameHeader: def.NameHeader} {
				if *f = strings.TrimSpace(*f); *f == "" {
					*f = v
				}
			}
			b.TrustedProxies = some(b.TrustedProxies)
			if _, err := auth.ParseProxies(b.TrustedProxies); err != nil {
				return nil, fieldError("trustedProxies", "address")
			}
			if b.Enabled && len(b.TrustedProxies)+len(d.Cfg.TrustedProxies) == 0 {
				return nil, fieldError("trustedProxies", "required")
			}
			if b.Enabled && d.Cfg.Locked.OIDC && d.Auth.SignInSettings().OIDC.Enabled {
				return nil, huma.Error409Conflict("other_in_file")
			}
			if err := d.putSignIn(ctx, forwardKey, oidcKey, p.UserID, b, b.Enabled); err != nil {
				return nil, crud.Err(err)
			}
			if err := d.LoadSignIn(ctx); err != nil {
				return nil, err
			}
			d.Audit(ctx, "settings.forward_auth", "settings/sign-in", b)
			return &out{d.signInSettings(ctx)}, nil
		})
}
