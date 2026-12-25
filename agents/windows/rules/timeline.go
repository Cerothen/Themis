package rules

import (
	"math"
	"slices"
	"strings"
	"time"
)

// Slot is the window governing a moment.
type Slot struct {
	Segment
	// Ref keys ledger entries: the same on every device for the same window.
	Ref string
	// Stale means it comes from the repeated week: the device has been offline longer than its bundle reaches.
	Stale bool
	// Extra is what was left of the time a parent granted in a window that has ended. It goes on while it is used.
	Extra bool
}

// Outside reports that the time is in no window at all.
func (s *Slot) Outside() bool { return strings.HasPrefix(s.Ref, "outside/") }

// refDay is the date a ref ends with; temporary windows have none.
func refDay(ref string) string {
	d := ref[strings.LastIndexByte(ref, '/')+1:]
	if _, err := time.Parse(time.DateOnly, d); err != nil {
		return ""
	}
	return d
}

// TempWindow is a temporary window a parent started on this device, kept until the bundle carries it.
type TempWindow struct {
	ID             string    `json:"id"`
	ChildID        string    `json:"childId"`
	Mode           string    `json:"mode"`
	LimitMinutes   int       `json:"limitMinutes"`
	EarningAllowed bool      `json:"earningAllowed"`
	AllowBank      bool      `json:"allowBank"`
	StartsAt       time.Time `json:"startsAt"`
	EndsAt         time.Time `json:"endsAt"`
	Uploaded       bool      `json:"uploaded,omitempty"`
}

func (t TempWindow) slot() *Slot {
	limited := t.Mode == TimeLimited
	ref := "temp/" + t.ID
	return &Slot{Ref: ref, Segment: Segment{Start: t.StartsAt, End: t.EndsAt, Mode: t.Mode, LimitMinutes: t.LimitMinutes,
		EarningAllowed: t.EarningAllowed && (limited || t.Mode == Unlimited), AllowBank: t.AllowBank && limited, WindowRef: ref}}
}

func within(s Segment, t time.Time) bool { return !t.Before(s.Start) && t.Before(s.End) }

// At finds which window applies. With the child's entries, granted time that outlasts its window
// counts too: it goes on from there wherever the child has no time otherwise, but not over a
// temporary window, which has rules of its own.
func At(c *Child, now time.Time, zone *time.Location, local []TempWindow, es []Entry) *Slot {
	slot := window(c, now, zone, local)
	if slot == nil || strings.HasPrefix(slot.Ref, "temp/") || !slices.ContainsFunc(es, func(e Entry) bool { return e.Kind == Granted }) {
		return slot
	}
	if n := Remaining(slot, es); slot.Mode == Unlimited || slot.Mode == Pause || n != nil && *n > 0 {
		return slot
	}
	seen := map[string]bool{slot.Ref: true}
	for next := slot; next.Start.After(now.Add(-24 * time.Hour)); {
		w := window(c, next.Start.Add(-time.Millisecond), zone, local)
		if w == nil {
			break
		}
		// A window that others only interrupt has not ended.
		if !seen[w.Ref] && w.Mode == TimeLimited && !slices.ContainsFunc(c.Segments, func(s Segment) bool { return s.WindowRef == w.Ref && s.Start.After(now) }) {
			if end := idleEnd(w.Ref, es); now.Before(end) && GrantedLeft(w, es) > 0 {
				ref := ExtraRef + w.Ref
				return &Slot{Ref: ref, Extra: true, Segment: Segment{Start: w.End, End: end, Mode: TimeLimited, LimitMinutes: w.LimitMinutes, WindowRef: ref}}
			}
		}
		seen[w.Ref] = true
		next = w
	}
	return slot
}

// window is the one that applies by itself. Of the temporary ones only the one started last counts,
// also once it is over. Past the bundle's end the plain week repeats by weekday.
func window(c *Child, now time.Time, zone *time.Location, local []TempWindow) *Slot {
	var last *Slot
	for _, t := range local {
		if t.ChildID != c.ID || c.has("temp/"+t.ID) {
			continue
		}
		if s := t.slot(); !s.Start.After(now) && (last == nil || s.Start.After(last.Start)) {
			last = s
		}
	}
	var slot *Slot
	if i := slices.IndexFunc(c.Segments, func(s Segment) bool { return within(s, now) }); i >= 0 {
		slot = &Slot{Segment: c.Segments[i], Ref: c.Segments[i].WindowRef}
	}
	temp := slot != nil && strings.HasPrefix(slot.Ref, "temp/")
	if last != nil && !(temp && slot.Start.After(last.Start)) {
		if within(last.Segment, now) {
			return last
		}
		// The window started here replaced this one for good, which the server doesn't know yet. The
		// plain week tells what is under it.
		if temp {
			if s := repeated(c, now, zone); s != nil {
				s.Stale = false
				return s
			}
		}
	}
	if slot != nil {
		return slot
	}
	return repeated(c, now, zone)
}

// limitMinutes is what a window allows by itself; not ok when it has no limit or isn't known.
func limitMinutes(c *Child, ref string, local []TempWindow) (int, bool) {
	for _, t := range local {
		if "temp/"+t.ID == ref {
			return t.LimitMinutes, t.Mode == TimeLimited
		}
	}
	for _, s := range c.Segments {
		if s.WindowRef == ref {
			return s.LimitMinutes, s.Mode == TimeLimited
		}
	}
	if d := refDay(ref); d != "" {
		day, _ := time.Parse(time.DateOnly, d)
		for _, s := range c.Week {
			sd := refDay(s.WindowRef)
			if t, err := time.Parse(time.DateOnly, sd); err == nil && t.Weekday() == day.Weekday() && strings.TrimSuffix(s.WindowRef, sd) == strings.TrimSuffix(ref, d) {
				return s.LimitMinutes, s.Mode == TimeLimited
			}
		}
	}
	return 0, false
}

// later are the windows with time of their own that began after a window ended, with their seconds.
// Temporary ones have rules of their own.
func later(c *Child, ref string, now time.Time, zone *time.Location, local []TempWindow) (out []Entry) {
	if slices.ContainsFunc(c.Segments, func(s Segment) bool { return s.WindowRef == ref && s.Start.After(now) }) {
		return nil
	}
	w := window(c, now, zone, local)
	for ; w != nil && w.Ref != ref; w = window(c, w.Start.Add(-time.Millisecond), zone, local) {
		if !w.Start.After(now.Add(-24 * time.Hour)) {
			return nil
		}
		if strings.HasPrefix(w.Ref, "temp/") || w.Mode != TimeLimited && w.Mode != Unlimited {
			continue
		}
		e := Entry{Kind: Replaced, Ref: w.Ref, Seconds: int64(w.LimitMinutes) * 60, At: w.Start}
		if w.Mode == Unlimited {
			e.Seconds = math.MaxInt64
		}
		// The first part of a window that others interrupt is the last one seen here.
		if i := slices.IndexFunc(out, func(x Entry) bool { return x.Ref == w.Ref }); i >= 0 {
			out[i] = e
		} else {
			out = append(out, e)
		}
	}
	if w == nil {
		return nil
	}
	return out
}

func (c *Child) has(ref string) bool {
	for _, s := range c.Segments {
		if s.WindowRef == ref {
			return true
		}
	}
	return false
}

func days(t time.Time) int {
	y, m, d := t.Date()
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

func repeated(c *Child, now time.Time, zone *time.Location) *Slot {
	if len(c.Week) == 0 {
		return nil
	}
	here := now.In(zone)
	n := days(here) - days(c.Week[0].Start.In(zone))
	weeks := n / 7
	if n%7 < 0 {
		weeks--
	}
	then := here.AddDate(0, 0, -7*weeks)
	for _, s := range c.Week {
		if !within(s, then) {
			continue
		}
		ref := s.WindowRef
		if d := refDay(ref); d != "" {
			t, _ := time.Parse(time.DateOnly, d)
			ref = strings.TrimSuffix(ref, d) + t.AddDate(0, 0, 7*weeks).Format(time.DateOnly)
		}
		s.Start, s.End = s.Start.In(zone).AddDate(0, 0, 7*weeks), s.End.In(zone).AddDate(0, 0, 7*weeks)
		return &Slot{Segment: s, Ref: ref, Stale: true}
	}
	return nil
}
