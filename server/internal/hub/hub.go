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
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/Cerothen/themis/server/internal/devices"
)

// Message is the envelope used in both directions.
type Message struct {
	Type string          `json:"type"`
	ID   string          `json:"id,omitempty"`
	Data json.RawMessage `json:"data,omitempty"`
}

type conn struct {
	ws *websocket.Conn
	mu sync.Mutex
	// sees limits child-specific events for guardians who only look after some children; nil sees all.
	sees func(childID string) bool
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
	// Frame, if set, takes a live-view picture that a device sent, and reports whether anyone still watches.
	Frame func(deviceID string, jpeg []byte) bool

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

// Event sends an event to every connected guardian.
func (h *Hub) Event(typ string, data any) { h.EventAbout(typ, data, "") }

// EventAbout sends an event about one child only to guardians who may see that child.
func (h *Hub) EventAbout(typ string, data any, childID string) {
	b, _ := json.Marshal(data)
	h.mu.Lock()
	targets := make([]*conn, 0, len(h.admins))
	for c := range h.admins {
		if childID == "" || c.sees == nil || c.sees(childID) {
			targets = append(targets, c)
		}
	}
	h.mu.Unlock()
	for _, c := range targets {
		_ = c.send(context.Background(), Message{Type: typ, Data: b})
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
		_ = c.send(context.Background(), Message{Type: typ})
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
			h.Event("command.updated", updated)
		}
	}
}

func keepalive(ctx context.Context, ws *websocket.Conn) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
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
	c := &conn{ws: ws}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	h.mu.Lock()
	old := h.devConn[deviceID]
	h.devConn[deviceID] = c
	h.mu.Unlock()
	if old != nil {
		// In the background: a dead one takes seconds to close.
		go old.ws.Close(websocket.StatusPolicyViolation, "replaced by a newer connection")
	}
	h.Devices.Touch(ctx, deviceID)
	h.Event("device.status", map[string]any{"id": deviceID, "online": true})
	defer func() {
		h.mu.Lock()
		if h.devConn[deviceID] == c {
			delete(h.devConn, deviceID)
		}
		h.mu.Unlock()
		h.Event("device.status", map[string]any{"id": deviceID, "online": false})
	}()

	go keepalive(ctx, ws)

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
			answer, _ := json.Marshal(map[string]bool{"keepSharing": h.Frame(deviceID, b)})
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
					h.Event("device.status", map[string]any{"id": deviceID, "online": true, "controlTier": st.ControlTier, "battery": st.Battery})
				}
			}
		case "pong", "ping":
		default:
			slog.Debug("unknown device message", "type", m.Type, "device", deviceID)
		}
	}
}

// ServeGuardian streams events to a signed-in guardian until the socket closes.
// sees is nil for guardians who see every child.
func (h *Hub) ServeGuardian(w http.ResponseWriter, r *http.Request, sees func(childID string) bool) {
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: h.OriginPatterns})
	if err != nil {
		return
	}
	c := &conn{ws: ws, sees: sees}
	h.mu.Lock()
	h.admins[c] = struct{}{}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.admins, c)
		h.mu.Unlock()
	}()
	ctx := ws.CloseRead(r.Context())
	keepalive(ctx, ws)
}
