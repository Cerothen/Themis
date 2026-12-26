package v1

import (
	"cmp"
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/terminal"
)

// TerminalSize is the window in characters.
type TerminalSize struct {
	Cols int `json:"cols" minimum:"10" maximum:"500"`
	Rows int `json:"rows" minimum:"2" maximum:"300"`
}

func registerTerminal(api huma.API, d *Deps) {
	tags := []string{"Terminal"}
	gone := func(err error) error {
		if errors.Is(err, terminal.ErrGone) {
			return huma.Error404NotFound(err.Error())
		}
		return err
	}
	// mine checks the permission for the session's device each time: it may be gone since it was opened.
	mine := func(ctx context.Context, id string) (*auth.Principal, error) {
		p := auth.FromContext(ctx)
		if err := auth.Require(p, "devices.terminal"); err != nil {
			return nil, crud.Err(err)
		}
		dev, err := d.Terminals.Device(id, p.UserID)
		if err != nil {
			return nil, gone(err)
		}
		return d.device(ctx, "devices.terminal", dev)
	}
	type TermPath struct {
		ID string `path:"id"`
	}
	huma.Register(api, huma.Operation{OperationID: "open-terminal", Method: http.MethodPost, Path: Prefix + "/devices/{id}/terminal", Tags: tags,
		Summary: "Open a shell on a device. Only the user who opened it can use it; it ends a minute after its output was last fetched", DefaultStatus: http.StatusCreated},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body struct {
				TerminalSize
				Elevate bool `json:"elevate,omitempty" doc:"Android: a shell with the rights of adb, also while the rules block USB debugging. The session ends with a reason when there is none"`
			}
		}) (*struct {
			Body struct {
				ID string `json:"id"`
			}
		}, error) {
			p, err := d.device(ctx, "devices.terminal", in.ID)
			if err != nil {
				return nil, err
			}
			brand, err := d.branding(ctx)
			if err != nil {
				return nil, err
			}
			var name string
			if err := d.DB.QueryRowContext(ctx, `SELECT name FROM device WHERE id = ?`, in.ID).Scan(&name); err != nil {
				return nil, err
			}
			id := d.Terminals.Open(in.ID, p.UserID, in.Body.Cols, in.Body.Rows)
			if _, err := d.send(ctx, in.ID, "start_terminal", map[string]any{"terminalId": id, "prompt": terminal.Prompt(cmp.Or(brand.ShortName, brand.Name), name), "elevate": in.Body.Elevate}, p.UserID); err != nil {
				_, _ = d.Terminals.Close(id, p.UserID)
				return nil, err
			}
			details := map[string]string{"terminal": id}
			if in.Body.Elevate {
				details["rights"] = "adb"
			}
			d.Audit(ctx, "device.terminal_opened", "device/"+in.ID, details)
			out := &struct {
				Body struct {
					ID string `json:"id"`
				}
			}{}
			out.Body.ID = id
			return out, nil
		})
	huma.Register(api, huma.Operation{OperationID: "terminal-output", Method: http.MethodGet, Path: Prefix + "/terminals/{id}/output", Tags: tags, Summary: "What the shell showed after a position; waits up to 20 s for something new"},
		func(ctx context.Context, in *struct {
			TermPath
			After int64 `query:"after"`
		}) (*struct{ Body terminal.Output }, error) {
			p, err := mine(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			o, err := d.Terminals.View(ctx, in.ID, p.UserID, in.After)
			return &struct{ Body terminal.Output }{o}, gone(err)
		})
	huma.Register(api, huma.Operation{OperationID: "terminal-input", Method: http.MethodPost, Path: Prefix + "/terminals/{id}/input", Tags: tags, Summary: "Type into the shell, or tell it a new window size", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *struct {
			TermPath
			Body struct {
				Data []byte        `json:"data,omitempty" maxLength:"100000" doc:"Base64 of the bytes"`
				Size *TerminalSize `json:"size,omitempty"`
			}
		}) (*struct{}, error) {
			p, err := mine(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			var size TerminalSize
			if in.Body.Size != nil {
				size = *in.Body.Size
			}
			return nil, gone(d.Terminals.Type(in.ID, p.UserID, in.Body.Data, size.Cols, size.Rows))
		})
	huma.Register(api, huma.Operation{OperationID: "close-terminal", Method: http.MethodDelete, Path: Prefix + "/terminals/{id}", Tags: tags, Summary: "End the shell", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *TermPath) (*struct{}, error) {
			p, err := mine(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			dev, err := d.Terminals.Close(in.ID, p.UserID)
			if err != nil {
				return nil, gone(err)
			}
			d.Audit(ctx, "device.terminal_closed", "device/"+dev, map[string]string{"terminal": in.ID})
			return nil, nil
		})
}
