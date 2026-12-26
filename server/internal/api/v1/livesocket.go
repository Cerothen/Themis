package v1

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/live"
)

const (
	// liveAhead is how many pictures may be on their way to a viewer, so that a slow connection
	// skips pictures instead of falling behind.
	liveAhead = 2
)

// liveMessage is what a viewer sends ("next", "input", "sound") and gets besides pictures, sound
// and "state" ("input_failed").
type liveMessage struct {
	Type  string          `json:"type"`
	Data  json.RawMessage `json:"data,omitempty"`
	On    bool            `json:"on,omitempty"`    // with sound: send it to this viewer
	Whole bool            `json:"whole,omitempty"` // with next: this viewer lost what the changes build on
	Error string          `json:"error,omitempty"`
}

var (
	inputTypes  = huma.NewMapRegistry("#/components/schemas/", huma.DefaultSchemaNamer)
	inputSchema = inputTypes.Schema(reflect.TypeFor[LiveInput](), true, "LiveInput")
)

// readInput checks one remote-control action the way the REST route does.
func readInput(raw json.RawMessage) (in LiveInput, err error) {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return in, err
	}
	res := &huma.ValidateResult{}
	huma.Validate(inputTypes, inputSchema, huma.NewPathBuffer(nil, 0), huma.ModeWriteToServer, v, res)
	if err := errors.Join(res.Errors...); err != nil {
		return in, err
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return in, err
	}
	return in, errors.Join(in.Resolve(nil, huma.NewPathBuffer(nil, 0))...)
}

// PutFrame takes a picture of a device's screen, or what changed in it, and reports whether anyone
// still watches and whether the next has to be a whole picture.
func (d *Deps) PutFrame(device string, b []byte) (keep, whole bool) {
	keep, whole = d.Live.Put(device, b, d.Now())
	if !keep && d.Hub != nil {
		d.Hub.EventDevice("live.stopped", map[string]string{"deviceId": device}, device)
	}
	return keep, whole
}

// viewer is one open live view.
type viewer struct {
	d  *Deps
	r  *http.Request
	id string
	in *live.Watcher
	// name is what the live view calls itself, so that commands can be told apart from those of others.
	name string

	mu      sync.Mutex
	who     context.Context // carries the person, as looked up last
	checked time.Time
}

// may checks a permission. The person is looked up again now and then: a sign-out or a changed
// group ends a live view that is already open.
func (v *viewer) may(perm string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if now := v.d.Now(); now.Sub(v.checked) >= v.d.LiveRecheck {
		p, err := v.d.Auth.Resolve(v.r)
		if err != nil {
			return err
		}
		v.who, v.checked = auth.WithPrincipal(v.r.Context(), p), now
	}
	_, err := v.d.device(v.who, perm, v.id)
	return err
}

// ServeLive is a live view over one WebSocket: every new picture as a binary message, input the
// other way. With ?tiles=1 only the first is a whole picture, and later ones hold what changed (live.TileMark).
// The viewer answers each picture with "next"; without answers no more are sent, and
// the device stops by itself. Whoever sends "sound" also gets what the device plays, once a
// start_live_share command turned that on there.
func (d *Deps) ServeLive(w http.ResponseWriter, r *http.Request, id string) {
	v := &viewer{d: d, r: r, id: id, name: r.URL.Query().Get("viewer")}
	if len(v.name) > 64 {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	if err := v.may("devices.screen"); err != nil {
		code := http.StatusInternalServerError
		var se huma.StatusError
		if errors.As(err, &se) {
			code = se.GetStatus()
		}
		http.Error(w, http.StatusText(code), code)
		return
	}
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: d.Hub.OriginPatterns})
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(64 << 10)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	v.in = d.Rooms.Join(id, v.name)
	defer d.Rooms.Leave(v.in)
	go v.tell(ctx, ws)
	ready := make(chan struct{}, liveAhead)
	for range liveAhead {
		ready <- struct{}{}
	}
	var lost atomic.Bool // the viewer needs a whole picture
	go func() {
		defer cancel()
		mute := func() {}
		defer func() { mute() }()
		for {
			var m liveMessage
			if wsjson.Read(ctx, ws, &m) != nil {
				return
			}
			switch m.Type {
			case "next":
				if m.Whole {
					lost.Store(true)
				}
				select {
				case ready <- struct{}{}:
				default:
				}
			case "sound":
				mute()
				if m.On {
					mute = v.listen(ctx, ws)
				}
			case "input":
				if err := v.input(ctx, m.Data); err != nil {
					_ = wsjson.Write(ctx, ws, liveMessage{Type: "input_failed", Error: err.Error()})
				}
			}
		}
	}()
	go func() { // a group that changed, or somebody who was signed out
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(v.d.LiveRecheck):
				v.recheckControl(ctx)
			}
		}
	}()
	go func() { // a viewer that vanished without a word
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(20 * time.Second):
			}
			pctx, done := context.WithTimeout(ctx, 10*time.Second)
			err := ws.Ping(pctx)
			done()
			if err != nil {
				cancel()
				return
			}
		}
	}()
	next := d.Live.Next
	if r.URL.Query().Get("tiles") == "1" {
		next = d.Live.NextTiles
	}
	var seen int64
	var from string // the user account of the device that picture number seen came from
	for {
		select {
		case <-ctx.Done():
			return
		case <-ready:
		}
		for sent := false; !sent; {
			if v.may("devices.screen") != nil {
				_ = ws.Close(websocket.StatusPolicyViolation, "not allowed any more")
				return
			}
			// Asked every time: another user account of the device may have come to the screen.
			use, err := d.Devices.InUse(ctx, id)
			if err != nil {
				return
			}
			if lost.Swap(false) || use != from {
				seen, from = 0, use
			}
			wait, done := context.WithTimeout(ctx, liveWait)
			img, seq := next(wait, use, seen, d.Now)
			done()
			if ctx.Err() != nil {
				return
			}
			if img == nil {
				continue
			}
			wctx, done := context.WithTimeout(ctx, 30*time.Second)
			err = ws.Write(wctx, websocket.MessageBinary, img)
			done()
			if err != nil {
				return
			}
			seen, sent = seq, true
		}
	}
}

// tell sends who watches and who is in control, at first and whenever that changes.
func (v *viewer) tell(ctx context.Context, ws *websocket.Conn) {
	var last live.State
	for {
		if s := v.d.Rooms.State(v.in); s != last {
			last = s
			if wsjson.Write(ctx, ws, struct {
				Type string `json:"type"`
				live.State
			}{"state", s}) != nil {
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-v.in.Changed:
		}
	}
}

// listen starts sound; what it returns ends that.
func (v *viewer) listen(ctx context.Context, ws *websocket.Conn) (mute func()) {
	on, mute := context.WithCancel(ctx)
	go v.sound(on, ctx, ws)
	return mute
}

// sound sends what the device plays until on ends. ctx is the connection's: ending a message half
// way would close that.
func (v *viewer) sound(on, ctx context.Context, ws *websocket.Conn) {
	var seen int64
	for on.Err() == nil {
		if v.may("devices.screen") != nil {
			_ = ws.Close(websocket.StatusPolicyViolation, "not allowed any more")
			return
		}
		use, err := v.d.Devices.InUse(ctx, v.id)
		if err != nil {
			return
		}
		wait, done := context.WithTimeout(on, liveWait)
		b, seq := v.d.Live.NextSound(wait, use, seen)
		done()
		seen = seq
		if b == nil || on.Err() != nil {
			continue
		}
		wctx, done := context.WithTimeout(ctx, 30*time.Second)
		err = ws.Write(wctx, websocket.MessageBinary, b)
		done()
		if err != nil {
			return
		}
	}
}

func (v *viewer) input(ctx context.Context, raw json.RawMessage) error {
	if err := v.may("devices.control"); err != nil {
		return err
	}
	in, err := readInput(raw)
	if err != nil {
		return err
	}
	if !v.d.Rooms.May(v.id, v.name) {
		return huma.Error409Conflict("not_in_control")
	}
	return v.d.sendInput(ctx, v.id, in)
}

// sendInput passes input on to the account on the device's screen while it shares that.
func (d *Deps) sendInput(ctx context.Context, id string, in LiveInput) error {
	use, err := d.Devices.InUse(ctx, id)
	if err != nil {
		return err
	}
	if !d.Live.Sharing(use, d.Now()) {
		return huma.Error409Conflict("the device is not sharing its screen")
	}
	if err := d.Hub.SendDevice(ctx, use, "live_input", in); err != nil {
		return huma.Error409Conflict(err.Error())
	}
	return nil
}
