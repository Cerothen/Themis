// Package hub keeps live WebSocket connections to devices and to signed-in
// guardians. Devices receive queued commands; guardians receive events.
package hub

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/live"
)

// Message is the envelope used in both directions.
type Message struct {
	Type string          `json:"type"`
	ID   string          `json:"id,omitempty"`
	Data json.RawMessage `json:"data,omitempty"`
}

type conn struct {
	ws  *websocket.Conn
	mu  sync.Mutex
	who atomic.Pointer[auth.Principal] // of a guardian, as looked up last
	out chan Message                   // what goes to everybody, on its way to this one
}

// waiting is how many messages may wait for a connection that reads slowly.
const waiting = 256

// newConn starts sending what post is given, until ctx ends.
func newConn(ctx context.Context, ws *websocket.Conn) *conn {
	c := &conn{ws: ws, out: make(chan Message, waiting)}
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case m := <-c.out:
				if c.send(ctx, m) != nil {
					_ = ws.CloseNow()
					return
				}
			}
		}
	}()
	return c
}

// post sends a message in the background, so that nobody waits for a connection that doesn't
// read. One that falls too far behind is closed; it connects again and asks for everything.
func (c *conn) post(m Message) {
	select {
	case c.out <- m:
	default:
		go c.ws.CloseNow()
	}
}

func (c *conn) send(ctx context.Context, m Message) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return wsjson.Write(wctx, c.ws, m)
}

// answerTime is how long a device has to answer a ping.
const answerTime = 8 * time.Second

// Hub is safe for concurrent use.
type Hub struct {
	Devices *devices.Service
	// OriginPatterns lists extra hosts allowed to open the guardian socket.
	OriginPatterns []string
	// Waker, if set, is asked to wake a device that has a command but no live connection.
	Waker interface{ Wake(deviceID string) }
	// Frame, if set, takes a live-view picture that a device sent, or what changed in it, and reports
	// whether anyone still watches and whether the next has to be a whole picture.
	Frame func(deviceID string, b []byte) (keep, whole bool)
	// Sound, if set, takes the sound of a live view that a device sent. The device gets no answer.
	Sound func(deviceID string, b []byte)

	mu      sync.Mutex
	devConn map[string]*conn
	admins  map[*conn]struct{}
}

// New returns an empty hub.
func New(d *devices.Service) *Hub {
	return &Hub{Devices: d, devConn: map[string]*conn{}, admins: map[*conn]struct{}{}}
}

// Online reports whether a device has a live connection.
func (h *Hub) Online(deviceID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, ok := h.devConn[deviceID]
	return ok
}

// Reachable is Online after a look at the connection: a phone that lost its network leaves one
// behind that looks open until the next ping. A dead one is closed.
func (h *Hub) Reachable(ctx context.Context, deviceID string) bool {
	h.mu.Lock()
	c := h.devConn[deviceID]
	h.mu.Unlock()
	return c != nil && c.alive(ctx)
}

func (c *conn) alive(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, answerTime)
	defer cancel()
	if err := c.ws.Ping(ctx); err != nil {
		_ = c.ws.CloseNow()
		return false
	}
	return true
}

// Event sends an event to every connected guardian. It must not hold anything that not everybody
// may know: use EventDevice or EventFor for what is about a device or a child.
func (h *Hub) Event(typ string, data any) {
	h.EventFor(typ, data, func(*auth.Principal) bool { return true })
}

// EventDevice sends an event to the guardians who may see a device.
func (h *Hub) EventDevice(typ string, data any, deviceID string) {
	h.EventFor(typ, data, func(p *auth.Principal) bool { return p.CanSeeDevice(deviceID) })
}

// EventFor sends an event to the guardians that may accepts.
func (h *Hub) EventFor(typ string, data any, may func(*auth.Principal) bool) {
	b, _ := json.Marshal(data)
	h.mu.Lock()
	targets := make([]*conn, 0, len(h.admins))
	for c := range h.admins {
		if may(c.who.Load()) {
			targets = append(targets, c)
		}
	}
	h.mu.Unlock()
	for _, c := range targets {
		c.post(Message{Type: typ, Data: b})
	}
}

// NotifyDevices sends a message with no data to every connected device.
func (h *Hub) NotifyDevices(typ string) { h.NotifyOtherDevices(typ, "") }

// NotifyOtherDevices sends an event to every connected device except one.
func (h *Hub) NotifyOtherDevices(typ, except string) {
	h.mu.Lock()
	targets := make([]*conn, 0, len(h.devConn))
	for id, c := range h.devConn {
		if id != except {
			targets = append(targets, c)
		}
	}
	h.mu.Unlock()
	for _, c := range targets {
		c.post(Message{Type: typ})
	}
}

// ErrOffline means the device has no live connection.
var ErrOffline = errors.New("the device is not connected")

// SendDevice sends one message straight to a connected device (not queued, not stored).
func (h *Hub) SendDevice(ctx context.Context, deviceID, typ string, data any) error {
	h.mu.Lock()
	c := h.devConn[deviceID]
	h.mu.Unlock()
	if c == nil {
		return ErrOffline
	}
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return c.send(ctx, Message{Type: typ, Data: b})
}

// Deliver pushes a command to its device if connected.
func (h *Hub) Deliver(ctx context.Context, cmd *devices.Command) {
	h.mu.Lock()
	c := h.devConn[cmd.DeviceID]
	h.mu.Unlock()
	if c == nil {
		if h.Waker != nil {
			h.Waker.Wake(cmd.DeviceID)
		}
		return
	}
	b, _ := json.Marshal(cmd)
	err := c.send(ctx, Message{Type: "command", ID: cmd.ID, Data: b})
	if err != nil && h.Waker != nil {
		// The connection died without a word, as phones do; the command waits for the next one.
		h.Waker.Wake(cmd.DeviceID)
	}
	if err == nil {
		// Sending into a dead connection looks like success for a while. If nothing comes back, the
		// command, which stays pending until it is answered, is announced with a push.
		if h.Waker != nil {
			go func() {
				if !c.alive(context.WithoutCancel(ctx)) {
					h.Waker.Wake(cmd.DeviceID)
				}
			}()
		}
		_ = h.Devices.MarkDelivered(ctx, cmd.ID)
		if updated, err := h.Devices.Command(ctx, cmd.ID); err == nil {
			h.EventDevice("command.updated", map[string]string{"id": updated.ID, "deviceId": updated.DeviceID, "status": updated.Status}, updated.DeviceID)
		}
	}
}

// keepalive pings until the connection is gone, or still says that it should be closed.
func keepalive(ctx context.Context, ws *websocket.Conn, still func() bool) {
	t := time.NewTicker(recheck)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if still != nil && !still() {
				_ = ws.Close(websocket.StatusPolicyViolation, "signed out")
				return
			}
			pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := ws.Ping(pctx)
			cancel()
			if err != nil {
				ws.CloseNow()
				return
			}
		}
	}
}

// ServeDevice runs a device connection until it closes.
func (h *Hub) ServeDevice(w http.ResponseWriter, r *http.Request, deviceID string) {
	ws, err := websocket.Accept(w, r, nil) // devices are not browsers; no Origin check needed
	if err != nil {
		return
	}
	ws.SetReadLimit(1 << 20)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	c := newConn(ctx, ws)

	h.mu.Lock()
	old := h.devConn[deviceID]
	h.devConn[deviceID] = c
	h.mu.Unlock()
	if old != nil {
		// In the background: a dead one takes seconds to close.
		go old.ws.Close(websocket.StatusPolicyViolation, "replaced by a newer connection")
	}
	h.Devices.Touch(ctx, deviceID)
	h.EventDevice("device.status", map[string]any{"id": deviceID, "online": true}, deviceID)
	defer func() {
		h.mu.Lock()
		if h.devConn[deviceID] == c {
			delete(h.devConn, deviceID)
		}
		h.mu.Unlock()
		h.EventDevice("device.status", map[string]any{"id": deviceID, "online": false}, deviceID)
	}()

	go keepalive(ctx, ws, nil)

	// Flush anything queued while the device was away, oldest first.
	if pending, err := h.Devices.Commands(ctx, deviceID, true, 200); err == nil {
		for i := len(pending) - 1; i >= 0; i-- {
			cmd := pending[i]
			h.Deliver(ctx, &cmd)
		}
	}

	for {
		kind, b, err := ws.Read(ctx)
		if err != nil {
			return
		}
		if kind == websocket.MessageBinary {
			if h.Frame == nil || len(b) == 0 {
				continue
			}
			if live.IsSound(b) {
				if h.Sound != nil {
					h.Sound(deviceID, b)
				}
				continue
			}
			keep, whole := h.Frame(deviceID, b)
			answer, _ := json.Marshal(map[string]bool{"keepSharing": keep, "whole": whole})
			if c.send(ctx, Message{Type: "live_ack", Data: answer}) != nil {
				return
			}
			continue
		}
		var m Message
		if json.Unmarshal(b, &m) != nil {
			return
		}
		h.Devices.Touch(ctx, deviceID)
		switch m.Type {
		case "status":
			var st devices.Status
			if json.Unmarshal(m.Data, &st) == nil {
				st.Users = nil // accounts come and go with the check-in
				if _, _, err := h.Devices.Checkin(ctx, deviceID, st); err == nil {
					h.EventDevice("device.status", map[string]any{"id": deviceID, "online": true, "controlTier": st.ControlTier, "battery": st.Battery}, deviceID)
				}
			}
		case "pong", "ping":
		default:
			slog.Debug("unknown device message", "type", m.Type, "device", deviceID)
		}
	}
}

// recheck is how often an open connection of a guardian is asked who it belongs to.
var recheck = 30 * time.Second

// CheckEvery changes that for a test; call what it returns to set it back.
func CheckEvery(d time.Duration) func() {
	old := recheck
	recheck = d
	return func() { recheck = old }
}

// perPerson is how many pages one person may have open at once.
const perPerson = 100

// ServeGuardian streams events to a signed-in guardian until the socket closes. who looks the
// person up; it is asked again now and then, so that a sign-out or a changed group counts for
// connections that are already open.
func (h *Hub) ServeGuardian(w http.ResponseWriter, r *http.Request, who func() *auth.Principal) {
	p := who()
	if p == nil {
		http.Error(w, "sign in required", http.StatusUnauthorized)
		return
	}
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: h.OriginPatterns})
	if err != nil {
		return
	}
	ctx := ws.CloseRead(r.Context())
	c := newConn(ctx, ws)
	c.who.Store(p)
	h.mu.Lock()
	n := 0
	for o := range h.admins {
		if o.who.Load().UserID == p.UserID {
			n++
		}
	}
	if n >= perPerson {
		h.mu.Unlock()
		_ = ws.Close(websocket.StatusTryAgainLater, "too many open pages")
		return
	}
	h.admins[c] = struct{}{}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.admins, c)
		h.mu.Unlock()
	}()
	keepalive(ctx, ws, func() bool {
		p := who()
		if p != nil {
			c.who.Store(p)
		}
		return p != nil
	})
}
