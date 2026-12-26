package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Cerothen/themis/agents/windows/api"
)

type outcome struct {
	ok   bool
	body map[string]any
}

func said(text string) map[string]any {
	if text == "" {
		return map[string]any{}
	}
	return map[string]any{"message": text}
}

// fetchCommands starts what parents asked for, each on its own so a long transfer holds nothing up.
// Each runs once; its result is sent again if the server didn't get it.
func (a *Agent) fetchCommands(ctx context.Context) error {
	list, err := a.Client.Commands(ctx)
	if err != nil {
		return err
	}
	waiting := map[string]bool{}
	for _, c := range list {
		waiting[c.ID] = true
		if _, busy := a.running.LoadOrStore(c.ID, true); busy {
			continue
		}
		go func() {
			defer a.running.Delete(c.ID)
			a.handle(ctx, c)
		}()
	}
	a.done.Range(func(id, _ any) bool {
		if !waiting[id.(string)] {
			a.done.Delete(id)
		}
		return true
	})
	return nil
}

func (a *Agent) handle(ctx context.Context, c api.Command) {
	a.log.Info("command", "kind", c.Kind, "id", c.ID)
	if c.Kind == "offboard" || c.Kind == "wipe" {
		// The server forgets the computer once it has the result, so that goes first; if it can't
		// be sent, the command waits for the next check-in.
		text := "Themis removes itself from this computer"
		if c.Kind == "wipe" {
			text = "Erasing the computer"
		}
		if err := a.Client.CommandResult(ctx, c.ID, true, said(text)); err != nil {
			a.log.Warn("could not confirm "+c.Kind, "err", err)
			return
		}
		a.end(c.Kind == "wipe")
		return
	}
	r, ok := a.done.Load(c.ID)
	if !ok {
		body, err := a.run(ctx, c)
		if err != nil {
			a.log.Warn("command failed", "kind", c.Kind, "err", err)
			body = map[string]any{"error": err.Error()}
		}
		r = outcome{err == nil, body}
		a.done.Store(c.ID, r)
	}
	a.save(true)
	poke(a.wake)
	if err := a.Client.CommandResult(ctx, c.ID, r.(outcome).ok, r.(outcome).body); err != nil {
		a.log.Warn("result not sent yet", "kind", c.Kind, "err", err)
	}
}

type payload struct {
	Minutes                                        int
	Percent                                        *int
	Seconds                                        int64
	Size                                           int64
	Approved, FullScreen, Control                  bool
	Sound, Pause                                   *bool
	Package, Password, Name, Key                   string
	ID, Source, Manager, Query, TerminalID, Prompt string
	File                                           *api.AppFile
	Title, Body, ChildID, Path, TransferID, SHA256 string
}

var errNoSeat = errors.New("nobody is using the computer right now")

// errOwn: without its own agent the computer would be out of control.
var errOwn = errors.New("this app manages the computer and can't be suspended or removed as an app")

func (a *Agent) run(ctx context.Context, c api.Command) (map[string]any, error) {
	var p payload
	if len(c.Payload) > 0 {
		if err := json.Unmarshal(c.Payload, &p); err != nil {
			return nil, err
		}
	}
	a.mu.Lock()
	seat := a.seat
	a.mu.Unlock()
	if strings.HasPrefix(c.Kind, "file_") {
		return a.files(ctx, c.Kind, p)
	}
	set := func(f func()) (map[string]any, error) {
		a.mu.Lock()
		f()
		a.dirty = true
		a.mu.Unlock()
		return said(""), nil
	}
	text := func(s string, err error) (map[string]any, error) { return said(s), err }
	switch c.Kind {
	case "install_app", "package_list", "package_search", "package_update", "package_uninstall", "install_manager":
		return a.software(ctx, c, p, seat)
	case "start_terminal":
		return text("", a.terminal(p.TerminalID, p.Prompt))
	case "lock":
		if seat.Account == "" {
			return said("Nobody is signed in to Windows"), nil
		}
		return text("", a.os.Lock(seat))
	case "sync":
		poke(a.due)
		return said(""), nil
	case "pause_restrictions":
		n := min(max(p.Minutes, 1), 24*60)
		if p.Minutes == 0 {
			n = 60
		}
		return set(func() { a.s.Paused = a.Now().Add(time.Duration(n) * time.Minute) })
	case "resume_restrictions":
		return set(func() { a.s.Paused, a.lifted = time.Time{}, false })
	case "suspend_app", "unsuspend_app":
		if p.Package == "" {
			return nil, errors.New("package is missing")
		}
		if p.Package == Self {
			return nil, errOwn
		}
		poke(a.due) // the list of apps tells it
		return set(func() {
			if c.Kind == "suspend_app" {
				a.s.Suspended[p.Package] = true
			} else {
				delete(a.s.Suspended, p.Package)
			}
		})
	case "rotate_pin":
		return text("", a.syncRules(ctx))
	case "answer_time_request":
		// The server already recorded any time it gave.
		if a.concerns(p.ChildID) {
			if p.Approved {
				a.tell("time_more", "time_yes", int64(p.Minutes))
			} else {
				a.tell("time_not_now", "time_no")
			}
		}
		a.toldNow()
		return text("", errors.Join(a.syncShared(ctx), a.syncRules(ctx)))
	case "adjust_time":
		if n := p.Seconds / 60; n != 0 && a.concerns(p.ChildID) {
			if n > 0 {
				a.tell("time_more", "", n)
			} else {
				a.tell("time_less", "", -n)
			}
		}
		a.toldNow()
		return text("", a.syncShared(ctx))
	case "allow_install":
		n := min(max(p.Minutes, 1), 24*60)
		if p.Minutes == 0 {
			n = 30
		}
		if _, err := set(func() {
			a.s.Install = &installWindow{p.ChildID, p.Package, a.Now().Add(time.Duration(n) * time.Minute)}
		}); err != nil {
			return nil, err
		}
		a.tell("install_yes", "install_yes_text", int64(n))
		return text("", a.syncRules(ctx))
	case "uninstall_app":
		if p.Package == Self {
			return nil, errOwn
		}
		return text(a.os.Uninstall(p.Package))
	case "set_lock_password":
		if seat.Account == "" {
			return nil, errNoSeat
		}
		if err := a.os.SetPassword(seat, p.Password); err != nil {
			return nil, err
		}
		if p.Password == "" {
			return said("Password of " + seat.Name + " removed"), nil
		}
		return said("Password of " + seat.Name + " set"), nil
	case "update_app":
		if a.system() != "windows" {
			return nil, errors.New("this app is updated from the App Store, TestFlight or Xcode")
		}
		return text(a.update(ctx, true))
	case "ring":
		a.os.Ring(true)
		return said(""), nil
	case "stop_ring":
		a.os.Ring(false)
		return said(""), nil
	case "find_nearby":
		return a.findNearby()
	case "set_volume":
		v, ok := a.os.(Player)
		switch {
		case !ok:
			return nil, errors.New("no app may change the volume here")
		case p.Percent == nil:
			return nil, errors.New("percent is missing")
		case seat.Account == "":
			return nil, errNoSeat
		}
		return text(v.SetVolume(seat, min(max(*p.Percent, 0), 100)))
	case "create_user":
		if strings.TrimSpace(p.Name) == "" {
			return nil, errors.New("name is missing")
		}
		defer poke(a.due)
		return text(a.os.CreateUser(strings.TrimSpace(p.Name)))
	case "remove_user":
		defer poke(a.due)
		return text(a.os.RemoveUser(p.Key))
	case "message":
		if !seat.Active() && a.system() != "ios" { // a phone shows a notification at any time
			return nil, errNoSeat
		}
		if p.FullScreen {
			a.pages.message(p.Title, p.Body)
			return text("", a.os.Open(seat, "message"))
		}
		a.os.Notify(seat, p.Title, p.Body)
		return said(""), nil
	case "screenshot":
		if !seat.Active() {
			return nil, errNoSeat
		}
		jpeg, err := a.os.Screenshot(seat, Picture{Width: 1600, Quality: 72})
		if err != nil {
			return nil, err
		}
		a.tell("captured", "captured_text")
		id, err := a.Client.Screenshot(ctx, c.ID, jpeg)
		if err != nil {
			return nil, err
		}
		return map[string]any{"screenshotId": id}, nil
	case "start_live_share":
		if !seat.Active() {
			return nil, errNoSeat
		}
		a.share(p.Control, p.Sound, p.Pause)
		return said(""), nil
	case "stop_live_share":
		return set(func() { a.sharing = false })
	case "start_logs":
		if !Debug {
			return nil, errors.New("only debug builds keep a log")
		}
		go a.streamLogs()
		return said(""), nil
	}
	return nil, fmt.Errorf("a computer can't do this (%s)", c.Kind)
}

// concerns reports whether a message about a child is for whoever sits here.
func (a *Agent) concerns(child string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.child()
	return c != nil && c.ID == child
}

// toldNow: the parent's own notice already told the child about this time.
func (a *Agent) toldNow() {
	a.mu.Lock()
	a.toldTime = time.Now()
	a.mu.Unlock()
}

// share sends pictures of the screen until nobody watches any more. sound switches sound on or off,
// and pause lifts the rules until control ends; nil leaves them as they are, which is off when a
// live view begins.
func (a *Agent) share(control bool, sound, pause *bool) {
	a.mu.Lock()
	already, same := a.sharing, a.sharing && a.live == control
	a.sharing, a.live = true, control
	was := already && a.loud
	a.loud = was
	if sound != nil {
		_, can := a.os.(Listener)
		a.loud = *sound && can
	}
	louder := a.loud && !was
	a.lifted = already && a.lifted
	if pause != nil {
		a.lifted = *pause
	}
	a.lifted = a.lifted && control
	if !already {
		a.shares++
	}
	mine, seat := a.shares, a.seat
	a.mu.Unlock()
	switch {
	case same:
	case control:
		a.tell("live_control", "live_control_text")
	default:
		a.tell("live_view", "live_view_text")
	}
	if louder {
		a.tell("live_view", "live_sound_text")
	}
	if already {
		return
	}
	a.log.Info("live view started", "account", seat.Name, "control", control)
	go func() {
		go a.sounds(mine)
		a.pictures(mine)
		a.mu.Lock()
		newer := a.shares != mine // stopped and started again at once
		if !newer {
			a.sharing, a.live, a.loud, a.lifted = false, false, false, false
		}
		a.mu.Unlock()
		if newer {
			return
		}
		poke(a.wake) // the rules may have been paused for it
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_ = a.Client.EndFrames(ctx)
		a.log.Info("live view ended")
		a.pages.changed()
	}()
}

// streamLogs sends the log until nobody reads it any more.
func (a *Agent) streamLogs() {
	if !a.logging.TryLock() {
		return
	}
	defer a.logging.Unlock()
	next, first := 0, true
	for {
		lines, to := a.Logs.from(next)
		if len(lines) > 0 || first {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			keep, err := a.Client.PutLogs(ctx, first, lines)
			cancel()
			if err != nil || !keep {
				return
			}
			next, first = to, false
		}
		time.Sleep(2 * time.Second)
	}
}
