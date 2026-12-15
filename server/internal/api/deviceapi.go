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
	"github.com/Cerothen/themis/server/internal/ids"
	"github.com/Cerothen/themis/server/internal/push"
	"github.com/Cerothen/themis/server/internal/wake"
)

type EnrollInput struct {
	Body struct {
		Token     string `json:"token" minLength:"1" doc:"Enrollment token from the QR code or the stamped APK"`
		PublicKey string `json:"publicKey" minLength:"1" doc:"Base64 DER SubjectPublicKeyInfo of an EC P-256 key held by the device"`
		devices.DeviceInfo
	}
}

type EnrollOutput struct {
	Body struct {
		DeviceID           string          `json:"deviceId"`
		Preset             json.RawMessage `json:"preset" doc:"Settings chosen when the token was created"`
		CheckinScreenOnSec int             `json:"checkinScreenOnSec"`
		CheckinScreenOff   int             `json:"checkinScreenOffSec"`
	}
}

type ChallengeInput struct {
	Body struct {
		DeviceID string `json:"deviceId"`
	}
}

type ChallengeOutput struct {
	Body struct {
		Nonce string `json:"nonce" doc:"Sign SHA-256 of this string with the device key (ASN.1 ECDSA)"`
	}
}

type TokenInput struct {
	Body struct {
		DeviceID  string `json:"deviceId"`
		Nonce     string `json:"nonce"`
		Signature string `json:"signature" doc:"Base64 ASN.1 ECDSA signature"`
	}
}

type TokenOutput struct {
	Body struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expiresAt"`
	}
}

type CheckinInput struct {
	Body devices.Status
}

type CheckinOutput struct {
	Body struct {
		ServerTime         time.Time   `json:"serverTime"`
		PendingCommands    int         `json:"pendingCommands"`
		CheckinScreenOnSec int         `json:"checkinScreenOnSec"`
		CheckinScreenOff   int         `json:"checkinScreenOffSec"`
		Wake               *wake.Offer `json:"wake,omitempty" doc:"Wake-up methods the server can use; register one with PUT /api/device/v1/wake"`
	}
}

type WakeTargetInput struct {
	Body wake.Target
}

type PendingCommandsOutput struct {
	Body struct {
		Items []devices.Command `json:"items"`
	}
}

type AckInput struct {
	ID   string `path:"id"`
	Body struct {
		OK     bool            `json:"ok"`
		Result json.RawMessage `json:"result,omitempty"`
	}
}

func (s *Server) registerDeviceAPI(a huma.API) {
	huma.Register(a, huma.Operation{
		OperationID: "device-enroll", Method: http.MethodPost, Path: "/api/device/v1/enroll",
		Summary: "Register a device with an enrollment token", Tags: []string{"Device API"}, DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *EnrollInput) (*EnrollOutput, error) {
		id, preset, err := s.d.Devices.Enroll(ctx, in.Body.Token, in.Body.PublicKey, in.Body.DeviceInfo)
		if errors.Is(err, devices.ErrInvalidToken) {
			return nil, huma.Error401Unauthorized(err.Error())
		}
		if err != nil {
			return nil, huma.Error422UnprocessableEntity(err.Error())
		}
		out := &EnrollOutput{}
		out.Body.DeviceID, out.Body.Preset = id, preset
		out.Body.CheckinScreenOnSec = int(devices.CheckinScreenOn.Seconds())
		out.Body.CheckinScreenOff = int(devices.CheckinScreenOff.Seconds())
		s.d.Hub.Event("device.enrolled", map[string]string{"id": id})
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "device-auth-challenge", Method: http.MethodPost, Path: "/api/device/v1/auth/challenge",
		Summary: "Get a nonce to sign", Tags: []string{"Device API"},
	}, func(ctx context.Context, in *ChallengeInput) (*ChallengeOutput, error) {
		n, err := s.d.Devices.Challenge(ctx, in.Body.DeviceID)
		if errors.Is(err, devices.ErrNotFound) {
			return nil, huma.Error404NotFound("unknown device")
		}
		if err != nil {
			return nil, err
		}
		out := &ChallengeOutput{}
		out.Body.Nonce = n
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "device-auth-token", Method: http.MethodPost, Path: "/api/device/v1/auth/token",
		Summary: "Exchange a signed nonce for a short-lived token", Tags: []string{"Device API"},
	}, func(ctx context.Context, in *TokenInput) (*TokenOutput, error) {
		tok, exp, err := s.d.Devices.IssueToken(ctx, in.Body.DeviceID, in.Body.Nonce, in.Body.Signature)
		if err != nil {
			return nil, huma.Error401Unauthorized(err.Error())
		}
		out := &TokenOutput{}
		out.Body.Token, out.Body.ExpiresAt = tok, exp
		return out, nil
	})

	huma.Register(a, deviceOp(huma.Operation{
		OperationID: "device-now", Method: http.MethodPut, Path: "/api/device/v1/now",
		Summary: "Report who uses the tablet, the rules state and time left", Description: "Sent when any of them changes (time left at most once a minute).",
		DefaultStatus: http.StatusNoContent,
	}), func(ctx context.Context, in *struct{ Body devices.NowReport }) (*struct{}, error) {
		id, err := requireDevice(ctx)
		if err != nil {
			return nil, err
		}
		if err := s.d.Devices.SetNow(ctx, id, in.Body); err != nil {
			return nil, err
		}
		s.d.Hub.Event("device.now", map[string]any{"id": id})
		return nil, nil
	})

	huma.Register(a, deviceOp(huma.Operation{
		OperationID: "device-checkin", Method: http.MethodPost, Path: "/api/device/v1/checkin",
		Summary: "Report status and capabilities",
	}), func(ctx context.Context, in *CheckinInput) (*CheckinOutput, error) {
		id, err := requireDevice(ctx)
		if err != nil {
			return nil, err
		}
		before, _ := s.d.Devices.Get(ctx, id)
		n, err := s.d.Devices.Checkin(ctx, id, in.Body)
		if err != nil {
			return nil, err
		}
		if before != nil && devices.TierDropped(before.ControlTier, in.Body.ControlTier) {
			s.d.Hub.Event("device.tier_dropped", map[string]any{"id": id, "name": before.Name, "from": before.ControlTier, "to": in.Body.ControlTier})
			_, _ = s.d.DB.ExecContext(ctx, `INSERT INTO audit_log (id, actor_kind, actor_id, action, target, details_json) VALUES (?, 'device', ?, 'device.tier_dropped', ?, json_object('from', ?, 'to', ?))`,
				ids.New(), id, id, before.ControlTier, in.Body.ControlTier)
			if s.d.Push != nil {
				msg := push.Message{Title: before.Name + " has less control now",
					Body: "Control level went from " + strings.ReplaceAll(before.ControlTier, "_", " ") + " to " + strings.ReplaceAll(in.Body.ControlTier, "_", " ") + ". Someone may have turned a permission off.",
					URL:  "/devices", Tag: "tier-" + id}
				go s.d.Push.SendToRoles(context.WithoutCancel(ctx), msg, auth.RoleAdmin)
			}
		}
		s.d.Hub.Event("device.status", map[string]any{"id": id, "controlTier": in.Body.ControlTier, "battery": in.Body.Battery})
		out := &CheckinOutput{}
		out.Body.ServerTime, out.Body.PendingCommands = time.Now().UTC(), n
		out.Body.CheckinScreenOnSec = int(devices.CheckinScreenOn.Seconds())
		out.Body.CheckinScreenOff = int(devices.CheckinScreenOff.Seconds())
		out.Body.Wake = s.d.Wake.Offer(ctx, id)
		return out, nil
	})

	huma.Register(a, deviceOp(huma.Operation{
		OperationID: "device-set-wake", Method: http.MethodPut, Path: "/api/device/v1/wake", DefaultStatus: http.StatusNoContent,
		Summary: "Register how the server can wake this tablet (UnifiedPush endpoint or FCM token)",
	}), func(ctx context.Context, in *WakeTargetInput) (*struct{}, error) {
		id, err := requireDevice(ctx)
		if err != nil {
			return nil, err
		}
		if err := s.d.Wake.Register(ctx, id, in.Body); errors.Is(err, wake.ErrInvalid) {
			return nil, huma.Error422UnprocessableEntity(err.Error())
		} else if err != nil {
			return nil, err
		}
		s.d.Hub.Event("device.updated", map[string]string{"id": id})
		return nil, nil
	})

	huma.Register(a, deviceOp(huma.Operation{
		OperationID: "device-delete-wake", Method: http.MethodDelete, Path: "/api/device/v1/wake", DefaultStatus: http.StatusNoContent,
		Summary: "Stop waking this tablet",
	}), func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		id, err := requireDevice(ctx)
		if err != nil {
			return nil, err
		}
		if err := s.d.Wake.Forget(ctx, id); err != nil {
			return nil, err
		}
		s.d.Hub.Event("device.updated", map[string]string{"id": id})
		return nil, nil
	})

	huma.Register(a, deviceOp(huma.Operation{
		OperationID: "device-pending-commands", Method: http.MethodGet, Path: "/api/device/v1/commands",
		Summary: "Queued commands, oldest first (for devices without a live connection)",
	}), func(ctx context.Context, _ *struct{}) (*PendingCommandsOutput, error) {
		id, err := requireDevice(ctx)
		if err != nil {
			return nil, err
		}
		list, err := s.d.Devices.Commands(ctx, id, true, 200)
		if err != nil {
			return nil, err
		}
		out := &PendingCommandsOutput{}
		out.Body.Items = make([]devices.Command, 0, len(list))
		for i := len(list) - 1; i >= 0; i-- {
			_ = s.d.Devices.MarkDelivered(ctx, list[i].ID)
			out.Body.Items = append(out.Body.Items, list[i])
		}
		return out, nil
	})

	huma.Register(a, deviceOp(huma.Operation{
		OperationID: "device-ack-command", Method: http.MethodPost, Path: "/api/device/v1/commands/{id}/ack",
		Summary: "Report a command's result",
	}), func(ctx context.Context, in *AckInput) (*CommandOutput, error) {
		id, err := requireDevice(ctx)
		if err != nil {
			return nil, err
		}
		cmd, err := s.d.Devices.Ack(ctx, id, in.ID, in.Body.OK, in.Body.Result)
		if errors.Is(err, devices.ErrNotFound) {
			return nil, huma.Error404NotFound("no pending command with that id")
		}
		if err != nil {
			return nil, err
		}
		s.d.Hub.Event("command.updated", cmd)
		if devices.RemovesDevice(cmd.Kind) && cmd.Status == "done" {
			s.d.Hub.Event("device.removed", map[string]string{"id": id})
		}
		return &CommandOutput{Body: *cmd}, nil
	})

	huma.Register(a, deviceOp(huma.Operation{
		OperationID: "device-report-location", Method: http.MethodPost, Path: "/api/device/v1/location",
		Summary: "Report the tablet's latest location", Description: "Sent when the system already has a new fix, or after a locate command. Only the newest is kept.",
		DefaultStatus: http.StatusNoContent,
	}), func(ctx context.Context, in *struct{ Body devices.Location }) (*struct{}, error) {
		id, err := requireDevice(ctx)
		if err != nil {
			return nil, err
		}
		changed, err := s.d.Devices.SetLocation(ctx, id, in.Body)
		if err != nil {
			return nil, huma.Error422UnprocessableEntity(err.Error())
		}
		if changed {
			s.d.Hub.Event("device.location", map[string]any{"id": id, "location": in.Body})
		}
		return nil, nil
	})
}
