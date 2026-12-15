package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/wake"
)

type DeviceListOutput struct {
	Body struct {
		Items []devices.Device `json:"items"`
	}
}

type DeviceIDInput struct {
	ID string `path:"id"`
}

type DeviceOutput struct{ Body devices.Device }

type DevicePatchInput struct {
	ID   string `path:"id"`
	Body struct {
		Name string `json:"name" minLength:"1" maxLength:"100"`
	}
}

type EnrollmentCreateInput struct {
	Body struct {
		Preset json.RawMessage `json:"preset,omitempty" doc:"Settings handed to the device at enrollment, e.g. child assignment or control type"`
	}
}

// QRPayload is what the enrollment QR code encodes, as JSON.
type QRPayload struct {
	V             int    `json:"v"`
	URL           string `json:"url" doc:"Server base URL"`
	Token         string `json:"token"`
	CAFingerprint string `json:"ca,omitempty" doc:"Pin for a self-signed server certificate"`
}

type EnrollmentOutput struct {
	Body struct {
		ID        string    `json:"id"`
		Token     string    `json:"token" doc:"Shown once"`
		ExpiresAt time.Time `json:"expiresAt"`
		QR        QRPayload `json:"qr"`
		QRText    string    `json:"qrText" doc:"The QR payload serialised as JSON, ready to render"`
	}
}

type CommandCreateInput struct {
	ID   string `path:"id"`
	Body struct {
		Kind    string          `json:"kind" doc:"lock, sync, pause_restrictions, resume_restrictions, screenshot, start_live_share (payload control: true also allows remote control), stop_live_share, suspend_app, unsuspend_app, install_app, uninstall_app, update_app, rotate_pin, unlock_screen, set_lock_password, offboard (remove the app; the server forgets the device once it confirms), wipe (factory reset; same), ring (loud alarm until stopped on the tablet or with stop_ring), stop_ring, locate (one fresh location fix), message (payload title, body, fullScreen)"`
		Payload json.RawMessage `json:"payload,omitempty"`
	}
}

type CommandOutput struct{ Body devices.Command }

type CommandListOutput struct {
	Body struct {
		Items []devices.Command `json:"items"`
	}
}

func deviceErr(err error) error {
	if errors.Is(err, devices.ErrNotFound) {
		return huma.Error404NotFound("device not found")
	}
	return err
}

func (s *Server) registerDevices(a huma.API) {
	huma.Register(a, secured(huma.Operation{
		OperationID: "list-devices", Method: http.MethodGet, Path: "/api/v1/devices",
		Summary: "List devices", Tags: []string{"Devices"},
	}, auth.RoleViewer), func(ctx context.Context, _ *struct{}) (*DeviceListOutput, error) {
		if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
			return nil, err
		}
		list, err := s.d.Devices.List(ctx)
		if err != nil {
			return nil, err
		}
		sc, err := s.scope(ctx)
		if err != nil {
			return nil, err
		}
		out := &DeviceListOutput{}
		out.Body.Items = list[:0]
		for _, d := range list {
			if !sc.All {
				if err := s.requireDeviceScope(ctx, d.ID); err != nil {
					continue
				}
			}
			d.SetConnection(s.d.Hub.Online(d.ID), time.Now())
			out.Body.Items = append(out.Body.Items, d)
		}
		return out, nil
	})

	huma.Register(a, secured(huma.Operation{
		OperationID: "get-device", Method: http.MethodGet, Path: "/api/v1/devices/{id}",
		Summary: "One device with its capability snapshot", Tags: []string{"Devices"},
	}, auth.RoleViewer), func(ctx context.Context, in *DeviceIDInput) (*DeviceOutput, error) {
		if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
			return nil, err
		}
		if err := s.requireDeviceScope(ctx, in.ID); err != nil {
			return nil, err
		}
		d, err := s.d.Devices.Get(ctx, in.ID)
		if err != nil {
			return nil, deviceErr(err)
		}
		d.SetConnection(s.d.Hub.Online(d.ID), time.Now())
		return &DeviceOutput{Body: *d}, nil
	})

	huma.Register(a, secured(huma.Operation{
		OperationID: "update-device", Method: http.MethodPatch, Path: "/api/v1/devices/{id}",
		Summary: "Rename a device", Tags: []string{"Devices"},
	}, auth.RoleApprover), func(ctx context.Context, in *DevicePatchInput) (*DeviceOutput, error) {
		if _, err := requireRole(ctx, auth.RoleApprover); err != nil {
			return nil, err
		}
		if err := s.d.Devices.Rename(ctx, in.ID, in.Body.Name); err != nil {
			return nil, deviceErr(err)
		}
		d, err := s.d.Devices.Get(ctx, in.ID)
		if err != nil {
			return nil, deviceErr(err)
		}
		return &DeviceOutput{Body: *d}, nil
	})

	huma.Register(a, secured(huma.Operation{
		OperationID: "delete-device", Method: http.MethodDelete, Path: "/api/v1/devices/{id}",
		Summary: "Forget a device", Description: "Removes the device record. Device Owner must be released on the tablet separately.",
		Tags: []string{"Devices"}, DefaultStatus: http.StatusNoContent,
	}, auth.RoleAdmin), func(ctx context.Context, in *DeviceIDInput) (*struct{}, error) {
		if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
			return nil, err
		}
		return nil, deviceErr(s.d.Devices.Delete(ctx, in.ID))
	})

	huma.Register(a, secured(huma.Operation{
		OperationID: "create-enrollment-token", Method: http.MethodPost, Path: "/api/v1/enrollment-tokens",
		Summary: "Create a single-use enrollment token and QR payload", Tags: []string{"Devices"}, DefaultStatus: http.StatusCreated,
	}, auth.RoleApprover), func(ctx context.Context, in *EnrollmentCreateInput) (*EnrollmentOutput, error) {
		p, err := requireRole(ctx, auth.RoleApprover)
		if err != nil {
			return nil, err
		}
		e, err := s.d.Devices.CreateEnrollment(ctx, p.GuardianID, in.Body.Preset)
		if err != nil {
			return nil, err
		}
		out := &EnrollmentOutput{}
		out.Body.ID, out.Body.Token, out.Body.ExpiresAt = e.ID, e.Token, e.ExpiresAt
		out.Body.QR = QRPayload{V: 1, URL: s.baseURL(ctx), Token: e.Token, CAFingerprint: s.d.CAFingerprint}
		b, _ := json.Marshal(out.Body.QR)
		out.Body.QRText = string(b)
		return out, nil
	})

	huma.Register(a, secured(huma.Operation{
		OperationID: "wake-device", Method: http.MethodPost, Path: "/api/v1/devices/{id}/wake",
		Summary: "Wake a sleeping tablet so it checks in now", Description: "Needs a wake target (device field wake). 409 when the tablet has none; 502 when the push service refused.",
		Tags: []string{"Devices"}, DefaultStatus: http.StatusNoContent,
	}, auth.RoleApprover), func(ctx context.Context, in *DeviceIDInput) (*struct{}, error) {
		if _, err := requireRole(ctx, auth.RoleApprover); err != nil {
			return nil, err
		}
		if err := s.requireDeviceScope(ctx, in.ID); err != nil {
			return nil, err
		}
		if s.d.Wake == nil {
			return nil, huma.Error409Conflict(wake.ErrNoTarget.Error())
		}
		err := s.d.Wake.WakeNow(ctx, in.ID)
		if errors.Is(err, wake.ErrNoTarget) {
			return nil, huma.Error409Conflict(err.Error())
		}
		if err != nil {
			return nil, huma.Error502BadGateway(err.Error())
		}
		return nil, nil
	})

	huma.Register(a, secured(huma.Operation{
		OperationID: "create-device-command", Method: http.MethodPost, Path: "/api/v1/devices/{id}/commands",
		Summary: "Queue a command for a device", Description: "Delivered at once if the device is connected, otherwise at its next check-in. offboard, wipe, install_app (payload apkId), uninstall_app (payload package) and set_lock_password (payload password; empty removes the screen lock; Device Owner only; the password is dropped once the tablet answers and never shown) need the admin role.",
		Tags: []string{"Devices"}, DefaultStatus: http.StatusCreated,
	}, auth.RoleApprover), func(ctx context.Context, in *CommandCreateInput) (*CommandOutput, error) {
		p, err := requireRole(ctx, auth.RoleApprover)
		if err != nil {
			return nil, err
		}
		if err := s.requireDeviceScope(ctx, in.ID); err != nil {
			return nil, err
		}
		if devices.RemovesDevice(in.Body.Kind) || in.Body.Kind == "install_app" || in.Body.Kind == "uninstall_app" || in.Body.Kind == "set_lock_password" {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
		}
		if in.Body.Kind == "set_lock_password" {
			var lp struct {
				Password *string `json:"password"`
			}
			if json.Unmarshal(in.Body.Payload, &lp) != nil || lp.Password == nil || (*lp.Password != "" && (len(*lp.Password) < 4 || len(*lp.Password) > 64)) {
				return nil, huma.Error422UnprocessableEntity(`set_lock_password needs payload {"password": "..."}: 4 to 64 characters, or "" to remove the screen lock`)
			}
		}
		if in.Body.Kind == "message" {
			var m struct {
				Title      string `json:"title"`
				Body       string `json:"body"`
				FullScreen bool   `json:"fullScreen"`
			}
			if json.Unmarshal(in.Body.Payload, &m) != nil || strings.TrimSpace(m.Title) == "" || len(m.Title) > 80 || len(m.Body) > 1000 {
				return nil, huma.Error422UnprocessableEntity(`message needs payload {"title": "...", "body": "...", "fullScreen": false}: title 1 to 80 characters, body up to 1000`)
			}
		}
		if in.Body.Kind == "install_app" {
			if in.Body.Payload, err = s.installPayload(ctx, in.Body.Payload); err != nil {
				return nil, err
			}
		}
		s.audit(ctx, "device.command."+in.Body.Kind, in.ID)
		cmd, err := s.d.Devices.Enqueue(ctx, in.ID, in.Body.Kind, in.Body.Payload, p.GuardianID)
		if errors.Is(err, devices.ErrNotFound) {
			return nil, deviceErr(err)
		}
		if err != nil {
			return nil, huma.Error422UnprocessableEntity(err.Error())
		}
		s.d.Hub.Deliver(context.WithoutCancel(ctx), cmd)
		if c, err := s.d.Devices.Command(ctx, cmd.ID); err == nil {
			cmd = c
		}
		return &CommandOutput{Body: devices.Redacted(*cmd)}, nil
	})

	huma.Register(a, secured(huma.Operation{
		OperationID: "list-device-commands", Method: http.MethodGet, Path: "/api/v1/devices/{id}/commands",
		Summary: "Recent commands for a device", Tags: []string{"Devices"},
	}, auth.RoleViewer), func(ctx context.Context, in *DeviceIDInput) (*CommandListOutput, error) {
		if _, err := requireRole(ctx, auth.RoleViewer); err != nil {
			return nil, err
		}
		if err := s.requireDeviceScope(ctx, in.ID); err != nil {
			return nil, err
		}
		list, err := s.d.Devices.Commands(ctx, in.ID, false, 100)
		if err != nil {
			return nil, err
		}
		out := &CommandListOutput{}
		for i := range list {
			list[i] = devices.Redacted(list[i])
		}
		out.Body.Items = list
		return out, nil
	})
}

type reqKey struct{}

// baseURL is publicUrl, or the request's own origin when publicUrl is unset.
func (s *Server) baseURL(ctx context.Context) string {
	if s.d.PublicURL != "" {
		return strings.TrimRight(s.d.PublicURL, "/")
	}
	if r, ok := ctx.Value(reqKey{}).(*http.Request); ok {
		scheme := "http"
		if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
			scheme = "https"
		}
		return scheme + "://" + r.Host
	}
	return ""
}

// RequestMiddleware lets handlers see the original request (for baseURL).
func RequestMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), reqKey{}, r)))
	})
}
