package v1

import (
	"context"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/appid"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/signing"
)

// SigningKey is the key that signs every app, and what a change of it means.
type SigningKey struct {
	signing.Info
	Former  int `json:"former" doc:"How many keys were used before. They are kept, sealed, to vouch for the current one"`
	Devices int `json:"devices" doc:"Devices whose app accepts updates signed with this key"`
	Others  int `json:"others" doc:"Devices whose app doesn't: they have to be set up again. Android 8 only accepts the first key this server had, everything newer any of them"`
}

type signingKeyUpload struct {
	File     huma.FormFile `form:"file" required:"true"`
	Password string        `form:"password" required:"false" maxLength:"1000"`
}

// AppID is the name this server gives the Android app, and what somebody needs who wants to
// register it with Google.
type AppID struct {
	appid.Name
	Fingerprint string       `json:"fingerprint" doc:"Hex SHA-256 of the certificate the app is signed with"`
	Former      []appid.Name `json:"former" doc:"Names used before, oldest first. Devices keep the name they were set up with and get their updates under it"`
	Devices     int          `json:"devices" doc:"Android devices whose app has the current name"`
	OnFormer    int          `json:"onFormer" doc:"Android devices whose app has one of the names used before"`
	Foreign     int          `json:"foreign" doc:"Android devices whose app has a name this server never gave, or doesn't tell: they get no updates from here until they are set up again"`
	Confirm     string       `json:"confirm" enum:"password,oidc,none" doc:"How the person who asks has to prove who they are before a change: POST /me/confirm, GET /auth/oidc/start?confirm=true, or not at all"`
	Confirmed   bool         `json:"confirmed" doc:"That was done in the last ten minutes, or isn't needed"`
}

func registerAppID(api huma.API, d *Deps, require func(context.Context, string) (*auth.Principal, error)) {
	tags := []string{"Agents"}
	info := func(ctx context.Context, p *auth.Principal) (*struct{ Body AppID }, error) {
		name, former, err := d.Agents.Names.Get()
		if err != nil {
			return nil, err
		}
		key, err := d.Agents.Signing.Info()
		if err != nil {
			return nil, err
		}
		out := AppID{Name: name, Former: former, Fingerprint: key.Fingerprint}
		if out.Confirm, err = d.Auth.HowToConfirm(ctx, p); err != nil {
			return nil, err
		}
		out.Confirmed = d.Auth.Confirmed(ctx, p) == nil
		rows, err := d.DB.QueryContext(ctx, `SELECT package_name, count(*) FROM device WHERE parent_id IS NULL AND os = 'android' AND released_at IS NULL GROUP BY package_name`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var pkg string
			var n int
			if err := rows.Scan(&pkg, &n); err != nil {
				return nil, err
			}
			switch {
			case pkg == name.Package:
				out.Devices += n
			case slices.ContainsFunc(former, func(f appid.Name) bool { return f.Package == pkg }):
				out.OnFormer += n
			default:
				out.Foreign += n
			}
		}
		return &struct{ Body AppID }{out}, rows.Err()
	}
	huma.Register(api, huma.Operation{OperationID: "get-app-id", Method: http.MethodGet, Path: Prefix + "/app-id", Tags: tags, Summary: "The name this server gives the Android app",
		Description: "Every Android app that is uploaded gets this name and the server's signature. Whoever has a developer account with Google can register both there."},
		func(ctx context.Context, _ *struct{}) (*struct{ Body AppID }, error) {
			p, err := require(ctx, "devices.view")
			if err != nil {
				return nil, err
			}
			return info(ctx, p)
		})
	huma.Register(api, huma.Operation{OperationID: "change-app-id", Method: http.MethodPost, Path: Prefix + "/app-id", Tags: tags, DefaultStatus: http.StatusOK,
		Summary:     "Give the Android app another name (administrators; not with an access token)",
		Description: "Makes a new UUID, or goes back to an earlier one. To Android and Google the app under another name is another app: devices keep the one they have, and a name that was registered with Google has to be registered again. The person proves who they are first; 403 confirm_password or confirm_oidc otherwise."},
		func(ctx context.Context, in *struct {
			Body struct {
				UUID string `json:"uuid" maxLength:"64" doc:"The current UUID, typed by hand as proof that this is meant"`
				Back string `json:"back,omitempty" maxLength:"64" doc:"The UUID of an earlier name to go back to"`
			}
		}) (*struct{ Body AppID }, error) {
			if _, err := adminOnly(ctx); err != nil {
				return nil, err
			}
			p, err := inBrowser(ctx)
			if err != nil {
				return nil, err
			}
			if err := d.Auth.Confirmed(ctx, p); errors.Is(err, auth.ErrUnconfirmed) {
				if p.Provider == "oidc" {
					return nil, huma.Error403Forbidden("confirm_oidc")
				}
				return nil, secondErr(err)
			} else if err != nil {
				return nil, err
			}
			before, _, err := d.Agents.Names.Get()
			if err != nil {
				return nil, err
			}
			now, err := d.Agents.Names.Change(in.Body.UUID, in.Body.Back)
			if errors.Is(err, appid.ErrWrong) || errors.Is(err, appid.ErrUnknown) {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			if err != nil {
				return nil, err
			}
			d.Audit(ctx, "agent.app_id", "", map[string]string{"from": before.Package, "to": now.Package})
			if err := d.Agents.Resign(ctx); err != nil {
				return nil, err
			}
			return info(ctx, p)
		})
}

func registerSigning(api huma.API, d *Deps, require func(context.Context, string) (*auth.Principal, error)) {
	tags := []string{"Agents"}
	info := func(ctx context.Context) (*struct{ Body SigningKey }, error) {
		i, err := d.Agents.Signing.Info()
		if err != nil {
			return nil, err
		}
		out := SigningKey{Info: *i}
		all, err := d.Agents.Accepted(0)
		if err != nil {
			return nil, err
		}
		out.Former = len(all) - 1
		rows, err := d.DB.QueryContext(ctx, `SELECT signed_by, os, sdk, count(*) FROM device WHERE parent_id IS NULL AND signed_by <> '' GROUP BY signed_by, os, sdk`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var by, os string
			var sdk, n int
			if err := rows.Scan(&by, &os, &sdk, &n); err != nil {
				return nil, err
			}
			ok := all
			if os == "android" {
				if ok, err = d.Agents.Accepted(sdk); err != nil {
					return nil, err
				}
			}
			if slices.Contains(ok, by) {
				out.Devices += n
			} else {
				out.Others += n
			}
		}
		return &struct{ Body SigningKey }{out}, rows.Err()
	}
	changed := func(ctx context.Context, how string) (*struct{ Body SigningKey }, error) {
		if err := d.Agents.Resign(ctx); err != nil {
			return nil, err
		}
		out, err := info(ctx)
		if err == nil {
			d.Audit(ctx, "agent.signing_key", "", map[string]string{"how": how, "fingerprint": out.Body.Fingerprint})
		}
		return out, err
	}
	huma.Register(api, huma.Operation{OperationID: "get-signing-key", Method: http.MethodGet, Path: Prefix + "/signing-key", Tags: tags, Summary: "The key that signs every app this server hands out"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body SigningKey }, error) {
			if _, err := require(ctx, "devices.view"); err != nil {
				return nil, err
			}
			return info(ctx)
		})
	huma.Register(api, huma.Operation{OperationID: "put-signing-key", Method: http.MethodPut, Path: Prefix + "/signing-key", Tags: tags, MaxBodyBytes: 1 << 20,
		Summary:     "Provide your own signing key (administrators)",
		Description: "A PKCS #12 keystore with one key (.p12, .pfx, or a keystore from Android Studio or keytool) and its password, or a PEM file with the private key and its certificate. Every stored app is signed again. The key used before stays on the server and vouches for the new one, so devices with Android 9 and later and Windows devices accept it with their next update. Android 8 can't: its devices stay with the first key."},
		func(ctx context.Context, in *struct {
			RawBody huma.MultipartFormFiles[signingKeyUpload]
		}) (*struct{ Body SigningKey }, error) {
			if _, err := adminOnly(ctx); err != nil {
				return nil, err
			}
			f := in.RawBody.Data()
			defer f.File.Close()
			b, err := io.ReadAll(f.File)
			if err != nil {
				return nil, err
			}
			err = d.Agents.Signing.Provide(b, f.Password)
			if errors.Is(err, signing.ErrInvalid) {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			if err != nil {
				return nil, err
			}
			return changed(ctx, "provided")
		})
	huma.Register(api, huma.Operation{OperationID: "new-signing-key", Method: http.MethodPost, Path: Prefix + "/signing-key/new", Tags: tags, DefaultStatus: http.StatusOK,
		Summary: "Replace the signing key with a new one the server makes (administrators)", Description: "Devices follow as they do when a key is provided."},
		func(ctx context.Context, _ *struct{}) (*struct{ Body SigningKey }, error) {
			if _, err := adminOnly(ctx); err != nil {
				return nil, err
			}
			if err := d.Agents.Signing.Renew(); err != nil {
				return nil, err
			}
			return changed(ctx, "new")
		})
	huma.Register(api, huma.Operation{OperationID: "get-signing-certificate", Method: http.MethodGet, Path: Prefix + "/signing-key/certificate", Tags: tags, Summary: "Download the certificate apps are signed with (public)",
		Responses: map[string]*huma.Response{"200": {Description: "PEM", Content: map[string]*huma.MediaType{"application/x-pem-file": {}}}}},
		func(ctx context.Context, _ *struct{}) (*fileOut, error) {
			if _, err := require(ctx, "devices.view"); err != nil {
				return nil, err
			}
			cert, _, err := d.Agents.Signing.Get()
			if err != nil {
				return nil, err
			}
			return &fileOut{ContentType: "application/x-pem-file", ContentDisposition: `attachment; filename="app-signing.crt"`,
				Body: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw})}, nil
		})
}
