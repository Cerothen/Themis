package device

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/appfiles"
	"github.com/Cerothen/themis/server/internal/terminal"
)

func registerInstalls(api huma.API, d *Deps, tags []string) {
	huma.Register(api, huma.Operation{OperationID: "device-app-file", Method: http.MethodGet, Path: Prefix + "/app-files/{id}", Tags: tags, Summary: "Download an installer that an install_app command for this device names; check its SHA-256",
		Responses: map[string]*huma.Response{"200": {Description: "The file", Content: map[string]*huma.MediaType{"application/octet-stream": {}}}}},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*huma.StreamResponse, error) {
			dev, err := need(ctx)
			if err != nil {
				return nil, err
			}
			var n int
			if err := d.DB.QueryRowContext(ctx, `SELECT count(*) FROM device_command WHERE device_id = ? AND kind = 'install_app' AND status IN ('queued', 'delivered') AND json_extract(payload_json, '$.id') = ?`, dev, in.ID).Scan(&n); err != nil {
				return nil, err
			}
			if n == 0 {
				return nil, huma.Error404NotFound("not found")
			}
			f, err := d.AppFiles.Get(ctx, in.ID)
			if errors.Is(err, appfiles.ErrNotFound) {
				return nil, huma.Error404NotFound("not found")
			}
			if err != nil {
				return nil, err
			}
			return sendFile(d.AppFiles.Path(f.ID), "application/octet-stream")
		})

	gone := func(err error) error {
		if errors.Is(err, terminal.ErrGone) {
			return huma.Error404NotFound(err.Error())
		}
		return err
	}
	huma.Register(api, huma.Operation{OperationID: "device-terminal-input", Method: http.MethodGet, Path: Prefix + "/terminals/{id}/input", Tags: tags,
		Summary: "What a parent typed after a position; waits up to 20 s. Asking for a position confirms everything before it"},
		func(ctx context.Context, in *struct {
			ID    string `path:"id"`
			After int64  `query:"after"`
			Cols  int    `query:"cols" doc:"The size the shell has now; a different one is answered at once"`
			Rows  int    `query:"rows"`
		}) (*struct{ Body terminal.Input }, error) {
			dev, err := need(ctx)
			if err != nil {
				return nil, err
			}
			i, err := d.Terminals.Read(ctx, in.ID, dev, in.After, in.Cols, in.Rows)
			return &struct{ Body terminal.Input }{i}, gone(err)
		})
	huma.Register(api, huma.Operation{OperationID: "device-terminal-output", Method: http.MethodPost, Path: Prefix + "/terminals/{id}/output", Tags: tags, Summary: "Send what the shell shows; end it when keepOpen is false", MaxBodyBytes: 2 << 20},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body struct {
				Data  []byte `json:"data,omitempty"`
				Line  bool   `json:"line,omitempty" doc:"The shell takes whole lines and doesn't echo them"`
				Ended bool   `json:"ended,omitempty"`
				Why   string `json:"why,omitempty" maxLength:"500" doc:"Why it ended, when it wasn't the shell itself"`
				Rights string `json:"rights,omitempty" enum:"app,adb,root" doc:"Android: what the shell may do. Sent once, when it opens"`
			}
		}) (*struct {
			Body struct {
				KeepOpen bool `json:"keepOpen"`
			}
		}, error) {
			dev, err := need(ctx)
			if err != nil {
				return nil, err
			}
			keep, err := d.Terminals.Show(in.ID, dev, in.Body.Data, in.Body.Line, in.Body.Ended, in.Body.Why, in.Body.Rights)
			if err != nil {
				return nil, gone(err)
			}
			out := &struct {
				Body struct {
					KeepOpen bool `json:"keepOpen"`
				}
			}{}
			out.Body.KeepOpen = keep
			return out, nil
		})
}
