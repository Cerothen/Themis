package v1

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
)

// SignedIn answers a sign-in: done, or what is still needed.
type SignedIn struct {
	SignedIn   bool             `json:"signedIn"`
	SecondStep *SecondStepAsked `json:"secondStep,omitempty" doc:"The password was right, and a second step is needed within ten minutes"`
}

// SecondStepAsked says which second steps the person has.
type SecondStepAsked struct {
	Code    bool `json:"code" doc:"Codes from an authenticator app; a recovery code always works"`
	Passkey bool `json:"passkey" doc:"A passkey for this web address"`
}

// RecoveryCodes are shown once.
type RecoveryCodes struct {
	RecoveryCodes []string `json:"recoveryCodes" doc:"New recovery codes, shown once; empty when the ones the person has still count"`
}

type signedInOut struct{ Body SignedIn }

type recoveryOut struct{ Body RecoveryCodes }

// browserAnswer is what a browser says about a passkey; the passkey library reads it.
type browserAnswer struct {
	Body struct {
		Answer json.RawMessage `json:"answer" doc:"The browser's PublicKeyCredential as JSON"`
	}
}

// Ceremony wraps the options a browser needs to use a passkey.
type Ceremony struct {
	Options json.RawMessage `json:"options" doc:"PublicKeyCredentialCreationOptions or PublicKeyCredentialRequestOptions as JSON"`
}

func ceremony(options any, err error) (*struct{ Body Ceremony }, error) {
	if err != nil {
		return nil, secondErr(err)
	}
	b, err := json.Marshal(options)
	return &struct{ Body Ceremony }{Ceremony{Options: b}}, err
}

// secondErr maps the errors of signing in to answers.
func secondErr(err error) error {
	var le *auth.LockedError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &le):
		return huma.NewError(http.StatusTooManyRequests, "too_many_attempts", &huma.ErrorDetail{Location: "retryAt", Value: le.Until})
	case errors.Is(err, auth.ErrBadLogin), errors.Is(err, auth.ErrDisabled):
		return huma.Error401Unauthorized("bad_login")
	case errors.Is(err, auth.ErrNoPending):
		return huma.Error401Unauthorized("start_again")
	case errors.Is(err, auth.ErrPasskey):
		slog.Warn("a passkey was refused", "error", err)
		return huma.Error401Unauthorized("bad_passkey")
	case errors.Is(err, auth.ErrBadCode):
		return huma.Error403Forbidden("bad_code")
	case errors.Is(err, auth.ErrUnconfirmed):
		return huma.Error403Forbidden("confirm_password")
	case errors.Is(err, auth.ErrNoPasskeys), errors.Is(err, auth.ErrNoPassword):
		return huma.Error409Conflict(err.Error())
	}
	return err
}

func registerSecondStep(api huma.API, d *Deps) {
	tags := []string{"Sign-in"}
	done := func(ctx context.Context, p *auth.Principal, how string, err error) (*signedInOut, error) {
		if err != nil {
			return nil, secondErr(err)
		}
		d.Audit(auth.WithPrincipal(ctx, p), "user.signed_in", "user/"+p.UserID, map[string]any{"with": how})
		return &signedInOut{SignedIn{SignedIn: true}}, nil
	}
	type codeIn struct {
		Body struct {
			Code string `json:"code" minLength:"6" maxLength:"40" doc:"A code from the authenticator app, or a recovery code"`
		}
	}
	huma.Register(api, huma.Operation{OperationID: "login-second-step", Method: http.MethodPost, Path: Prefix + "/auth/second-step", Tags: tags, Summary: "Finish signing in with a code, after the password"},
		func(ctx context.Context, in *codeIn) (*signedInOut, error) {
			p, err := d.Auth.FinishSecond(requestFrom(ctx), in.Body.Code)
			return done(ctx, p, "code", err)
		})
	huma.Register(api, huma.Operation{OperationID: "login-passkey-start", Method: http.MethodPost, Path: Prefix + "/auth/passkey/start", Tags: tags, Summary: "Ask to sign in with a passkey"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body Ceremony }, error) {
			o, err := d.Auth.AskPasskey(requestFrom(ctx))
			if err != nil {
				return ceremony(nil, err)
			}
			return ceremony(o.Response, nil)
		})
	huma.Register(api, huma.Operation{OperationID: "login-passkey", Method: http.MethodPost, Path: Prefix + "/auth/passkey", Tags: tags, Summary: "Sign in with a passkey", MaxBodyBytes: 64 << 10},
		func(ctx context.Context, in *browserAnswer) (*signedInOut, error) {
			p, err := d.Auth.SignInPasskey(requestFrom(ctx), in.Body.Answer)
			return done(ctx, p, "passkey", err)
		})

	me := []string{"Me"}
	audit := func(ctx context.Context, p *auth.Principal, what string, details map[string]any) {
		d.Audit(ctx, "user.second_step", "user/"+p.UserID, map[string]any{"change": what, "details": details})
	}
	huma.Register(api, huma.Operation{OperationID: "get-my-second-step", Method: http.MethodGet, Path: Prefix + "/me/second-step", Tags: me, Summary: "How your second step at sign-in is set up"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body auth.SecondStep }, error) {
			p, err := own(ctx)
			if err != nil {
				return nil, err
			}
			s, err := d.Auth.SecondStepOf(ctx, p.UserID)
			return &struct{ Body auth.SecondStep }{s}, err
		})
	type confirmIn struct {
		Body struct {
			Password string `json:"password" minLength:"1" maxLength:"1024"`
		}
	}
	huma.Register(api, huma.Operation{OperationID: "confirm-my-password", Method: http.MethodPost, Path: Prefix + "/me/confirm", Tags: me, Summary: "Give your password again, which for ten minutes allows changes to the second step and to the app's name (POST /app-id)", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *confirmIn) (*struct{}, error) {
			p, err := inBrowser(ctx)
			if err != nil {
				return nil, err
			}
			err = d.Auth.Confirm(ctx, p, in.Body.Password, d.Auth.ClientIP(requestFrom(ctx)))
			if errors.Is(err, auth.ErrBadLogin) {
				// Not 401, which would say that nobody is signed in.
				return nil, huma.Error403Forbidden("wrong_password")
			}
			return nil, secondErr(err)
		})

	type totpOut struct {
		Body struct {
			Secret string `json:"secret" doc:"To type into the app"`
			URI    string `json:"uri" doc:"For the QR code"`
		}
	}
	huma.Register(api, huma.Operation{OperationID: "new-my-totp", Method: http.MethodPost, Path: Prefix + "/me/second-step/totp", Tags: me, Summary: "Get a secret for an authenticator app; it counts once a code was sent back"},
		func(ctx context.Context, _ *struct{}) (*totpOut, error) {
			p, err := inBrowser(ctx)
			if err != nil {
				return nil, err
			}
			b, err := d.branding(ctx)
			if err != nil {
				return nil, err
			}
			out := &totpOut{}
			out.Body.Secret, out.Body.URI, err = d.Auth.NewTOTP(ctx, p, b.Name)
			return out, secondErr(err)
		})
	huma.Register(api, huma.Operation{OperationID: "save-my-totp", Method: http.MethodPut, Path: Prefix + "/me/second-step/totp", Tags: me, Summary: "Switch codes from the authenticator app on"},
		func(ctx context.Context, in *codeIn) (*recoveryOut, error) {
			p, err := inBrowser(ctx)
			if err != nil {
				return nil, err
			}
			codes, err := d.Auth.SaveTOTP(ctx, p, in.Body.Code)
			if err != nil {
				return nil, secondErr(err)
			}
			audit(ctx, p, "app_added", nil)
			return &recoveryOut{RecoveryCodes{codes}}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "remove-my-totp", Method: http.MethodDelete, Path: Prefix + "/me/second-step/totp", Tags: me, Summary: "Switch codes from the authenticator app off", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, _ *struct{}) (*struct{}, error) {
			p, err := inBrowser(ctx)
			if err != nil {
				return nil, err
			}
			if err := d.Auth.RemoveTOTP(ctx, p); err != nil {
				return nil, secondErr(err)
			}
			audit(ctx, p, "app_removed", nil)
			return nil, nil
		})
	huma.Register(api, huma.Operation{OperationID: "new-my-recovery-codes", Method: http.MethodPost, Path: Prefix + "/me/second-step/recovery-codes", Tags: me, Summary: "Replace your recovery codes"},
		func(ctx context.Context, _ *struct{}) (*recoveryOut, error) {
			p, err := inBrowser(ctx)
			if err != nil {
				return nil, err
			}
			codes, err := d.Auth.NewRecoveryCodes(ctx, p)
			if err != nil {
				return nil, secondErr(err)
			}
			audit(ctx, p, "new_recovery_codes", nil)
			return &recoveryOut{RecoveryCodes{codes}}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "new-my-passkey", Method: http.MethodPost, Path: Prefix + "/me/passkeys/start", Tags: me, Summary: "Ask to add a passkey"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body Ceremony }, error) {
			p, err := inBrowser(ctx)
			if err != nil {
				return nil, err
			}
			b, err := d.branding(ctx)
			if err != nil {
				return nil, err
			}
			o, err := d.Auth.NewPasskey(requestFrom(ctx), p, b.Name)
			if err != nil {
				return ceremony(nil, err)
			}
			return ceremony(o.Response, nil)
		})
	type passkeyIn struct {
		Body struct {
			Name   string          `json:"name" minLength:"1" maxLength:"120"`
			Answer json.RawMessage `json:"answer" doc:"The browser's PublicKeyCredential as JSON"`
		}
	}
	huma.Register(api, huma.Operation{OperationID: "save-my-passkey", Method: http.MethodPost, Path: Prefix + "/me/passkeys", Tags: me, Summary: "Add the passkey that the browser made", MaxBodyBytes: 64 << 10},
		func(ctx context.Context, in *passkeyIn) (*recoveryOut, error) {
			p, err := inBrowser(ctx)
			if err != nil {
				return nil, err
			}
			codes, err := d.Auth.SavePasskey(requestFrom(ctx), p, in.Body.Name, in.Body.Answer)
			if errors.Is(err, auth.ErrPasskey) {
				return nil, huma.Error422UnprocessableEntity("bad_passkey")
			}
			if err != nil {
				return nil, secondErr(err)
			}
			audit(ctx, p, "passkey_added", map[string]any{"name": in.Body.Name})
			return &recoveryOut{RecoveryCodes{codes}}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "remove-my-passkey", Method: http.MethodDelete, Path: Prefix + "/me/passkeys/{id}", Tags: me, Summary: "Remove a passkey", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *idPath) (*struct{}, error) {
			p, err := inBrowser(ctx)
			if err != nil {
				return nil, err
			}
			if err := d.Auth.RemovePasskey(ctx, p, in.ID); err != nil {
				return nil, secondErr(err)
			}
			audit(ctx, p, "passkey_removed", nil)
			return nil, nil
		})
	huma.Register(api, huma.Operation{OperationID: "reset-user-second-step", Method: http.MethodDelete, Path: Prefix + "/users/{id}/second-step", Tags: []string{"Users"}, Summary: "Take away the second step of somebody who lost it", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *idPath) (*struct{}, error) {
			if err := d.mayHelp(ctx, in.ID); err != nil {
				return nil, err
			}
			if err := d.Auth.ResetSecondStep(ctx, in.ID); err != nil {
				return nil, crud.Err(err)
			}
			d.Audit(ctx, "user.second_step", "user/"+in.ID, map[string]any{"change": "reset"})
			return nil, nil
		})
}

// mayHelp checks that the caller may put somebody's sign-in right: who does that can sign in as
// them, so it takes at least their rights.
func (d *Deps) mayHelp(ctx context.Context, userID string) error {
	p := auth.FromContext(ctx)
	if err := auth.Require(p, "users.manage"); err != nil {
		return crud.Err(err)
	}
	theirs, err := auth.UserRights(ctx, d.DB, userID)
	if err == nil {
		err = p.Covers(nil, theirs)
	}
	return crud.Err(err)
}
