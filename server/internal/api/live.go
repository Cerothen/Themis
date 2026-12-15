package api

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/devices"
)

// LiveIdle is how long a device keeps sharing after the last time a guardian fetched a frame.
const LiveIdle = 30 * time.Second

// liveFrames holds the newest live-share frame per device, in memory only: frames are never
// written to disk or kept after the server restarts.
type liveFrames struct {
	mu     sync.Mutex
	frames map[string]*liveFrame
}

type liveFrame struct {
	img        []byte
	seq        int64
	at         time.Time
	lastViewed time.Time
}

func (l *liveFrames) get(deviceID string) *liveFrame {
	if l.frames == nil {
		l.frames = map[string]*liveFrame{}
	}
	f := l.frames[deviceID]
	if f == nil {
		f = &liveFrame{}
		l.frames[deviceID] = f
	}
	return f
}

// LiveFrameInfo announces a new frame to guardians (event live.frame).
type LiveFrameInfo struct {
	DeviceID string `json:"deviceId"`
	Seq      int64  `json:"seq"`
	At       string `json:"at" format:"date-time"`
}

func (s *Server) registerLive(a huma.API) {
	huma.Register(a, secured(huma.Operation{OperationID: "get-live-frame", Method: http.MethodGet, Path: "/api/v1/devices/{id}/live/frame",
		Summary:     "The newest live-share frame of a device",
		Description: "Start sharing with the start_live_share command. Fetching frames keeps the share going; the device stops 30 s after the last fetch. 404 until the first frame arrives.",
		Tags:        []string{"Devices"},
		Responses:   map[string]*huma.Response{"200": {Description: "JPEG", Content: map[string]*huma.MediaType{"image/jpeg": {}}}}}, auth.RoleApprover),
		func(ctx context.Context, in *IDPath) (*ImageOutput, error) {
			if _, err := requireRole(ctx, auth.RoleApprover); err != nil {
				return nil, err
			}
			if err := s.requireDeviceScope(ctx, in.ID); err != nil {
				return nil, err
			}
			s.live.mu.Lock()
			f := s.live.get(in.ID)
			f.lastViewed = time.Now()
			img := f.img
			s.live.mu.Unlock()
			if img == nil {
				return nil, huma.Error404NotFound("no frame yet")
			}
			return &ImageOutput{ContentType: "image/jpeg", CacheControl: "no-store", Body: img}, nil
		})

	huma.Register(a, deviceOp(huma.Operation{OperationID: "device-live-frame", Method: http.MethodPost, Path: "/api/device/v1/live/frame",
		Summary:      "Send one live-share frame",
		Description:  "keepSharing turns false once no guardian has looked for 30 s; the device should then stop.",
		MaxBodyBytes: devices.MaxScreenshotSize}),
		func(ctx context.Context, in *struct {
			RawBody []byte `contentType:"image/jpeg"`
		}) (*struct {
			Body struct {
				KeepSharing bool `json:"keepSharing"`
			}
		}, error) {
			id, err := requireDevice(ctx)
			if err != nil {
				return nil, err
			}
			if len(in.RawBody) == 0 {
				return nil, huma.Error422UnprocessableEntity("empty image")
			}
			now := time.Now()
			s.live.mu.Lock()
			f := s.live.get(id)
			if f.lastViewed.IsZero() {
				f.lastViewed = now // grace period for the viewer to open
			}
			f.img, f.at = in.RawBody, now
			f.seq++
			info := LiveFrameInfo{DeviceID: id, Seq: f.seq, At: now.UTC().Format(time.RFC3339)}
			keep := now.Sub(f.lastViewed) < LiveIdle
			if !keep {
				delete(s.live.frames, id)
			}
			s.live.mu.Unlock()
			if keep {
				s.d.Hub.Event("live.frame", info)
			} else {
				s.d.Hub.Event("live.stopped", map[string]string{"deviceId": id})
			}
			out := &struct {
				Body struct {
					KeepSharing bool `json:"keepSharing"`
				}
			}{}
			out.Body.KeepSharing = keep
			return out, nil
		})

	huma.Register(a, deviceOp(huma.Operation{OperationID: "device-live-stopped", Method: http.MethodDelete, Path: "/api/device/v1/live/frame",
		Summary: "Tell the server live sharing stopped", DefaultStatus: http.StatusNoContent}),
		func(ctx context.Context, _ *struct{}) (*struct{}, error) {
			id, err := requireDevice(ctx)
			if err != nil {
				return nil, err
			}
			s.live.mu.Lock()
			delete(s.live.frames, id)
			s.live.mu.Unlock()
			s.d.Hub.Event("live.stopped", map[string]string{"deviceId": id})
			return nil, nil
		})

	huma.Register(a, secured(huma.Operation{OperationID: "live-input", Method: http.MethodPost, Path: "/api/v1/devices/{id}/live/input",
		Summary: "Tap, swipe or press a button on a device during live sharing",
		Description: "Only while the device shares its screen and was started with control (start_live_share with control: true); the device ignores input otherwise. " +
			"Coordinates are fractions (0 to 1) of the shared frame. Sent straight over the device's live connection, never queued.",
		Tags: []string{"Devices"}, DefaultStatus: http.StatusAccepted}, auth.RoleAdmin),
		func(ctx context.Context, in *struct {
			IDPath
			Body LiveInput
		}) (*struct{}, error) {
			if _, err := requireRole(ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			if err := s.requireDeviceScope(ctx, in.ID); err != nil {
				return nil, err
			}
			s.live.mu.Lock()
			f := s.live.frames[in.ID]
			sharing := f != nil && f.img != nil && time.Since(f.at) < 15*time.Second
			s.live.mu.Unlock()
			if !sharing {
				return nil, huma.Error409Conflict("the device is not sharing its screen; connect first")
			}
			if err := s.d.Hub.SendDevice(ctx, in.ID, "live_input", in.Body); err != nil {
				return nil, huma.Error409Conflict(err.Error())
			}
			return nil, nil
		})
}

// LiveInput is one remote-control action.
type LiveInput struct {
	Kind       string  `json:"kind" enum:"tap,long_press,swipe,back,home,recents,notifications"`
	X          float64 `json:"x,omitempty" required:"false" minimum:"0" maximum:"1"`
	Y          float64 `json:"y,omitempty" required:"false" minimum:"0" maximum:"1"`
	X2         float64 `json:"x2,omitempty" required:"false" minimum:"0" maximum:"1"`
	Y2         float64 `json:"y2,omitempty" required:"false" minimum:"0" maximum:"1"`
	DurationMs int     `json:"durationMs,omitempty" required:"false" minimum:"0" maximum:"5000"`
}
