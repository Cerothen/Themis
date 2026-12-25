package live

import (
	"errors"
	"sync"
	"time"
)

// Away is how long whoever is in control may be without a connection before control ends.
const Away = 5 * time.Second

// ErrInControl: somebody else controls the device.
var ErrInControl = errors.New("in_control")

// State is what everybody who watches a device is told.
type State struct {
	Viewers    int    `json:"viewers"`              // open live views, this one included
	Controller string `json:"controller,omitempty"` // name of the person in control
	Mine       bool   `json:"mine"`                 // it is this live view
	Paused     bool   `json:"paused"`               // the rules are paused until control ends
}

type holder struct {
	viewer, user, name string
	paused             bool
}

type room struct {
	watchers map[*Watcher]struct{}
	holder   *holder
}

// Watcher is one open live view. Changed gets a value when its State may be another.
type Watcher struct {
	Changed chan struct{}

	device, viewer string
}

// Rooms know who watches each device and which one of them is in control. They live in memory only,
// and the zero value is ready.
type Rooms struct {
	// Lost is called when whoever was in control stayed away.
	Lost func(device, user string)

	mu    sync.Mutex
	rooms map[string]*room
	order sync.Map // *sync.Mutex by device
}

// Lock is held while a decision here turns into a command, so that a device gets the commands in the
// order of the decisions. Each device has its own: one that takes in nothing holds up no other.
func (r *Rooms) Lock(device string) (unlock func()) {
	m, _ := r.order.LoadOrStore(device, &sync.Mutex{})
	m.(*sync.Mutex).Lock()
	return m.(*sync.Mutex).Unlock
}

func (r *Rooms) get(device string) *room {
	if r.rooms == nil {
		r.rooms = map[string]*room{}
	}
	x := r.rooms[device]
	if x == nil {
		x = &room{watchers: map[*Watcher]struct{}{}}
		r.rooms[device] = x
	}
	return x
}

// tell is for after a change; it also forgets a room that nobody needs.
func (r *Rooms) tell(device string) {
	x := r.get(device)
	if len(x.watchers) == 0 && x.holder == nil {
		delete(r.rooms, device)
	}
	for w := range x.watchers {
		select {
		case w.Changed <- struct{}{}:
		default:
		}
	}
}

func (x *room) connected(viewer string) bool {
	for w := range x.watchers {
		if w.viewer == viewer {
			return true
		}
	}
	return false
}

// Join adds an open live view. viewer is a name that it made up for itself, or "".
func (r *Rooms) Join(device, viewer string) *Watcher {
	r.mu.Lock()
	defer r.mu.Unlock()
	w := &Watcher{Changed: make(chan struct{}, 1), device: device, viewer: viewer}
	r.get(device).watchers[w] = struct{}{}
	r.tell(device)
	return w
}

// Leave removes it. If it was in control, it has a moment to come back.
func (r *Rooms) Leave(w *Watcher) {
	r.mu.Lock()
	defer r.mu.Unlock()
	x := r.get(w.device)
	delete(x.watchers, w)
	if x.holder != nil && x.holder.viewer == w.viewer {
		r.expect(w.device, w.viewer)
	}
	r.tell(w.device)
}

// expect ends the control of a viewer that has no connection after a while.
func (r *Rooms) expect(device, viewer string) {
	time.AfterFunc(Away, func() {
		r.mu.Lock()
		x := r.get(device)
		h := x.holder
		gone := h != nil && h.viewer == viewer && !x.connected(viewer)
		if gone {
			x.holder = nil
		}
		r.tell(device)
		r.mu.Unlock()
		if gone && r.Lost != nil {
			r.Lost(device, h.user)
		}
	})
}

// State is what a watcher should know now.
func (r *Rooms) State(w *Watcher) State {
	r.mu.Lock()
	defer r.mu.Unlock()
	x := r.get(w.device)
	s := State{Viewers: len(x.watchers)}
	if h := x.holder; h != nil {
		s.Controller, s.Mine, s.Paused = h.name, h.viewer == w.viewer, h.paused
	}
	return s
}

// Take gives control to a viewer. When another one that is connected has it, that needs over. The
// rules stay paused if they were.
func (r *Rooms) Take(device, viewer, user, name string, over bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	x := r.get(device)
	defer r.tell(device)
	h := x.holder
	if h != nil && h.viewer != viewer && !over && x.connected(h.viewer) {
		return ErrInControl
	}
	x.holder = &holder{viewer: viewer, user: user, name: name, paused: h != nil && h.paused}
	if !x.connected(viewer) {
		r.expect(device, viewer)
	}
	return nil
}

// Give ends control if this viewer has it.
func (r *Rooms) Give(device, viewer string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if x := r.get(device); x.holder != nil && x.holder.viewer == viewer {
		x.holder = nil
	}
	r.tell(device)
}

// Pause notes whether the rules are paused for as long as somebody is in control.
func (r *Rooms) Pause(device string, on bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if x := r.get(device); x.holder != nil {
		x.holder.paused = on
	}
	r.tell(device)
}

// Control reports whether somebody is in control, as which user, and whether the rules are paused.
func (r *Rooms) Control(device string) (user string, held, paused bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if x := r.rooms[device]; x != nil && x.holder != nil {
		return x.holder.user, true, x.holder.paused
	}
	return "", false, false
}

// May reports whether input from a viewer counts. One without a name does while nobody is in control.
func (r *Rooms) May(device, viewer string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	x := r.rooms[device]
	if x == nil || x.holder == nil {
		return viewer == ""
	}
	return viewer != "" && x.holder.viewer == viewer
}

// Watched reports whether anybody watches.
func (r *Rooms) Watched(device string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	x := r.rooms[device]
	return x != nil && len(x.watchers) > 0
}

// Others reports whether anybody watches besides this viewer.
func (r *Rooms) Others(device, viewer string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if x := r.rooms[device]; x != nil {
		for w := range x.watchers {
			if w.viewer != viewer {
				return true
			}
		}
	}
	return false
}
