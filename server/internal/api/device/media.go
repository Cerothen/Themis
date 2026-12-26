package device

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/agents"
	v1 "github.com/Cerothen/themis/server/internal/api/v1"
	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/games"
)

// LiveResult tells the device whether to go on sharing.
type LiveResult struct {
	KeepSharing bool `json:"keepSharing"`
	Socket      bool `json:"socket" doc:"The next pictures can go over the WebSocket, each as a binary message that is answered with live_ack"`
	Tiles       bool `json:"tiles" doc:"The next pictures can hold only what changed"`
	Whole       bool `json:"whole,omitempty" doc:"The next picture has to be a whole one"`
}

// LogsResult tells the device whether anyone still reads its log.
type LogsResult struct {
	KeepSending bool `json:"keepSending"`
}

// sendFile streams a file.
func sendFile(path, contentType string) (*huma.StreamResponse, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, huma.Error404NotFound("the file is missing")
	}
	return &huma.StreamResponse{Body: func(hc huma.Context) {
		if fi, err := f.Stat(); err == nil {
			hc.SetHeader("Content-Length", strconv.FormatInt(fi.Size(), 10))
		}
		hc.SetHeader("Content-Type", contentType)
		if b, ok := hc.BodyWriter().(*bufferedWriter); ok {
			b.file = f // Middleware signs, sends and closes it
			return
		}
		defer f.Close()
		_, _ = io.Copy(hc.BodyWriter(), f)
	}}, nil
}

func registerMedia(api huma.API, d *Deps, tags []string) {
	binary := func(ct string) map[string]*huma.Response {
		return map[string]*huma.Response{"200": {Description: "The file", Content: map[string]*huma.MediaType{ct: {}}}}
	}
	huma.Register(api, huma.Operation{OperationID: "device-child-avatar", Method: http.MethodGet, Path: Prefix + "/children/{id}/avatar", Tags: tags, Summary: "Profile picture of a child on this device", Responses: binary("image/png")},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*v1.Image, error) {
			if _, err := ownChild(ctx, d, in.ID); err != nil {
				return nil, err
			}
			return d.Avatar(ctx, in.ID)
		})
	huma.Register(api, huma.Operation{OperationID: "device-logo", Method: http.MethodGet, Path: Prefix + "/logo", Tags: tags, Summary: "The logo this server shows in place of the product's own", Responses: binary("image/png")},
		func(ctx context.Context, _ *struct{}) (*v1.Image, error) { return d.BrandPicture(ctx, "logo") })
	huma.Register(api, huma.Operation{OperationID: "device-branding-picture", Method: http.MethodGet, Path: Prefix + "/branding/{kind}", Tags: tags, Summary: "A picture this server shows in place of the product's own", Responses: map[string]*huma.Response{"200": {Description: "The file", Content: map[string]*huma.MediaType{"image/png": {}, "image/jpeg": {}}}}},
		func(ctx context.Context, in *struct {
			Kind string `path:"kind" enum:"logo,wordmark,background"`
		}) (*v1.Image, error) {
			return d.BrandPicture(ctx, in.Kind)
		})
	huma.Register(api, huma.Operation{OperationID: "device-screenshot", Method: http.MethodPost, Path: Prefix + "/screenshots", Tags: tags, Summary: "Upload the screenshot a command asked for", DefaultStatus: http.StatusCreated, MaxBodyBytes: devices.MaxScreenshotSize},
		func(ctx context.Context, in *struct {
			Command     string `query:"command"`
			ContentType string `header:"Content-Type"`
			RawBody     []byte `contentType:"image/jpeg"`
		}) (*struct{ Body devices.Screenshot }, error) {
			dev, err := need(ctx)
			if err != nil {
				return nil, err
			}
			if (in.ContentType != "image/jpeg" && in.ContentType != "image/png") || len(in.RawBody) == 0 {
				return nil, huma.Error422UnprocessableEntity("send image/jpeg or image/png")
			}
			sh, err := d.Devices.SaveScreenshot(ctx, d.Cfg.DataDir, dev, in.Command, in.ContentType, in.RawBody)
			if err != nil {
				return nil, err
			}
			if d.Hub != nil {
				d.Hub.EventDevice("screenshot.created", map[string]string{"id": sh.ID, "deviceId": sh.DeviceID}, dev)
			}
			return &struct{ Body devices.Screenshot }{*sh}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "device-live-frame", Method: http.MethodPost, Path: Prefix + "/live/frame", Tags: tags, Summary: "Send one live-screen frame, as JPEG or as the parts that changed since the last; stop when keepSharing is false", MaxBodyBytes: devices.MaxScreenshotSize},
		func(ctx context.Context, in *struct {
			RawBody []byte `contentType:"image/jpeg"`
		}) (*struct{ Body LiveResult }, error) {
			dev, err := need(ctx)
			if err != nil {
				return nil, err
			}
			if len(in.RawBody) == 0 {
				return nil, huma.Error422UnprocessableEntity("empty image")
			}
			keep, whole := d.PutFrame(dev, in.RawBody)
			return &struct{ Body LiveResult }{LiveResult{KeepSharing: keep, Socket: d.Hub != nil, Tiles: true, Whole: whole}}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "device-live-stopped", Method: http.MethodDelete, Path: Prefix + "/live/frame", Tags: tags, Summary: "Live sharing stopped", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, _ *struct{}) (*struct{}, error) {
			dev, err := need(ctx)
			if err != nil {
				return nil, err
			}
			d.Live.Stop(dev)
			if d.Hub != nil {
				d.Hub.EventDevice("live.stopped", map[string]string{"deviceId": dev}, dev)
			}
			return nil, nil
		})

	huma.Register(api, huma.Operation{OperationID: "device-logs", Method: http.MethodPost, Path: Prefix + "/logs", Tags: tags, Summary: "Send log lines (debug builds only); stop when keepSending is false", MaxBodyBytes: 4 << 20},
		func(ctx context.Context, in *struct {
			Body struct {
				Restart bool     `json:"restart,omitempty" doc:"These are the first lines of the whole log"`
				Lines   []string `json:"lines" maxItems:"5000"`
			}
		}) (*struct{ Body LogsResult }, error) {
			dev, err := need(ctx)
			if err != nil {
				return nil, err
			}
			got, err := d.Devices.Get(ctx, dev)
			if err != nil {
				return nil, err
			}
			if !got.DebugBuild {
				return nil, huma.Error409Conflict("not_debug_build")
			}
			return &struct{ Body LogsResult }{LogsResult{d.Logs.Put(dev, in.Body.Lines, in.Body.Restart, d.Now())}}, nil
		})

	// The agent package this device's system should run.
	huma.Register(api, huma.Operation{OperationID: "device-latest-app", Method: http.MethodGet, Path: Prefix + "/app/latest", Tags: tags, Summary: "The agent package this server offers for the device; 404 when there is none, or when the device runs an Android app this server didn't give out"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body agents.Package }, error) {
			p, _, err := latest(ctx, d)
			if err != nil {
				return nil, err
			}
			return &struct{ Body agents.Package }{*p}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "device-download-app", Method: http.MethodGet, Path: Prefix + "/app/package", Tags: tags, Summary: "Download that package (check its SHA-256)", Responses: binary("application/octet-stream")},
		func(ctx context.Context, _ *struct{}) (*huma.StreamResponse, error) {
			_, file, err := latest(ctx, d)
			if err != nil {
				return nil, err
			}
			return sendFile(file, "application/octet-stream")
		})

	huma.Register(api, huma.Operation{OperationID: "device-custom-game", Method: http.MethodGet, Path: Prefix + "/custom-games/{id}/versions/{version}/package", Tags: tags, Summary: "Download a game package; check its SHA-256 before unpacking", Responses: binary("application/x-tar")},
		func(ctx context.Context, in *v1.GameVersionPath) (*huma.StreamResponse, error) {
			if _, err := need(ctx); err != nil {
				return nil, err
			}
			v, err := d.Games.Version(ctx, in.ID, in.Version)
			if err != nil {
				return nil, v1.GameErr(err)
			}
			return sendFile(d.Games.Path(v.PackageHash), "application/x-tar")
		})
	huma.Register(api, huma.Operation{OperationID: "device-custom-game-preview", Method: http.MethodGet, Path: Prefix + "/custom-games/{id}/preview", Tags: tags, Summary: "The picture of a game (480 x 360 JPEG)", Responses: binary("image/jpeg")},
		func(ctx context.Context, in *struct {
			ID string `path:"id" maxLength:"64"`
		}) (*v1.Image, error) {
			if _, err := need(ctx); err != nil {
				return nil, err
			}
			return d.GamePreview(ctx, in.ID)
		})
	huma.Register(api, huma.Operation{OperationID: "device-custom-game-sessions", Method: http.MethodPost, Path: Prefix + "/custom-games/sessions", Tags: tags, Summary: "Upload played rounds (a repeated id is ignored)"},
		func(ctx context.Context, in *struct {
			Body struct {
				Sessions []games.Session `json:"sessions" maxItems:"500"`
				Revoked  []string        `json:"revoked,omitempty" maxItems:"1000" doc:"Rounds, in this upload or an earlier one, that the child only clicked through"`
			}
		}) (*struct{ Body EventsResult }, error) {
			dev, err := need(ctx)
			if err != nil {
				return nil, err
			}
			kids, err := childrenOf(ctx, d.DB, dev)
			if err != nil {
				return nil, err
			}
			keep := in.Body.Sessions[:0]
			total := len(in.Body.Sessions)
			for _, s := range in.Body.Sessions {
				if _, ok := kids[s.ChildID]; ok {
					keep = append(keep, s)
				}
			}
			n, err := d.Games.Record(ctx, dev, keep)
			if err == nil && len(in.Body.Revoked) > 0 {
				err = d.Games.Revoke(ctx, dev, in.Body.Revoked)
			}
			return &struct{ Body EventsResult }{EventsResult{Accepted: n, Rejected: total - n}}, err
		})
	type stateIn struct {
		ID    string `path:"id" maxLength:"64"`
		Child string `query:"childId" required:"true"`
	}
	huma.Register(api, huma.Operation{OperationID: "device-get-game-state", Method: http.MethodGet, Path: Prefix + "/custom-games/{id}/state", Tags: tags, Summary: "A child's saved progress in a game; an empty one from 1970 when there is none"},
		func(ctx context.Context, in *stateIn) (*struct{ Body games.SavedState }, error) {
			if _, err := ownChild(ctx, d, in.Child); err != nil {
				return nil, err
			}
			st, err := d.Games.State(ctx, in.Child, in.ID)
			if errors.Is(err, games.ErrNotFound) {
				// Not an error: apps ask for every game at once, and so many refusals look like an attack
				// to a guard in front of the server.
				return &struct{ Body games.SavedState }{games.SavedState{State: "{}", UpdatedAt: "1970-01-01T00:00:00.000Z"}}, nil
			}
			if err != nil {
				return nil, v1.GameErr(err)
			}
			return &struct{ Body games.SavedState }{*st}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "device-list-game-states", Method: http.MethodGet, Path: Prefix + "/custom-games/states", Tags: tags, Summary: "A child's saved progress in every game that has some"},
		func(ctx context.Context, in *struct {
			Child string `query:"childId" required:"true"`
		}) (*struct{ Body []games.GameState }, error) {
			if _, err := ownChild(ctx, d, in.Child); err != nil {
				return nil, err
			}
			l, err := d.Games.States(ctx, in.Child)
			return &struct{ Body []games.GameState }{l}, err
		})
	huma.Register(api, huma.Operation{OperationID: "device-put-game-state", Method: http.MethodPut, Path: Prefix + "/custom-games/{id}/state", Tags: tags, Summary: "Save a child's progress in a game (the newest save wins)", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *struct {
			ID    string `path:"id" maxLength:"64"`
			Child string `query:"childId" required:"true"`
			Body  games.SavedState
		}) (*struct{}, error) {
			dev, err := ownChild(ctx, d, in.Child)
			if err != nil {
				return nil, err
			}
			return nil, v1.GameErr(d.Games.SetState(ctx, dev, in.Child, in.ID, in.Body))
		})
}

// latest is the default package for the calling device's system.
func latest(ctx context.Context, d *Deps) (*agents.Package, string, error) {
	dev, err := need(ctx)
	if err != nil {
		return nil, "", err
	}
	var osName, pkg string
	var sdk int
	if err := d.DB.QueryRowContext(ctx, `SELECT os, package_name, sdk FROM device WHERE id = ?`, dev).Scan(&osName, &pkg, &sdk); err != nil {
		return nil, "", err
	}
	p, file, err := d.Agents.ForDevice(ctx, osName, pkg, sdk)
	if errors.Is(err, agents.ErrNotFound) {
		return nil, "", huma.Error404NotFound("there is no app package for this device")
	}
	return p, file, err
}
