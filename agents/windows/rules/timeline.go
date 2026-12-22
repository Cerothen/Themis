package rules

import (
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

// At finds which window applies. Past the bundle's end the plain week repeats by weekday.
func At(c *Child, now time.Time, zone *time.Location, local []TempWindow) *Slot {
	var best *Slot
	for _, t := range local {
		if t.ChildID != c.ID || c.has("temp/"+t.ID) {
			continue
		}
		if s := t.slot(); within(s.Segment, now) && (best == nil || s.Start.After(best.Start)) {
			best = s
		}
	}
	if best != nil {
		return best
	}
	for _, s := range c.Segments {
		if within(s, now) {
			return &Slot{Segment: s, Ref: s.WindowRef}
		}
	}
	return repeated(c, now, zone)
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
