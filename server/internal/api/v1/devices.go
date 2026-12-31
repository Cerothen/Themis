package v1

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/agents"
	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/wake"
)

// commandPermission is the permission each command kind needs.
var commandPermission = map[string]string{
	"lock": "devices.command", "sync": "devices.command", "pause_restrictions": "devices.command", "resume_restrictions": "devices.command",
	"unlock_screen": "devices.command", "ring": "devices.command", "stop_ring": "devices.command", "locate": "devices.command", "set_volume": "devices.command", "find_nearby": "devices.command",
	"message": "devices.command", "uninstall_app": "devices.command", "update_app": "devices.command",
	"suspend_app": "devices.command", "unsuspend_app": "devices.command", "set_lock_password": "devices.command",
	"screenshot": "devices.screen", "start_live_share": "devices.screen", "stop_live_share": "devices.screen",
	"start_logs": "devices.logs", "create_user": "devices.enroll", "switch_user": "devices.command", "remove_user": "devices.remove",
	"rotate_pin": "devices.pin", "offboard": "devices.remove", "wipe": "devices.erase",
	"file_list": "devices.files", "file_delete": "devices.files.write", "file_mkdir": "devices.files.write",
	"install_app": "devices.install", "package_list": "devices.view", "package_search": "devices.install", "package_update": "devices.install",
	"package_uninstall": "devices.install", "install_manager": "devices.install", "backup_app": "devices.install",
}

// adminOnlyCommands may only be sent by application administrators.
var adminOnlyCommands = map[string]bool{"set_lock_password": true}

// everyAccount are the commands for a whole device that each user account has to carry out itself.
var everyAccount = []string{"sync", "stop_ring", "stop_live_share", "pause_restrictions", "resume_restrictions", "message", "suspend_app", "unsuspend_app", "uninstall_app"}

// mainAccount are the commands that only the account the app was set up in can carry out. It can
// do so while another one is on the screen. All others go to the account on the screen.
var mainAccount = []string{"create_user", "remove_user", "switch_user", "update_app", "offboard", "wipe", "rotate_pin", "start_terminal"}

// needs is what an account must be able to do for a command, by the names in the capability matrix.
var needs = map[string]string{
	"live_control": "screen.remote_control", "lock": "blocking.lock_now", "locate": "device.location",
	"file_list": "files.browse", "file_get": "files.transfer", "file_put": "files.transfer", "file_delete": "files.delete", "file_mkdir": "files.browse",
}

// target picks the account of a device that a command goes to. It refuses with switch_user when
// the account on the screen can't do it and the main one could.
func (d *Deps) target(ctx context.Context, device, kind string, payload json.RawMessage) (string, error) {
	need := kind
	if kind == "start_live_share" {
		// Watching works everywhere, if need be after a tap on the device.
		var v struct{ Control bool }
		if _ = json.Unmarshal(payload, &v); v.Control {
			need = "live_control"
		}
	}
	if slices.Contains(everyAccount, kind) || slices.Contains(mainAccount, kind) {
		return device, nil
	}
	id, err := d.Devices.InUse(ctx, device)
	if errors.Is(err, devices.ErrNotFound) {
		return "", huma.Error404NotFound("not found")
	}
	if err != nil || id == device || needs[need] == "" {
		return id, err
	}
	can := map[string]bool{}
	for _, x := range []string{device, id} {
		dev, err := d.Devices.Get(ctx, x)
		if err != nil {
			return "", err
		}
		i := slices.IndexFunc(dev.Capabilities, func(c devices.Capability) bool { return c.Feature == needs[need] })
		can[x] = i < 0 || dev.Capabilities[i].Available
	}
	if !can[id] && can[device] {
		return "", huma.Error409Conflict("switch_user")
	}
	return id, nil
}

// status is a device as parents see it: one thing, whichever of its user accounts is in use.
func (d *Deps) status(ctx context.Context, id string) (*devices.Device, error) {
	dev, err := d.merged(ctx, id)
	if err == nil {
		dev.SetState(d.Now())
	}
	return dev, err
}

func (d *Deps) merged(ctx context.Context, id string) (*devices.Device, error) {
	get := func(id string) (*devices.Device, error) {
		dev, err := d.Devices.Get(ctx, id)
		if err == nil {
			dev.SetConnection(d.Hub != nil && d.Hub.Online(id), d.Now())
		}
		return dev, err
	}
	dev, err := get(id)
	if err != nil {
		return nil, err
	}
	accounts, err := d.Devices.UserDevices(ctx, id)
	if err != nil || len(accounts) == 0 {
		return dev, err
	}
	in, err := d.Devices.InUse(ctx, id)
	if err != nil {
		return nil, err
	}
	dev.InUse = &devices.AccountInUse{DeviceID: in, Main: in == id}
	if in == id {
		return dev, nil
	}
	if dev.InUse.Name, err = d.Devices.AccountName(ctx, in); err != nil {
		return nil, err
	}
	u, err := get(in)
	if err != nil {
		return nil, err
	}
	dev.Merge(u)
	return dev, nil
}

// tellAccounts passes a command for a device on to the user accounts on it.
func (d *Deps) tellAccounts(ctx context.Context, device string, c CommandRequest, by string) error {
	if !slices.Contains(everyAccount, c.Kind) {
		return nil
	}
	ids, err := d.Devices.UserDevices(ctx, device)
	if err != nil {
		return err
	}
	if c.Kind == "pause_restrictions" {
		// An account that is opened later must not start a pause of its own.
		var v map[string]any
		_ = json.Unmarshal(c.Payload, &v)
		if m, ok := v["minutes"].(float64); ok {
			v["until"] = d.Now().Add(time.Duration(m * float64(time.Minute))).UnixMilli()
			c.Payload, _ = json.Marshal(v)
		}
	}
	for _, id := range ids {
		cmd, err := d.enqueue(ctx, id, c.Kind, c.Payload, by)
		if err != nil {
			return err
		}
		if d.Hub != nil {
			d.Hub.Deliver(context.WithoutCancel(ctx), cmd)
		}
	}
	return nil
}

// EnrollmentRequest prepares a new device.
type EnrollmentRequest struct {
	OS     string          `json:"os" enum:"android,ios,windows,macos"`
	Preset json.RawMessage `json:"preset,omitempty" doc:"Handed to the device at enrolment (e.g. childId, controlType)"`
	Device string          `json:"deviceId,omitempty" maxLength:"64" doc:"Set this device up again instead of adding one: it keeps its name, settings, PIN and history, and the app it had can't sign in any more. Also needs devices.remove for it"`
}

// EnrollmentTicket is shown once, as a QR code and as text.
type EnrollmentTicket struct {
	devices.Enrollment
	ServerURL     string `json:"serverUrl"`
	CAFingerprint string `json:"caFingerprint" doc:"The device pins this CA"`
	QR            string `json:"qr" doc:"JSON payload for the QR code"`
}

// AppFile is a downloaded package.
type AppFile struct {
	ContentType string `header:"Content-Type"`
	Disposition string `header:"Content-Disposition"`
	Body        []byte
}

// CommandRequest queues a command for a device.
type CommandRequest struct {
	Kind    string          `json:"kind"`
	Payload json.RawMessage `json:"payload,omitempty" doc:"What the kind needs. offboard takes keepRecord: true when the device is to be set up again: the app lets go, and the device stays here with its settings and history"`
}

// OverridePIN is a device's override PIN.
type OverridePIN struct {
	PIN       string `json:"pin"`
	RotatedAt string `json:"rotatedAt"`
}

func randomPIN() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(1_000_000))
	return fmt.Sprintf("%06d", n.Int64())
}

// RotatePIN sets a new override PIN for a device (sealed for display, hashed for the device).
func (d *Deps) RotatePIN(ctx context.Context, q entity.Querier, deviceID string) (string, error) {
	pin := randomPIN()
	hash, err := HashCredential(pin)
	if err != nil {
		return "", err
	}
	_, err = q.ExecContext(ctx, `INSERT INTO device_override_pin (device_id, pin_encrypted, pin_hash, rotated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (device_id) DO UPDATE SET pin_encrypted = excluded.pin_encrypted, pin_hash = excluded.pin_hash, rotated_at = excluded.rotated_at`,
		deviceID, d.Sealer.Seal([]byte(pin)), hash, entity.Timestamp(d.Now()))
	return pin, err
}

func (d *Deps) readPIN(ctx context.Context, deviceID string) (OverridePIN, error) {
	var sealed []byte
	var o OverridePIN
	if err := d.DB.QueryRowContext(ctx, `SELECT pin_encrypted, rotated_at FROM device_override_pin WHERE device_id = (SELECT coalesce(parent_id, id) FROM device WHERE id = ?)`, deviceID).Scan(&sealed, &o.RotatedAt); err != nil {
		return o, err
	}
	b, err := d.Sealer.Open(sealed)
	o.PIN = string(b)
	return o, err
}

// ticketConfig is what a device needs to enrol: the QR code's text and the
// settings built into a preconfigured app. The device checks every answer
// against "ca"; "tls" or "anyCert" let it accept a TLS certificate that is
// not publicly trusted.
func (d *Deps) ticketConfig(server, token string) map[string]any {
	c := map[string]any{"v": 2, "server": server, "token": token, "ca": d.CA.Info().Fingerprint}
	if d.TLSFingerprint != "" {
		c["tls"] = d.TLSFingerprint
	}
	if d.Cfg.Security.AllowUntrustedCerts {
		c["anyCert"] = true
	}
	return c
}

// EnrollmentInput also learns the address the parent is using, for devices to
// reach when publicUrl isn't configured.
type EnrollmentInput struct {
	Body   EnrollmentRequest
	origin string
}

// Resolve implements huma.Resolver.
func (in *EnrollmentInput) Resolve(ctx huma.Context) []error {
	scheme := "http"
	if ctx.TLS() != nil || ctx.Header("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	in.origin = scheme + "://" + ctx.Host()
	return nil
}

// ticket makes a single-use ticket for a new device, or for one that is set up again.
func (d *Deps) ticket(ctx context.Context, in *EnrollmentInput, how string) (*devices.Enrollment, error) {
	p := auth.FromContext(ctx)
	if err := auth.Require(p, "devices.enroll"); err != nil {
		return nil, crud.Err(err)
	}
	if d.Devices == nil || d.CA == nil {
		return nil, huma.Error503ServiceUnavailable("enrolment unavailable")
	}
	if in.Body.Device != "" {
		if err := d.mayDevice(ctx, p, "devices.remove", in.Body.Device); err != nil {
			return nil, crud.Err(err)
		}
		dev, err := d.Devices.Get(ctx, in.Body.Device)
		if err != nil {
			return nil, huma.Error404NotFound("not found")
		}
		if dev.OS != in.Body.OS || dev.ParentID != "" {
			return nil, unprocessable("this device can't be set up again with that app")
		}
	}
	e, err := d.Devices.CreateEnrollment(ctx, p.UserID, in.Body.OS, in.Body.Device, in.Body.Preset)
	if err != nil {
		return nil, crud.Err(err)
	}
	details := map[string]string{"os": in.Body.OS}
	if how != "" {
		details["how"] = how
	}
	if in.Body.Device != "" {
		details["again"] = in.Body.Device
	}
	d.Audit(ctx, "device.enrollment_created", "enrollment/"+e.ID, details)
	return e, nil
}

func (d *Deps) deviceURL(in *EnrollmentInput) string {
	if d.Cfg.PublicURL != "" {
		return d.Cfg.PublicURL
	}
	return in.origin
}

func registerDevices(api huma.API, d *Deps) {
	tags := []string{"Devices"}
	huma.Register(api, huma.Operation{OperationID: "create-enrollment", Method: http.MethodPost, Path: Prefix + "/enrollments", Tags: tags, Summary: "Create a single-use enrolment ticket (30 minutes)", DefaultStatus: http.StatusCreated},
		func(ctx context.Context, in *EnrollmentInput) (*struct{ Body EnrollmentTicket }, error) {
			e, err := d.ticket(ctx, in, "")
			if err != nil {
				return nil, err
			}
			t := EnrollmentTicket{Enrollment: *e, ServerURL: d.deviceURL(in), CAFingerprint: d.CA.Info().Fingerprint}
			qr, _ := json.Marshal(d.ticketConfig(d.deviceURL(in), e.Token))
			t.QR = string(qr)
			return &struct{ Body EnrollmentTicket }{t}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "download-preconfigured-app", Method: http.MethodPost, Path: Prefix + "/enrollments/app", Tags: tags,
		Summary: "Download the Android or Windows app with this server and a new single-use ticket built in", MaxBodyBytes: 1 << 16,
		Responses: map[string]*huma.Response{"200": {Description: "The APK or program", Content: map[string]*huma.MediaType{"application/vnd.android.package-archive": {}, "application/vnd.microsoft.portable-executable": {}}}}},
		func(ctx context.Context, in *EnrollmentInput) (*AppFile, error) {
			if err := auth.Require(auth.FromContext(ctx), "devices.enroll"); err != nil {
				return nil, crud.Err(err)
			}
			if !agents.Signed(in.Body.OS) {
				return nil, unprocessable("only the Android and Windows apps can carry their settings")
			}
			if _, err := d.Agents.Default(ctx, in.Body.OS); err != nil {
				return nil, huma.Error404NotFound("no app package has been uploaded for this system")
			}
			e, err := d.ticket(ctx, in, "app")
			if err != nil {
				return nil, err
			}
			cfg, _ := json.Marshal(d.ticketConfig(d.deviceURL(in), e.Token))
			out, err := d.Agents.Preconfigured(ctx, in.Body.OS, cfg)
			if errors.Is(err, agents.ErrNotFound) {
				return nil, huma.Error404NotFound("the package file is missing")
			}
			if err != nil {
				return nil, unprocessable("%s", err)
			}
			if in.Body.OS == "windows" {
				return &AppFile{ContentType: "application/vnd.microsoft.portable-executable", Disposition: `attachment; filename="app-setup.exe"`, Body: out}, nil
			}
			return &AppFile{ContentType: "application/vnd.android.package-archive", Disposition: `attachment; filename="app-preconfigured.apk"`, Body: out}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "get-device-status", Method: http.MethodGet, Path: Prefix + "/devices/{id}/status", Tags: tags, Summary: "Everything the device reports: hardware, capabilities, connection, now, location"},
		func(ctx context.Context, in *idPath) (*struct{ Body *devices.Device }, error) {
			p := auth.FromContext(ctx)
			if err := d.mayDevice(ctx, p, "devices.view", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			if d.Devices == nil {
				return nil, huma.Error503ServiceUnavailable("unavailable")
			}
			dev, err := d.status(ctx, in.ID)
			if errors.Is(err, devices.ErrNotFound) {
				return nil, huma.Error404NotFound("not found")
			}
			if err != nil {
				return nil, err
			}
			return &struct{ Body *devices.Device }{dev}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "list-device-commands", Method: http.MethodGet, Path: Prefix + "/devices/{id}/commands", Tags: tags, Summary: "Recent commands for a device and the user accounts on it"},
		func(ctx context.Context, in *idPath) (*struct{ Body []devices.Command }, error) {
			p := auth.FromContext(ctx)
			if err := d.mayDevice(ctx, p, "devices.view", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			list, err := d.Devices.DeviceCommands(ctx, in.ID, 100)
			for i := range list {
				list[i] = devices.Redacted(list[i])
			}
			return &struct{ Body []devices.Command }{list}, err
		})
	huma.Register(api, huma.Operation{OperationID: "send-device-command", Method: http.MethodPost, Path: Prefix + "/devices/{id}/commands", Tags: tags, Summary: "Queue a command (delivered live, or the device is woken). On a device with several user accounts it goes to the one on the screen, to the main one or to all, whichever can carry it out; 409 switch_user when only the main one could and it is not on the screen", DefaultStatus: http.StatusCreated},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body CommandRequest
		}) (*struct{ Body *devices.Command }, error) {
			p := auth.FromContext(ctx)
			perm, ok := commandPermission[in.Body.Kind]
			if !ok {
				return nil, unprocessable("unknown command %q", in.Body.Kind)
			}
			if err := auth.Require(p, perm); err != nil {
				return nil, crud.Err(err)
			}
			if adminOnlyCommands[in.Body.Kind] && !p.Admin() {
				return nil, huma.Error403Forbidden("administrators only")
			}
			if err := d.mayDevice(ctx, p, perm, in.ID); err != nil {
				return nil, crud.Err(err)
			}
			if strings.HasPrefix(in.Body.Kind, "file_") {
				var f struct {
					Path string `json:"path"`
				}
				_ = json.Unmarshal(in.Body.Payload, &f)
				if _, err := cleanPath(f.Path); err != nil {
					return nil, err
				}
			}
			if in.Body.Kind == "set_volume" {
				var v struct{ Percent *int }
				if json.Unmarshal(in.Body.Payload, &v) != nil || v.Percent == nil || *v.Percent < 0 || *v.Percent > 100 {
					return nil, unprocessable("percent must be a whole number from 0 to 100")
				}
			}
			// Without its own app the device would be out of control; leaving is offboard.
			if in.Body.Kind == "suspend_app" || in.Body.Kind == "uninstall_app" || in.Body.Kind == "package_uninstall" {
				var a struct {
					Package string `json:"package"`
					ID      string `json:"id"`
				}
				_ = json.Unmarshal(in.Body.Payload, &a)
				if own, err := d.Devices.IsOwnApp(ctx, in.ID, cmp.Or(a.Package, a.ID)); err != nil {
					return nil, err
				} else if own {
					return nil, huma.Error409Conflict("own_app")
				}
				if in.Body.Kind == "suspend_app" {
					if wakes, err := d.Devices.WakesDevice(ctx, in.ID, a.Package); err != nil {
						return nil, err
					} else if wakes {
						return nil, huma.Error409Conflict("wake_app")
					}
				}
			}
			if err := d.checkInstall(ctx, in.ID, &in.Body); err != nil {
				return nil, err
			}
			if in.Body.Kind == "backup_app" {
				if err := d.checkBackup(ctx, in.ID, &in.Body); err != nil {
					return nil, err
				}
			}
			if in.Body.Kind == "start_logs" {
				if err := d.keepsLog(ctx, in.ID); err != nil {
					return nil, err
				}
			}
			to, err := d.target(ctx, in.ID, in.Body.Kind, in.Body.Payload)
			if err != nil {
				return nil, err
			}
			details, kind := map[string]string{}, in.Body.Kind
			switch kind {
			case "start_live_share", "stop_live_share", "resume_restrictions":
				defer d.Rooms.Lock(in.ID)()
				if err := d.liveCommand(ctx, p, in.ID, &in.Body, details); err != nil {
					return nil, err
				}
			}
			cmd, err := d.enqueue(ctx, to, in.Body.Kind, in.Body.Payload, p.UserID)
			if errors.Is(err, devices.ErrNotFound) {
				return nil, huma.Error404NotFound("not found")
			}
			var known huma.StatusError
			if errors.As(err, &known) {
				return nil, err
			}
			if err != nil {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			if d.Hub != nil {
				d.Hub.Deliver(context.WithoutCancel(ctx), cmd)
			}
			if err := d.tellAccounts(ctx, in.ID, in.Body, p.UserID); err != nil {
				return nil, err
			}
			details["command"] = cmd.ID
			if strings.HasPrefix(in.Body.Kind, "file_") {
				var f struct {
					Path string `json:"path"`
				}
				_ = json.Unmarshal(in.Body.Payload, &f)
				details["path"] = f.Path
			}
			if what := d.SoftwareOf(ctx, in.Body.Kind, in.Body.Payload); what != "" {
				details["software"] = what
			}
			d.Audit(ctx, "device.command."+kind, "device/"+in.ID, details)
			r := devices.Redacted(*cmd)
			return &struct{ Body *devices.Command }{&r}, nil
		})

	type wakeOut struct {
		Body struct {
			Result string `json:"result" enum:"online,sent,no_target,failed" doc:"online: connected already; no_target: the device has no push service and answers at its next check-in"`
			Error  string `json:"error,omitempty"`
		}
	}
	huma.Register(api, huma.Operation{OperationID: "wake-device", Method: http.MethodPost, Path: Prefix + "/devices/{id}/wake", Tags: tags, Summary: "Send a push so that a sleeping device checks in now"},
		func(ctx context.Context, in *idPath) (*wakeOut, error) {
			if _, err := d.device(ctx, "devices.command", in.ID); err != nil {
				return nil, err
			}
			out := &wakeOut{}
			out.Body.Result = "sent"
			use, err := d.Devices.InUse(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			if d.Hub != nil && d.Hub.Reachable(ctx, use) {
				out.Body.Result = "online"
				return out, nil
			}
			err = wake.ErrNoTarget
			if d.Wake != nil {
				err = d.Wake.WakeNow(ctx, use)
				// The other half of the device can be the one that a push reaches.
				if use != in.ID && (d.Hub == nil || !d.Hub.Online(in.ID)) {
					if e := d.Wake.WakeNow(ctx, in.ID); err != nil {
						err = e
					}
				}
			}
			switch {
			case errors.Is(err, wake.ErrNoTarget):
				out.Body.Result = "no_target"
			case err != nil:
				out.Body.Result, out.Body.Error = "failed", err.Error()
			}
			d.Audit(ctx, "device.wake", "device/"+in.ID, map[string]string{"result": out.Body.Result})
			return out, nil
		})

	huma.Register(api, huma.Operation{OperationID: "get-device-pin", Method: http.MethodGet, Path: Prefix + "/devices/{id}/pin", Tags: tags, Summary: "Show the override PIN"},
		func(ctx context.Context, in *idPath) (*struct{ Body OverridePIN }, error) {
			p := auth.FromContext(ctx)
			if err := d.mayDevice(ctx, p, "devices.pin", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			o, err := d.readPIN(ctx, in.ID)
			if err != nil {
				return nil, crud.Err(err)
			}
			d.Audit(ctx, "device.pin_viewed", "device/"+in.ID, nil)
			return &struct{ Body OverridePIN }{o}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "rotate-device-pin", Method: http.MethodPost, Path: Prefix + "/devices/{id}/pin/rotate", Tags: tags, Summary: "Set a new override PIN (the device gets it with its next bundle)"},
		func(ctx context.Context, in *idPath) (*struct{ Body OverridePIN }, error) {
			p := auth.FromContext(ctx)
			if err := d.mayDevice(ctx, p, "devices.pin", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			var of string
			if err := d.DB.QueryRowContext(ctx, `SELECT coalesce(parent_id, id) FROM device WHERE id = ?`, in.ID).Scan(&of); err != nil {
				return nil, crud.Err(err)
			}
			if _, err := d.RotatePIN(ctx, d.DB, of); err != nil {
				return nil, crud.Err(err)
			}
			d.Audit(ctx, "device.pin_rotated", "device/"+in.ID, nil)
			d.Changed(ctx, "device", in.ID)
			o, err := d.readPIN(ctx, in.ID)
			return &struct{ Body OverridePIN }{o}, crud.Err(err)
		})

	huma.Register(api, huma.Operation{OperationID: "force-delete-device", Method: http.MethodDelete, Path: Prefix + "/devices/{id}", Tags: tags,
		Summary: "Force delete: forget the device without offboarding it (type its override PIN to confirm). Its certificate stays valid so it can ask to reconnect."},
		func(ctx context.Context, in *struct {
			ID  string `path:"id"`
			PIN string `query:"pin" required:"true" doc:"The device's override PIN"`
		}) (*struct{ Body crud.DeleteResult }, error) {
			p := auth.FromContext(ctx)
			if err := d.mayDevice(ctx, p, "devices.remove", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			if err := d.mayDevice(ctx, p, "devices.pin", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			o, err := d.readPIN(ctx, in.ID)
			if err == nil && subtle.ConstantTimeCompare([]byte(o.PIN), []byte(in.PIN)) != 1 {
				return nil, huma.Error422UnprocessableEntity("the PIN does not match")
			}
			uses, err := entity.Delete(ctx, d.DB, "device", in.ID)
			if err != nil {
				return nil, crud.Err(err)
			}
			if uses == nil {
				uses = []entity.Use{}
			}
			d.Logs.Forget(in.ID)
			if d.Hub != nil {
				d.Hub.Drop(in.ID)
			}
			d.Audit(ctx, "device.force_deleted", "device/"+in.ID, map[string]any{"removedFrom": uses})
			d.Changed(ctx, "device", in.ID)
			return &struct{ Body crud.DeleteResult }{crud.DeleteResult{RemovedFrom: crud.Known(p, uses)}}, nil
		})
}
