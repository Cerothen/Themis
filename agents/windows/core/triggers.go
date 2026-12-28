package core

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/Cerothen/themis/agents/windows/rules"
)

// glance is how often to look at what needs no search: power, Wi-Fi and what is connected.
const glance = 5 * time.Second

// triggers is what is known about the policies that apply only at times (guarded by Agent.mu).
type triggers struct {
	clock   rules.TriggerClock
	wanted  map[string]rules.Trigger
	around  rules.Surroundings
	offline time.Duration              // since when, by the clock that never jumps; 0 with internet
	by      map[string][]rules.Trigger // which triggers made each policy apply
	at      time.Time                  // of the last look
	uptime  time.Duration              // the same
}

// watchTriggers finds out which policies with triggers apply. It only does anything while whoever
// uses the device has one, and only with somebody in front of the screen.
func (a *Agent) watchTriggers(ctx context.Context) {
	s, ok := a.os.(Senser)
	if !ok {
		return
	}
	t := time.NewTicker(glance)
	defer t.Stop()
	for {
		asked := false
		select {
		case <-ctx.Done():
			return
		case <-a.look:
			asked = true
		case <-t.C:
		}
		a.lookAround(s, asked)
	}
}

// wantedTriggers are the policies with triggers that matter for whoever uses the device (a.mu held).
func (a *Agent) wantedTriggers() map[string]rules.Trigger {
	out := map[string]rules.Trigger{}
	if a.received == nil || a.account().Exempt {
		return out
	}
	r := &a.received.NoChild
	if c := a.child(); c != nil {
		r = a.received.Child(c.ID)
	}
	if r == nil {
		return out
	}
	ids := r.Triggered()
	for _, t := range a.received.Triggers {
		if slices.Contains(ids, t.PolicyID) {
			out[t.PolicyID] = t.When
		}
	}
	return out
}

// lookAround looks when it is due, asked for, or when something changed that shows without a search.
func (a *Agent) lookAround(s Senser, asked bool) {
	a.mu.Lock()
	wanted, active := a.wantedTriggers(), a.seat.Active()
	if len(wanted) == 0 {
		a.triggers = triggers{}
		a.follow()
		a.mu.Unlock()
		return
	}
	// Other rules or another child: what was found for the ones before doesn't count.
	asked = asked || !reflect.DeepEqual(wanted, a.triggers.wanted)
	a.mu.Unlock()
	if !active {
		return
	}

	kinds := []string{}
	for _, kind := range rules.Kinds {
		for _, w := range wanted {
			if len(w.Leaves(kind)) > 0 && !slices.Contains(kinds, kind) {
				kinds = append(kinds, kind)
			}
		}
	}
	around, now := s.Around(kinds), a.os.Uptime()
	a.mu.Lock()
	t := &a.triggers
	switch {
	case !around.Offline:
		t.offline = 0
	case t.offline == 0:
		t.offline = now
	}
	around.Offline = around.Offline && now-t.offline >= rules.OfflineAfter
	due := asked || now >= t.clock.Next() || !reflect.DeepEqual(around, t.around)
	a.mu.Unlock()
	if !due {
		return
	}
	// The quicker search first: often the other isn't needed after it.
	found := around
	unsure := func(kind string, kinds ...string) (out []rules.Trigger) {
		for _, w := range wanted {
			if w.NeedsSearch(found, kinds...) {
				out = append(out, w.Leaves(kind)...)
			}
		}
		return out
	}
	networks := unsure(rules.WifiSeen, rules.WifiSeen, rules.BluetoothSeen)
	if len(networks) > 0 {
		found.Networks = s.Networks()
	}
	search := unsure(rules.BluetoothSeen, rules.BluetoothSeen)
	if len(search) > 0 {
		found.Seen = s.Search(search)
	}
	known, met, by := []string{}, []string{}, map[string][]rules.Trigger{}
	for id, w := range wanted {
		known = append(known, id)
		if w.Met(found) {
			met = append(met, id)
			by[id] = w.MetLeaves(found)
		}
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	t.clock, t.wanted, t.around, t.at, t.uptime = t.clock.Looked(now, known, met), wanted, around, a.Now(), now
	for _, id := range t.clock.Active { // one that is missed for now still applies because of what was met before
		if _, ok := by[id]; !ok {
			by[id] = t.by[id]
		}
	}
	t.by = by
	a.log.Debug("looked for triggers", "met", len(met), "of", len(known), "searched", len(networks)+len(search), "seen", len(found.Seen), "networks", len(found.Networks), "active", len(t.clock.Active))
	a.follow()
}

// follow puts the rules in force that the policies with triggers make (a.mu held).
func (a *Agent) follow() {
	if a.received == nil {
		return
	}
	active := a.triggers.clock.Active
	if a.followed == a.received && slices.Equal(a.inForce, active) {
		return
	}
	if !slices.Equal(a.inForce, active) {
		names := []string{}
		for _, t := range a.received.Triggers {
			if slices.Contains(active, t.PolicyID) {
				names = append(names, t.Name)
			}
		}
		a.log.Info("policies by trigger", "active", strings.Join(names, ", "))
	}
	a.rules, a.filter, a.inForce, a.followed = a.received.During(active), nil, slices.Clone(active), a.received
	poke(a.wake)
}

// tapped looks again for a blocked app somebody opened, unless it just did (a.mu held).
func (a *Agent) tapped() {
	if a.os.Uptime()-a.triggers.uptime > 10*time.Second {
		poke(a.look)
	}
}

// findNearby tells a parent what can be chosen as a trigger.
func (a *Agent) findNearby() (map[string]any, error) {
	s, ok := a.os.(Senser)
	if !ok {
		return nil, errors.New("nothing can be found from this device")
	}
	wifi := s.Around([]string{rules.OnWifi}).Wifi
	networks := s.Networks()
	list, err := s.Everything()
	if err != nil && wifi == nil && len(networks) == 0 {
		return nil, err
	}
	if list == nil {
		list = []rules.Nearby{}
	}
	out := map[string]any{"bluetooth": list}
	if networks != nil {
		out["networks"] = networks[:min(len(networks), 60)]
	}
	if wifi != nil {
		out["wifi"] = wifi
	}
	return out, nil
}
