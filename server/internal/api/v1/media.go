package v1

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/entity"
)

// LiveInput is one remote-control action. Coordinates are fractions of the frame.
type LiveInput struct {
	Kind       string  `json:"kind" enum:"tap,long_press,swipe,back,home,recents,notifications"`
	X          float64 `json:"x,omitempty" minimum:"0" maximum:"1"`
	Y          float64 `json:"y,omitempty" minimum:"0" maximum:"1"`
	X2         float64 `json:"x2,omitempty" minimum:"0" maximum:"1"`
	Y2         float64 `json:"y2,omitempty" minimum:"0" maximum:"1"`
	DurationMs int     `json:"durationMs,omitempty" minimum:"0" maximum:"5000"`
}

// WireGuard is a device's tunnel. The configuration holds a private key, so it
// is stored sealed and never sent back.
type WireGuard struct {
	Configured bool   `json:"configured"`
	UpdatedAt  string `json:"updatedAt,omitempty"`
}

// device checks a permission on a device the caller can see.
func (d *Deps) device(ctx context.Context, perm, id string) (*auth.Principal, error) {
	p := auth.FromContext(ctx)
	if err := auth.Require(p, perm); err != nil {
		return nil, crud.Err(err)
	}
	if err := d.canSeeDevice(ctx, p, id); err != nil {
		return nil, crud.Err(err)
	}
	return p, nil
}

func registerMedia(api huma.API, d *Deps) {
	tags := []string{"Devices"}
	huma.Register(api, huma.Operation{OperationID: "list-screenshots", Method: http.MethodGet, Path: Prefix + "/devices/{id}/screenshots", Tags: tags, Summary: "A device's screenshots, newest first"},
		func(ctx context.Context, in *idPath) (*struct{ Body []devices.Screenshot }, error) {
			if _, err := d.device(ctx, "devices.screen", in.ID); err != nil {
				return nil, err
			}
			l, err := d.Devices.Screenshots(ctx, in.ID, 100)
			return &struct{ Body []devices.Screenshot }{l}, err
		})
	huma.Register(api, huma.Operation{OperationID: "get-screenshot", Method: http.MethodGet, Path: Prefix + "/screenshots/{id}", Tags: tags, Summary: "A screenshot image", Responses: imageResponse("image/jpeg", "image/png")},
		func(ctx context.Context, in *idPath) (*Image, error) {
			sh, b, err := d.Devices.ScreenshotImage(ctx, d.Cfg.DataDir, in.ID)
			if errors.Is(err, devices.ErrNotFound) {
				return nil, huma.Error404NotFound("not found")
			}
			if err != nil {
				return nil, err
			}
			if _, err := d.device(ctx, "devices.screen", sh.DeviceID); err != nil {
				return nil, err
			}
			d.Audit(ctx, "screenshot.viewed", "screenshot/"+sh.ID, nil)
			return &Image{ContentType: sh.ContentType, CacheControl: "private, max-age=3600", Body: b}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "delete-screenshot", Method: http.MethodDelete, Path: Prefix + "/screenshots/{id}", Tags: tags, Summary: "Delete a screenshot", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *idPath) (*struct{}, error) {
			sh, _, err := d.Devices.ScreenshotImage(ctx, d.Cfg.DataDir, in.ID)
			if errors.Is(err, devices.ErrNotFound) {
				return nil, huma.Error404NotFound("not found")
			}
			if err != nil {
				return nil, err
			}
			if _, err := d.device(ctx, "screenshots.delete", sh.DeviceID); err != nil {
				return nil, err
			}
			if err := d.Devices.DeleteScreenshot(ctx, d.Cfg.DataDir, in.ID); err != nil {
				return nil, err
			}
			d.Audit(ctx, "screenshot.deleted", "screenshot/"+in.ID, nil)
			return nil, nil
		})

	huma.Register(api, huma.Operation{OperationID: "get-live-frame", Method: http.MethodGet, Path: Prefix + "/devices/{id}/live", Tags: tags,
		Summary: "The newest live-screen frame. Fetching keeps the share going; the device stops 30 s after the last fetch. 404 before the first frame", Responses: imageResponse("image/jpeg")},
		func(ctx context.Context, in *idPath) (*Image, error) {
			if _, err := d.device(ctx, "devices.screen", in.ID); err != nil {
				return nil, err
			}
			img := d.Live.View(in.ID, d.Now())
			if img == nil {
				return nil, huma.Error404NotFound("no frame yet")
			}
			return &Image{ContentType: "image/jpeg", CacheControl: "no-store", Body: img}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "live-input", Method: http.MethodPost, Path: Prefix + "/devices/{id}/live/input", Tags: tags,
		Summary: "Tap, swipe or press a button while the screen is shared with control on (sent live, never queued)", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body LiveInput
		}) (*struct{}, error) {
			if _, err := d.device(ctx, "devices.control", in.ID); err != nil {
				return nil, err
			}
			if !d.Live.Sharing(in.ID, d.Now()) {
				return nil, huma.Error409Conflict("the device is not sharing its screen")
			}
			if err := d.Hub.SendDevice(ctx, in.ID, "live_input", in.Body); err != nil {
				return nil, huma.Error409Conflict(err.Error())
			}
			return nil, nil
		})

	huma.Register(api, huma.Operation{OperationID: "list-device-apps", Method: http.MethodGet, Path: Prefix + "/devices/{id}/apps", Tags: tags, Summary: "Apps installed on a device"},
		func(ctx context.Context, in *idPath) (*struct{ Body []devices.InstalledApp }, error) {
			if _, err := d.device(ctx, "devices.view", in.ID); err != nil {
				return nil, err
			}
			l, err := d.Devices.Apps(ctx, in.ID)
			return &struct{ Body []devices.InstalledApp }{l}, err
		})
	huma.Register(api, huma.Operation{OperationID: "list-apps", Method: http.MethodGet, Path: Prefix + "/apps", Tags: tags, Summary: "Every app seen on any device, for pickers"},
		func(ctx context.Context, in *struct {
			OS string `query:"os" enum:"android,ios,windows,macos" doc:"Only apps on devices with this operating system"`
		}) (*struct{ Body []devices.CatalogApp }, error) {
			p := auth.FromContext(ctx)
			if p == nil || (!p.Can("policies.view") && !p.Can("devices.view")) {
				return nil, crud.Err(auth.ErrForbidden)
			}
			l, err := d.Devices.Catalog(ctx, in.OS)
			return &struct{ Body []devices.CatalogApp }{l}, err
		})
	huma.Register(api, huma.Operation{OperationID: "get-app-icon", Method: http.MethodGet, Path: Prefix + "/apps/{id}/icon", Tags: tags, Summary: "An app's icon", Responses: imageResponse("image/png")},
		func(ctx context.Context, in *idPath) (*Image, error) {
			if _, err := signedIn(ctx); err != nil {
				return nil, err
			}
			b, err := d.Devices.Icon(ctx, in.ID)
			if errors.Is(err, devices.ErrNotFound) {
				return nil, huma.Error404NotFound("no icon")
			}
			return &Image{ContentType: "image/png", CacheControl: "private, max-age=86400", Body: b}, err
		})

	readWG := func(ctx context.Context, id string) (*struct{ Body WireGuard }, error) {
		var w WireGuard
		err := d.DB.QueryRowContext(ctx, `SELECT coalesce(length(wireguard_sealed), 0) > 0, updated_at FROM device_network WHERE device_id = ?`, id).Scan(&w.Configured, &w.UpdatedAt)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		return &struct{ Body WireGuard }{w}, nil
	}
	huma.Register(api, huma.Operation{OperationID: "get-device-wireguard", Method: http.MethodGet, Path: Prefix + "/devices/{id}/wireguard", Tags: tags, Summary: "Whether a WireGuard tunnel is set for a device"},
		func(ctx context.Context, in *idPath) (*struct{ Body WireGuard }, error) {
			if _, err := d.device(ctx, "devices.view", in.ID); err != nil {
				return nil, err
			}
			return readWG(ctx, in.ID)
		})
	huma.Register(api, huma.Operation{OperationID: "set-device-wireguard", Method: http.MethodPut, Path: Prefix + "/devices/{id}/wireguard", Tags: tags, Summary: "Set a device's WireGuard tunnel (wg-quick text; empty removes it). Used when its policy sets network filtering to WireGuard"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body struct {
				Config string `json:"config" maxLength:"16000"`
			}
		}) (*struct{ Body WireGuard }, error) {
			if _, err := d.device(ctx, "devices.edit", in.ID); err != nil {
				return nil, err
			}
			var sealed []byte
			if c := strings.TrimSpace(in.Body.Config); c != "" {
				if !strings.Contains(c, "[Interface]") || !strings.Contains(c, "[Peer]") {
					return nil, unprocessable("a WireGuard configuration has an [Interface] and a [Peer] section")
				}
				sealed = d.Sealer.Seal([]byte(c + "\n"))
			}
			if _, err := d.DB.ExecContext(ctx, `INSERT INTO device_network (device_id, wireguard_sealed, updated_at) VALUES (?, ?, ?)
				ON CONFLICT (device_id) DO UPDATE SET wireguard_sealed = excluded.wireguard_sealed, updated_at = excluded.updated_at`, in.ID, sealed, entity.Timestamp(d.Now())); err != nil {
				return nil, crud.Err(err)
			}
			d.Audit(ctx, "device.wireguard_set", "device/"+in.ID, map[string]bool{"configured": sealed != nil})
			d.Changed(ctx, "device", in.ID)
			return readWG(ctx, in.ID)
		})
}
