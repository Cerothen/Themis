package v1

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/live"
)

// liveWait is how long a request for the next live frame stays open. A waiting request also keeps
// the share going, so it is well under live.Idle.
const liveWait = 10 * time.Second

// LiveFrame is a picture with its number.
type LiveFrame struct {
	Status       int
	ContentType  string `header:"Content-Type"`
	CacheControl string `header:"Cache-Control"`
	Frame        string `header:"X-Frame"`
	Body         []byte
}

// AppIcon is a picture, or nothing with status 204.
type AppIcon struct {
	Status       int
	ContentType  string `header:"Content-Type"`
	CacheControl string `header:"Cache-Control"`
	Body         []byte
}

// LiveInput is one remote-control action. Coordinates are fractions of the frame.
type LiveInput struct {
	Kind       string  `json:"kind" enum:"tap,long_press,swipe,scroll,back,home,recents,notifications,text,key"`
	X          float64 `json:"x,omitempty" minimum:"0" maximum:"1"`
	Y          float64 `json:"y,omitempty" minimum:"0" maximum:"1"`
	X2         float64 `json:"x2,omitempty" minimum:"0" maximum:"1"`
	Y2         float64 `json:"y2,omitempty" minimum:"0" maximum:"1"`
	DurationMs int     `json:"durationMs,omitempty" minimum:"0" maximum:"5000"`
	Notches    int     `json:"notches,omitempty" minimum:"-20" maximum:"20" doc:"With kind scroll: steps of a mouse wheel at x and y, more than 0 for further down the page"`
	// Text goes in where the cursor is.
	Text string   `json:"text,omitempty" maxLength:"4000" doc:"With kind text: what to type where the cursor is"`
	Key  string   `json:"key,omitempty" enum:"enter,tab,escape,backspace,delete,insert,up,down,left,right,home,end,page_up,page_down,space,win,f1,f2,f3,f4,f5,f6,f7,f8,f9,f10,f11,f12,a,b,c,d,e,f,g,h,i,j,k,l,m,n,o,p,q,r,s,t,u,v,w,x,y,z,0,1,2,3,4,5,6,7,8,9" doc:"With kind key: the key to press"`
	Mods []string `json:"mods,omitempty" maxItems:"4" enum:"ctrl,alt,shift,win" doc:"Keys held down meanwhile. Control, Alt and Delete together work on Windows"`
}

// Resolve refuses text without words and a key without a name.
func (i *LiveInput) Resolve(_ huma.Context, prefix *huma.PathBuffer) []error {
	if i.Kind == "text" && i.Text == "" {
		return []error{&huma.ErrorDetail{Location: prefix.With("text"), Message: "text is missing"}}
	}
	if i.Kind == "key" && i.Key == "" {
		return []error{&huma.ErrorDetail{Location: prefix.With("key"), Message: "key is missing"}}
	}
	return nil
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
	if err := d.mayDevice(ctx, p, perm, id); err != nil {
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
		Summary: "The newest live-screen frame, its number in the header X-Frame. Fetching keeps the share going; the device stops 30 s after the last fetch. 404 before the first frame; when waiting, 204 if none came in time", Responses: imageResponse("image/jpeg")},
		func(ctx context.Context, in *struct {
			ID    string `path:"id"`
			After int64  `query:"after" minimum:"0" doc:"The number of the last frame you have; 0 for none"`
			Wait  bool   `query:"wait" doc:"Wait up to 10 seconds for a frame other than the one in after"`
		}) (*LiveFrame, error) {
			if _, err := d.device(ctx, "devices.screen", in.ID); err != nil {
				return nil, err
			}
			use, err := d.Devices.InUse(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			var img []byte
			var seq int64
			if in.Wait {
				ctx, cancel := context.WithTimeout(ctx, liveWait)
				defer cancel()
				if img, seq = d.Live.Next(ctx, use, in.After, d.Now); img == nil {
					return &LiveFrame{Status: http.StatusNoContent, CacheControl: "no-store"}, nil
				}
			} else {
				img, seq = d.Live.View(use, d.Now())
			}
			if img == nil {
				return nil, huma.Error404NotFound("no frame yet")
			}
			return &LiveFrame{Status: http.StatusOK, ContentType: "image/jpeg", CacheControl: "no-store", Frame: strconv.FormatInt(seq, 10), Body: img}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "live-input", Method: http.MethodPost, Path: Prefix + "/devices/{id}/live/input", Tags: tags,
		Summary: "Tap, swipe, type or press a key while the screen is shared with control on (sent live, never queued)", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body LiveInput
		}) (*struct{}, error) {
			if _, err := d.device(ctx, "devices.control", in.ID); err != nil {
				return nil, err
			}
			if user, held, _ := d.Rooms.Control(in.ID); held && user != auth.FromContext(ctx).UserID {
				return nil, huma.Error409Conflict(live.ErrInControl.Error())
			}
			return nil, d.sendInput(ctx, in.ID, in.Body)
		})

	huma.Register(api, huma.Operation{OperationID: "list-device-apps", Method: http.MethodGet, Path: Prefix + "/devices/{id}/apps", Tags: tags, Summary: "Apps installed on a device, for the user account on its screen"},
		func(ctx context.Context, in *idPath) (*struct{ Body []devices.InstalledApp }, error) {
			if _, err := d.device(ctx, "devices.view", in.ID); err != nil {
				return nil, err
			}
			use, err := d.Devices.InUse(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			l, err := d.Devices.Apps(ctx, use)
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
	huma.Register(api, huma.Operation{OperationID: "get-app-icon", Method: http.MethodGet, Path: Prefix + "/apps/{id}/icon", Tags: tags, Summary: "An app's icon; 204 when there is none", Responses: imageResponse("image/png")},
		func(ctx context.Context, in *idPath) (*AppIcon, error) {
			if _, err := signedIn(ctx); err != nil {
				return nil, err
			}
			b, err := d.Devices.Icon(ctx, in.ID)
			if errors.Is(err, devices.ErrNotFound) {
				// Pages ask for the icon of every app they list; a 404 for each would look like an attack.
				return &AppIcon{Status: http.StatusNoContent, CacheControl: "private, max-age=3600"}, nil
			}
			return &AppIcon{Status: http.StatusOK, ContentType: "image/png", CacheControl: "private, max-age=86400", Body: b}, err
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
