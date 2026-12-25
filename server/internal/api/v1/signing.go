package v1

import (
	"context"
	"encoding/pem"
	"errors"
	"io"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/signing"
)

// SigningKey is the key that signs every app, and what a change of it means.
type SigningKey struct {
	signing.Info
	Devices int `json:"devices" doc:"Devices whose app is signed with this key. After a change they can't update until they are set up again"`
	Others  int `json:"others" doc:"Devices whose app is signed with another key and so can't be updated"`
}

type signingKeyUpload struct {
	File     huma.FormFile `form:"file" required:"true"`
	Password string        `form:"password" required:"false" maxLength:"1000"`
}

func registerSigning(api huma.API, d *Deps, require func(context.Context, string) (*auth.Principal, error)) {
	tags := []string{"Agents"}
	info := func(ctx context.Context) (*struct{ Body SigningKey }, error) {
		i, err := d.Agents.Signing.Info()
		if err != nil {
			return nil, err
		}
		out := SigningKey{Info: *i}
		err = d.DB.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE signed_by = ?1), count(*) FILTER (WHERE signed_by NOT IN ('', ?1)) FROM device WHERE parent_id IS NULL`, i.Fingerprint).Scan(&out.Devices, &out.Others)
		return &struct{ Body SigningKey }{out}, err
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
		Description: "A PKCS #12 keystore with one key (.p12, .pfx, or a keystore from Android Studio or keytool) and its password, or a PEM file with the private key and its certificate. Every stored app is signed again. Devices that are already set up only accept updates signed with their old key, so they have to be set up again."},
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
		Summary: "Replace the signing key with a new one the server makes (administrators)", Description: "Like providing a key, this means setting up devices again."},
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
