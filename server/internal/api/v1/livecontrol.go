package v1

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/live"
)

// liveStart is the payload of start_live_share as people send it.
type liveStart struct {
	Control bool  `json:"control"`
	Sound   *bool `json:"sound,omitempty"`
	Pause   *bool `json:"pause,omitempty"`
	// Viewer is the name that the live view gave itself on its WebSocket.
	Viewer string `json:"viewer,omitempty"`
	// TakeOver takes control away from whoever has it.
	TakeOver bool `json:"takeOver,omitempty"`
}

// liveCommand turns what one viewer asks for into what the device has to do for all of them: one
// person at most is in control, and it goes on sharing while anybody watches. The caller holds
// Rooms.Lock until the command is on its way.
func (d *Deps) liveCommand(ctx context.Context, p *auth.Principal, device string, c *CommandRequest, details map[string]string) error {
	if c.Kind == "resume_restrictions" {
		d.Rooms.Pause(device, false)
		return nil
	}
	var v liveStart
	if len(c.Payload) > 0 {
		if err := json.Unmarshal(c.Payload, &v); err != nil {
			return unprocessable("payload: %v", err)
		}
	}
	if c.Kind == "stop_live_share" {
		if v.Viewer != "" {
			d.Rooms.Give(device, v.Viewer)
			if d.Rooms.Others(device, v.Viewer) {
				off := false
				c.Kind, c.Payload = "start_live_share", d.livePayload(device, liveStart{Pause: &off})
				return nil
			}
		}
		c.Payload = nil
		return nil
	}
	pause := v.Pause != nil && *v.Pause
	if pause && !v.Control {
		return unprocessable("the rules can only be paused while in control")
	}
	if v.Control {
		if err := d.mayDevice(ctx, p, "devices.control", device); err != nil {
			return crud.Err(err)
		}
	}
	if pause {
		// Lifting the rules is more than looking at the screen.
		if err := d.mayDevice(ctx, p, commandPermission["pause_restrictions"], device); err != nil {
			return crud.Err(err)
		}
		details["rules"] = "paused"
	}
	switch user, held, paused := d.Rooms.Control(device); {
	case v.Viewer == "":
		// A program without a live view of its own. It can't take control away.
		if v.Control && held && user != p.UserID {
			return huma.Error409Conflict(live.ErrInControl.Error())
		}
	case v.Control:
		if err := d.Rooms.Take(device, v.Viewer, p.UserID, cmp.Or(p.Name, p.Username), v.TakeOver); err != nil {
			return huma.Error409Conflict(err.Error())
		}
		// Whoever takes over keeps the rules paused only if they could have paused them.
		if paused && user != p.UserID && d.mayDevice(ctx, p, commandPermission["pause_restrictions"], device) != nil {
			d.Rooms.Pause(device, false)
		}
	default:
		d.Rooms.Give(device, v.Viewer)
	}
	if v.Control && v.Pause != nil {
		d.Rooms.Pause(device, pause)
	}
	c.Payload = d.livePayload(device, v)
	return nil
}

// livePayload is what the device is told: who is in control decides, and without anybody v does,
// if it comes from a program without a live view.
func (d *Deps) livePayload(device string, v liveStart) json.RawMessage {
	_, held, paused := d.Rooms.Control(device)
	out := liveStart{Control: held, Sound: v.Sound, Pause: &paused}
	if !held && v.Viewer == "" {
		out.Control, out.Pause = v.Control, v.Pause
	}
	b, _ := json.Marshal(out) // plain values can't fail
	return b
}

// LiveLost tells a device that whoever was in control is gone, which brings back rules that were
// paused for it. A device that isn't connected ends its live view by itself.
func (d *Deps) LiveLost(device, user string) {
	defer d.Rooms.Lock(device)()
	if _, held, _ := d.Rooms.Control(device); held {
		return // somebody else has it by now
	}
	d.tellControl(device, user)
}

// recheckControl takes control, or the pause of the rules, from a viewer whose person may not have
// it any more.
func (v *viewer) recheckControl(ctx context.Context) {
	s := v.d.Rooms.State(v.in)
	if !s.Mine {
		return
	}
	control := v.may("devices.control") == nil
	pause := !s.Paused || v.may(commandPermission["pause_restrictions"]) == nil
	if control && pause || ctx.Err() != nil {
		return
	}
	defer v.d.Rooms.Lock(v.id)()
	if !v.d.Rooms.State(v.in).Mine {
		return
	}
	user, _, _ := v.d.Rooms.Control(v.id)
	if control {
		v.d.Rooms.Pause(v.id, false)
	} else {
		v.d.Rooms.Give(v.id, v.name)
	}
	v.d.tellControl(v.id, user)
}

// tellControl tells a device who is in control now and that the rules aren't paused for it. The
// caller holds Rooms.Lock.
func (d *Deps) tellControl(device, user string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	use, err := d.Devices.InUse(ctx, device)
	if err != nil || d.Hub == nil || !d.Hub.Online(use) {
		return
	}
	kind, payload := "stop_live_share", json.RawMessage(nil)
	off := false
	if d.Rooms.Watched(device) {
		kind, payload = "start_live_share", d.livePayload(device, liveStart{Pause: &off})
	}
	cmd, err := d.Devices.Enqueue(ctx, use, kind, payload, user)
	if err != nil {
		slog.Warn("could not end control", "device", device, "err", err)
		return
	}
	d.Hub.Deliver(ctx, cmd)
}
