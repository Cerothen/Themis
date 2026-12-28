package rules

import (
	"slices"
	"strings"
	"time"

	"github.com/Cerothen/themis/shared/screentime"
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
	Stopped        bool      `json:"stopped,omitempty"` // it ended early
}

func (t TempWindow) slot() *Slot {
	limited := t.Mode == TimeLimited
	ref := "temp/" + t.ID
	return &Slot{Ref: ref, Segment: Segment{Start: t.StartsAt, End: t.EndsAt, WindowStart: t.StartsAt, WindowEnd: t.EndsAt, Mode: t.Mode, LimitMinutes: t.LimitMinutes,
		EarningAllowed: t.EarningAllowed && (limited || t.Mode == Unlimited), AllowBank: t.AllowBank && limited, WindowRef: ref}}
}

func within(s Segment, t time.Time) bool { return !t.Before(s.Start) && t.Before(s.End) }

// At finds the window that applies. Of the temporary ones only the one started last counts,
// also once it is over. Past the bundle's end the plain week repeats by weekday.
func At(c *Child, now time.Time, zone *time.Location, local []TempWindow) *Slot {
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

func (s Segment) window() screentime.Window {
	return screentime.Window{Ref: s.WindowRef, Start: s.WindowStart, End: s.WindowEnd, Limited: s.Mode == TimeLimited, Unlimited: s.Mode == Unlimited, Limit: int64(s.LimitMinutes) * 60}
}

// windows are all windows in which the child's time is counted: those of the bundle, or of its week
// where it doesn't reach, the temporary ones started here, and those that the server knows besides.
func windows(c *Child, now time.Time, zone *time.Location, local []TempWindow, known []screentime.Window) []screentime.Window {
	segments := slices.Clone(c.Segments)
	end := now.Add(-screentime.Reach)
	if n := len(segments); n > 0 {
		end = segments[n-1].End
	}
	if len(c.Week) > 0 && end.Before(now.AddDate(0, 0, 1)) {
		for w := weeksSince(c, end, zone); ; w++ {
			week := shifted(c.Week, w, zone)
			for _, s := range week {
				if s.End.After(end) && s.Start.Before(now.AddDate(0, 0, 1)) {
					if s.Start.Before(end) {
						s.Start = end
					}
					segments = append(segments, s)
				}
			}
			if !week[len(week)-1].End.Before(now.AddDate(0, 0, 1)) {
				break
			}
		}
	}
	whole := map[string]Segment{} // for a server that doesn't tell
	for _, s := range segments {
		x, ok := whole[s.WindowRef]
		if !ok {
			x = s
		}
		x.End = s.End
		whole[s.WindowRef] = x
	}
	pieces := make([]screentime.Piece, len(segments))
	var temp []Segment
	for i, s := range segments {
		if s.WindowStart.IsZero() {
			s.WindowStart, s.WindowEnd = whole[s.WindowRef].Start, whole[s.WindowRef].End
		}
		t := strings.HasPrefix(s.WindowRef, "temp/")
		if t && c.has(s.WindowRef) && !slices.ContainsFunc(temp, func(x Segment) bool { return x.WindowRef == s.WindowRef }) {
			temp = append(temp, s)
		}
		pieces[i] = screentime.Piece{Window: s.window(), From: s.Start, To: s.End, Temporary: t}
	}
	// One started here ends the others for good, and one started elsewhere ends it.
	var more []screentime.Window
	started := len(temp)
	for _, t := range local {
		if t.ChildID == c.ID && !c.has("temp/"+t.ID) {
			temp = append(temp, t.slot().Segment)
		}
	}
	for i, s := range temp {
		w := s.window()
		for j, by := range temp {
			if (i >= started || j >= started) && by.WindowStart.After(w.Start) && by.WindowStart.Before(w.End) && !by.WindowStart.After(now) {
				w.End, w.Stopped = by.WindowStart, true
			}
		}
		if i >= started && slices.ContainsFunc(local, func(t TempWindow) bool { return t.Stopped && "temp/"+t.ID == w.Ref }) {
			w.Stopped = true
		}
		if i >= started || w.Stopped {
			more = append(more, w)
		}
	}
	return screentime.Windows(pieces, append(more, known...))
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

func weeksSince(c *Child, t time.Time, zone *time.Location) int {
	n := days(t.In(zone)) - days(c.Week[0].Start.In(zone))
	if n < 0 {
		n -= 6
	}
	return n / 7
}

// shifted is the plain week so many weeks later, by the clock on the wall.
func shifted(week []Segment, weeks int, zone *time.Location) []Segment {
	out := make([]Segment, len(week))
	for i, s := range week {
		if d := screentime.RefDay(s.WindowRef); d != "" {
			t, _ := time.Parse(time.DateOnly, d)
			s.WindowRef = strings.TrimSuffix(s.WindowRef, d) + t.AddDate(0, 0, 7*weeks).Format(time.DateOnly)
		}
		for _, t := range []*time.Time{&s.Start, &s.End, &s.WindowStart, &s.WindowEnd} {
			if !t.IsZero() {
				*t = t.In(zone).AddDate(0, 0, 7*weeks)
			}
		}
		out[i] = s
	}
	return out
}

func repeated(c *Child, now time.Time, zone *time.Location) *Slot {
	if len(c.Week) == 0 {
		return nil
	}
	for _, s := range shifted(c.Week, weeksSince(c, now, zone), zone) {
		if within(s, now) {
			return &Slot{Segment: s, Ref: s.WindowRef, Stale: true}
		}
	}
	return nil
}
