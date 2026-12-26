package v1

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/policyspec"
)

// AuthConfig tells the sign-in page what to offer.
type AuthConfig struct {
	Builtin     bool   `json:"builtin"`
	OIDC        bool   `json:"oidc"`
	OIDCLabel   string `json:"oidcLabel,omitempty"`
	ForwardAuth bool   `json:"forwardAuth"`
	PasskeyHost string `json:"passkeyHost,omitempty" doc:"The host name at which passkeys work; none without HTTPS and a domain name"`
	FirstRun    bool   `json:"firstRun" doc:"No users yet: show the first-run wizard"`
}

// Me is the signed-in user with their effective permissions.
type Me struct {
	ID              string              `json:"id"`
	Name            string              `json:"name"`
	Username        string              `json:"username"`
	Email           string              `json:"email"`
	IsAdmin         bool                `json:"isAdmin"`
	Provider        string              `json:"provider"`
	Permissions     []string            `json:"permissions" doc:"Every permission this user holds; those about children or devices for at least one of them"`
	ItemPermissions map[string][]string `json:"itemPermissions" doc:"By the id of a child or device, the permissions held for it. A device has reports.view when a child who uses it has. Empty for administrators, who hold theirs for all"`
	AllChildren     bool                `json:"allChildren"`
	ChildIDs        []string            `json:"childIds"`
	Theme           string              `json:"theme"`
	Language        string              `json:"language"`
	Timezone        string              `json:"timezone"`
	DateFormat      string              `json:"dateFormat"`
}

// Preferences are a user's personal settings.
type Preferences struct {
	Name       string `json:"name" minLength:"1" maxLength:"120"`
	Email      string `json:"email" maxLength:"254"`
	Theme      string `json:"theme" maxLength:"40"`
	Language   string `json:"language" enum:",en,fr,de,it"`
	Timezone   string `json:"timezone" maxLength:"64" doc:"IANA zone; empty uses the browser's"`
	DateFormat string `json:"dateFormat" maxLength:"20"`
}

type meOut struct{ Body Me }

func (d *Deps) me(ctx context.Context, p *auth.Principal) (*meOut, error) {
	m := Me{ID: p.UserID, Name: p.Name, Username: p.Username, Email: p.Email, IsAdmin: p.IsAdmin, Provider: p.Provider,
		AllChildren: p.AllChildren(), ChildIDs: p.ChildIDs(), Permissions: []string{}, ItemPermissions: map[string][]string{}}
	for _, perm := range d.Spec.Permissions {
		if p.Can(perm.ID) {
			m.Permissions = append(m.Permissions, perm.ID)
		}
		if p.AllChildren() {
			continue
		}
		var held []string
		switch perm.Applies {
		case "child":
			held = p.ChildrenWith(perm.ID)
		case "device":
			held = p.DevicesWith(perm.ID)
		}
		for _, id := range held {
			m.ItemPermissions[id] = append(m.ItemPermissions[id], perm.ID)
		}
	}
	if kids := p.ChildrenWith("reports.view"); !p.AllChildren() && len(kids) > 0 {
		w, args := theirs(p, "child_id", kids)
		devices, err := query(ctx, d, func(id *string) []any { return []any{id} }, `SELECT DISTINCT device_id FROM device_assignment_child WHERE `+w, args...)
		if err != nil {
			return nil, err
		}
		for _, id := range devices {
			m.ItemPermissions[id] = append(m.ItemPermissions[id], "reports.view")
		}
	}
	err := d.DB.QueryRowContext(ctx, `SELECT theme, language, timezone, date_format FROM user WHERE id = ?`, p.UserID).Scan(&m.Theme, &m.Language, &m.Timezone, &m.DateFormat)
	return &meOut{Body: m}, crud.Err(err)
}

func signedIn(ctx context.Context) (*auth.Principal, error) {
	p := auth.FromContext(ctx)
	return p, crud.Err(auth.Require(p, ""))
}

// own is signedIn for what a person does with their own account: not with a token that was
// narrowed to a few permissions.
func own(ctx context.Context) (*auth.Principal, error) {
	p, err := signedIn(ctx)
	if err == nil && p.Narrowed() {
		err = huma.Error403Forbidden("this access token holds only some permissions")
	}
	return p, err
}

// inBrowser is own, and not with a token at all: for what decides how somebody signs in.
func inBrowser(ctx context.Context) (*auth.Principal, error) {
	p, err := signedIn(ctx)
	if err == nil && p.TokenID != "" {
		err = huma.Error403Forbidden("sign in to do this; an access token can't")
	}
	return p, err
}

func registerAuth(api huma.API, d *Deps) {
	tags := []string{"Sign-in"}
	huma.Register(api, huma.Operation{OperationID: "get-auth-config", Method: http.MethodGet, Path: Prefix + "/auth/config", Tags: tags, Summary: "What the sign-in page offers"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body AuthConfig }, error) {
			n, err := d.Auth.UserCount(ctx)
			if err != nil {
				return nil, err
			}
			c := AuthConfig{Builtin: d.Cfg.Auth.Builtin.Enabled, FirstRun: n == 0, PasskeyHost: d.Auth.PasskeyHost(requestFrom(ctx))}
			in := d.Auth.SignInSettings()
			c.ForwardAuth, c.OIDC = in.Forward.Enabled, in.OIDC.Enabled
			if c.OIDC {
				c.OIDCLabel = in.OIDC.ButtonLabel
			}
			return &struct{ Body AuthConfig }{c}, nil
		})

	type loginIn struct {
		Body struct {
			Username string `json:"username" minLength:"1" maxLength:"120"`
			Password string `json:"password" minLength:"1" maxLength:"1024"`
		}
	}
	huma.Register(api, huma.Operation{OperationID: "login", Method: http.MethodPost, Path: Prefix + "/auth/login", Tags: tags, Summary: "Sign in with a username and password"},
		func(ctx context.Context, in *loginIn) (*signedInOut, error) {
			r := requestFrom(ctx)
			p, err := d.Auth.LoginBuiltin(ctx, in.Body.Username, in.Body.Password, d.Auth.ClientIP(r))
			if err != nil {
				return nil, secondErr(err)
			}
			st, err := d.Auth.SecondStepOf(ctx, p.UserID)
			if err != nil {
				return nil, err
			}
			if st.On {
				host := d.Auth.PasskeyHost(r)
				asked := &SecondStepAsked{Code: st.TOTP, Passkey: slices.ContainsFunc(st.Passkeys, func(k auth.Passkey) bool { return k.Host == host })}
				return &signedInOut{SignedIn{SecondStep: asked}}, d.Auth.AwaitSecond(ctx, p.UserID)
			}
			if err := d.Auth.StartSession(r, p.UserID, "builtin"); err != nil {
				return nil, err
			}
			return &signedInOut{SignedIn{SignedIn: true}}, nil
		})

	type firstRunIn struct {
		Body struct {
			Username string `json:"username" minLength:"1" maxLength:"120"`
			Name     string `json:"name" maxLength:"120"`
			Password string `json:"password" minLength:"8" maxLength:"1024"`
		}
	}
	huma.Register(api, huma.Operation{OperationID: "first-run", Method: http.MethodPost, Path: Prefix + "/auth/first-run", Tags: tags, Summary: "Create the first administrator (only while there are no users)"},
		func(ctx context.Context, in *firstRunIn) (*meOut, error) {
			n, err := d.Auth.UserCount(ctx)
			if err != nil {
				return nil, err
			}
			if n > 0 {
				return nil, huma.Error409Conflict("already set up")
			}
			id, err := d.Auth.CreateFirstUser(ctx, in.Body.Username, in.Body.Name, in.Body.Password)
			if errors.Is(err, auth.ErrSetUp) {
				return nil, huma.Error409Conflict("already set up")
			}
			if err != nil {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			if err := d.Auth.StartSession(requestFrom(ctx), id, "builtin"); err != nil {
				return nil, err
			}
			p, err := d.Auth.Load(ctx, id)
			if err != nil {
				return nil, err
			}
			p.Provider = "builtin"
			return d.me(ctx, p)
		})

	type logoutOut struct {
		Body struct {
			Redirect string `json:"redirect,omitempty" doc:"Identity provider sign-out page to open next"`
		}
	}
	huma.Register(api, huma.Operation{OperationID: "logout", Method: http.MethodPost, Path: Prefix + "/auth/logout", Tags: tags, Summary: "Sign out"},
		func(ctx context.Context, _ *struct{}) (*logoutOut, error) {
			out := &logoutOut{}
			u, err := d.Auth.LogoutOIDC(requestFrom(ctx))
			out.Body.Redirect = u
			return out, err
		})

	type redirectOut struct {
		Status   int
		Location string `header:"Location"`
	}
	type oidcStartIn struct {
		ReturnTo string `query:"returnTo"`
		Confirm  bool   `query:"confirm" doc:"For somebody who is signed in: sign in at the identity provider once more, to be allowed what asks for it (GET /app-id: confirm). The browser comes back with ?confirm=done, not_fresh when the provider didn't tell that the sign-in is new, or failed"`
	}
	huma.Register(api, huma.Operation{OperationID: "oidc-start", Method: http.MethodGet, Path: Prefix + "/auth/oidc/start", Tags: tags, Summary: "Start single sign-on (browser redirect)"},
		func(ctx context.Context, in *oidcStartIn) (*redirectOut, error) {
			var who *auth.Principal
			if in.Confirm {
				var err error
				if who, err = inBrowser(ctx); err != nil {
					return nil, err
				}
			}
			u, err := d.Auth.StartOIDC(requestFrom(ctx), in.ReturnTo, who)
			if err != nil {
				slog.Warn("single sign-on could not start", "error", err)
				return &redirectOut{Status: http.StatusFound, Location: "/login?error=setup"}, nil
			}
			return &redirectOut{Status: http.StatusFound, Location: u}, nil
		})
	type oidcCallbackIn struct {
		State string `query:"state"`
		Code  string `query:"code"`
		Error string `query:"error"`
	}
	huma.Register(api, huma.Operation{OperationID: "oidc-callback", Method: http.MethodGet, Path: auth.CallbackPath, Tags: tags, Summary: "Single sign-on return (browser redirect)"},
		func(ctx context.Context, in *oidcCallbackIn) (*redirectOut, error) {
			fail := func(code string) (*redirectOut, error) {
				return &redirectOut{Status: http.StatusFound, Location: "/login?error=" + code}, nil
			}
			to, err := d.Auth.FinishOIDC(requestFrom(ctx), in.State, in.Code, in.Error)
			switch {
			case errors.Is(err, auth.ErrRefused):
				return fail("idp")
			case errors.Is(err, auth.ErrNoAccount):
				return fail("no_account")
			case errors.Is(err, auth.ErrDisabled):
				return fail("disabled")
			case errors.Is(err, auth.ErrDomain):
				return fail("domain")
			case err != nil:
				slog.Warn("single sign-on failed", "error", err)
				return fail("sso")
			}
			return &redirectOut{Status: http.StatusFound, Location: to}, nil
		})

	me := []string{"Me"}
	huma.Register(api, huma.Operation{OperationID: "get-me", Method: http.MethodGet, Path: Prefix + "/me", Tags: me, Summary: "The signed-in user"},
		func(ctx context.Context, _ *struct{}) (*meOut, error) {
			p, err := signedIn(ctx)
			if err != nil {
				return nil, err
			}
			return d.me(ctx, p)
		})
	huma.Register(api, huma.Operation{OperationID: "update-me", Method: http.MethodPut, Path: Prefix + "/me", Tags: me, Summary: "Change personal settings"},
		func(ctx context.Context, in *struct{ Body Preferences }) (*meOut, error) {
			p, err := own(ctx)
			if err != nil {
				return nil, err
			}
			b := in.Body
			if b.Timezone != "" {
				if _, err := time.LoadLocation(b.Timezone); err != nil {
					return nil, huma.Error422UnprocessableEntity("unknown time zone")
				}
			}
			// Single sign-on finds an account by its address when that is switched on, so nobody may take
			// somebody else's.
			if !strings.EqualFold(strings.TrimSpace(b.Email), strings.TrimSpace(p.Email)) && !p.Admin() && d.Auth.SignInSettings().OIDC.LinkByEmail {
				return nil, huma.Error403Forbidden("email_by_admin: ask an administrator to change your address")
			}
			if _, err := d.DB.ExecContext(ctx, `UPDATE user SET name = ?, email = ?, theme = ?, language = ?, timezone = ?, date_format = ? WHERE id = ?`,
				b.Name, b.Email, b.Theme, b.Language, b.Timezone, b.DateFormat, p.UserID); err != nil {
				return nil, crud.Err(err)
			}
			p.Name, p.Email = b.Name, b.Email
			return d.me(ctx, p)
		})
	type pwIn struct {
		Body struct {
			Current string `json:"current" maxLength:"1024"`
			New     string `json:"new" minLength:"8" maxLength:"1024"`
		}
	}
	huma.Register(api, huma.Operation{OperationID: "change-my-password", Method: http.MethodPut, Path: Prefix + "/me/password", Tags: me, Summary: "Change your password (signs out your other sessions)", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *pwIn) (*struct{}, error) {
			p, err := inBrowser(ctx)
			if err != nil {
				return nil, err
			}
			if p.Username != "" {
				if _, err := d.Auth.LoginBuiltin(ctx, p.Username, in.Body.Current, d.Auth.ClientIP(requestFrom(ctx))); err != nil {
					return nil, huma.Error403Forbidden("current password is wrong")
				}
			}
			if err := d.Auth.SetPassword(ctx, p.UserID, in.Body.New, p.SessionID); err != nil {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			d.Audit(ctx, "user.password_changed", "user/"+p.UserID, nil)
			return nil, nil
		})
	huma.Register(api, huma.Operation{OperationID: "list-my-sessions", Method: http.MethodGet, Path: Prefix + "/me/sessions", Tags: me, Summary: "Your signed-in sessions"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []auth.SessionInfo }, error) {
			p, err := own(ctx)
			if err != nil {
				return nil, err
			}
			l, err := d.Auth.ListSessions(ctx, p.UserID, p.SessionID)
			return &struct{ Body []auth.SessionInfo }{l}, err
		})
	huma.Register(api, huma.Operation{OperationID: "sign-out-session", Method: http.MethodDelete, Path: Prefix + "/me/sessions/{id}", Tags: me, Summary: "Sign out one session; id 'others' signs out every other session", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *idPath) (*struct{}, error) {
			p, err := own(ctx)
			if err != nil {
				return nil, err
			}
			if in.ID == "others" {
				return nil, d.Auth.RevokeSessions(ctx, p.UserID, p.SessionID)
			}
			return nil, d.Auth.RevokeSessions(ctx, p.UserID, "", in.ID)
		})

	type token struct {
		ID          string   `json:"id"`
		Name        string   `json:"name"`
		Permissions []string `json:"permissions"`
		ExpiresAt   *string  `json:"expiresAt,omitempty"`
		LastUsedAt  *string  `json:"lastUsedAt,omitempty"`
		CreatedAt   string   `json:"createdAt"`
	}
	huma.Register(api, huma.Operation{OperationID: "list-my-tokens", Method: http.MethodGet, Path: Prefix + "/me/tokens", Tags: me, Summary: "Your personal access tokens"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []token }, error) {
			p, err := own(ctx)
			if err != nil {
				return nil, err
			}
			rows, err := d.DB.QueryContext(ctx, `SELECT id, name, permissions_json, expires_at, last_used_at, created_at FROM personal_token
				WHERE user_id = ? AND revoked_at IS NULL ORDER BY created_at DESC`, p.UserID)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			out := []token{}
			for rows.Next() {
				var t token
				var pj string
				if err := rows.Scan(&t.ID, &t.Name, &pj, &t.ExpiresAt, &t.LastUsedAt, &t.CreatedAt); err != nil {
					return nil, err
				}
				_ = jsonUnmarshal(pj, &t.Permissions)
				out = append(out, t)
			}
			return &struct{ Body []token }{out}, rows.Err()
		})
	type newTokenIn struct {
		Body struct {
			Name        string     `json:"name" minLength:"1" maxLength:"120"`
			Permissions []string   `json:"permissions" doc:"Empty: everything you may do"`
			ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
		}
	}
	type newTokenOut struct {
		Body struct {
			ID    string `json:"id"`
			Token string `json:"token" doc:"Shown once"`
		}
	}
	huma.Register(api, huma.Operation{OperationID: "create-my-token", Method: http.MethodPost, Path: Prefix + "/me/tokens", Tags: me, Summary: "Create a personal access token", DefaultStatus: http.StatusCreated},
		func(ctx context.Context, in *newTokenIn) (*newTokenOut, error) {
			p, err := inBrowser(ctx)
			if err != nil {
				return nil, err
			}
			for _, perm := range in.Body.Permissions {
				if !p.Can(perm) {
					return nil, huma.Error422UnprocessableEntity("you do not hold " + perm)
				}
			}
			out := &newTokenOut{}
			out.Body.ID, out.Body.Token, err = d.Auth.CreateToken(ctx, p.UserID, in.Body.Name, in.Body.Permissions, in.Body.ExpiresAt)
			if err == nil {
				d.Audit(ctx, "token.created", "token/"+out.Body.ID, map[string]any{"name": in.Body.Name})
			}
			return out, crud.Err(err)
		})
	huma.Register(api, huma.Operation{OperationID: "revoke-my-token", Method: http.MethodDelete, Path: Prefix + "/me/tokens/{id}", Tags: me, Summary: "Revoke a personal access token", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *idPath) (*struct{}, error) {
			p, err := own(ctx)
			if err != nil {
				return nil, err
			}
			d.Audit(ctx, "token.revoked", "token/"+in.ID, nil)
			return nil, d.Auth.RevokeToken(ctx, p.UserID, in.ID)
		})

	users := []string{"Users"}
	type newUserIn struct {
		Body struct {
			Username string   `json:"username" minLength:"1" maxLength:"120"`
			Name     string   `json:"name" maxLength:"120"`
			Email    string   `json:"email" maxLength:"254"`
			Password string   `json:"password" minLength:"8" maxLength:"1024"`
			IsAdmin  bool     `json:"isAdmin"`
			Groups   []string `json:"groups" doc:"Permission group ids in order"`
		}
	}
	huma.Register(api, huma.Operation{OperationID: "create-builtin-user", Method: http.MethodPost, Path: Prefix + "/users/builtin", Tags: users, Summary: "Create a user with a password", DefaultStatus: http.StatusCreated},
		func(ctx context.Context, in *newUserIn) (*struct{ Body *User }, error) {
			p := auth.FromContext(ctx)
			if err := auth.Require(p, "users.manage"); err != nil {
				return nil, crud.Err(err)
			}
			if in.Body.IsAdmin && !p.Admin() {
				return nil, huma.Error403Forbidden("only administrators can create administrators")
			}
			id, err := d.Auth.CreateBuiltinUserWith(ctx, in.Body.Username, in.Body.Name, in.Body.Password, in.Body.IsAdmin, func(tx *sql.Tx, id string) error {
				if _, err := tx.ExecContext(ctx, `UPDATE user SET email = ?, created_by = ?, updated_by = ? WHERE id = ?`, in.Body.Email, p.UserID, p.UserID, id); err != nil {
					return err
				}
				for i, g := range in.Body.Groups {
					if _, err := tx.ExecContext(ctx, `INSERT INTO user_group (user_id, group_id, position) VALUES (?, ?, ?)`, id, g, i); err != nil {
						return crud.Err(err)
					}
				}
				after, err := auth.UserRights(ctx, tx, id)
				if err != nil {
					return err
				}
				return crud.Err(p.Covers(nil, after))
			})
			var said huma.StatusError
			if errors.As(err, &said) {
				return nil, err
			}
			if err != nil {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			d.Audit(ctx, "user.created", "user/"+id, nil)
			u, err := crud.Get[User](ctx, d.DB, "user", id)
			return &struct{ Body *User }{u}, crud.Err(err)
		})
	type setPwIn struct {
		ID   string `path:"id"`
		Body struct {
			Password string `json:"password" minLength:"8" maxLength:"1024"`
		}
	}
	huma.Register(api, huma.Operation{OperationID: "set-user-password", Method: http.MethodPut, Path: Prefix + "/users/{id}/password", Tags: users, Summary: "Set a user's password (signs them out everywhere and revokes their access tokens)", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *setPwIn) (*struct{}, error) {
			if err := d.mayHelp(ctx, in.ID); err != nil {
				return nil, err
			}
			if err := d.Auth.SetPassword(ctx, in.ID, in.Body.Password, ""); err != nil {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			if err := d.Auth.RevokeTokens(ctx, in.ID); err != nil {
				return nil, err
			}
			d.Audit(ctx, "user.password_set", "user/"+in.ID, nil)
			return nil, nil
		})
	huma.Register(api, huma.Operation{OperationID: "list-permissions", Method: http.MethodGet, Path: Prefix + "/permissions", Tags: users, Summary: "Every permission a group can allow or deny"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []policyspec.Permission }, error) {
			if _, err := signedIn(ctx); err != nil {
				return nil, err
			}
			return &struct{ Body []policyspec.Permission }{slices.Clone(d.Spec.Permissions)}, nil
		})
}

type idPath struct {
	ID string `path:"id"`
}
