package v1

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/devlog"
)

func registerLogs(api huma.API, d *Deps) {
	huma.Register(api, huma.Operation{OperationID: "get-device-logs", Method: http.MethodGet, Path: Prefix + "/devices/{id}/logs", Tags: []string{"Devices"},
		Summary: "The agent's own log, from devices on a debug build. Send the start_logs command first; fetching keeps the device sending, and it stops 30 s after the last fetch"},
		func(ctx context.Context, in *struct {
			ID    string `path:"id"`
			Epoch int64  `query:"epoch"`
			After int64  `query:"after"`
		}) (*struct{ Body devlog.Page }, error) {
			if _, err := d.device(ctx, "devices.logs", in.ID); err != nil {
				return nil, err
			}
			if err := d.debugBuild(ctx, in.ID); err != nil {
				return nil, err
			}
			use, err := d.Devices.InUse(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return &struct{ Body devlog.Page }{d.Logs.View(use, in.Epoch, in.After, d.Now())}, nil
		})
}

// debugBuild refuses a device whose app is not a debug build: those keep no log.
func (d *Deps) debugBuild(ctx context.Context, id string) error {
	dev, err := d.Devices.Get(ctx, id)
	if err != nil {
		return huma.Error404NotFound("not found")
	}
	if !dev.DebugBuild {
		return huma.Error409Conflict("not_debug_build")
	}
	return nil
}
