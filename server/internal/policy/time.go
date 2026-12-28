package policy

import (
	"strconv"
	"strings"
	"time"

	"github.com/Cerothen/themis/shared/screentime"
)

// Used is a change to a child's time.
type Used struct {
	Kind    string
	Ref     string
	Seconds int64
	At      time.Time
	Device  string // empty for a parent's
}

func timeWindow(ref, mode string, limitMinutes int, start, end time.Time) screentime.Window {
	return screentime.Window{Ref: ref, Start: start, End: end, Limited: mode == "time_limited", Unlimited: mode == "unlimited", Limit: int64(limitMinutes) * 60}
}

// Known finds the window a ref of [Segment.WindowRef] names, with the limit it has now. Temporary
// windows and time outside windows aren't in the library.
func Known(lib Library, ref string, loc *time.Location) (w screentime.Window, mode string, ok bool) {
	parts := strings.Split(ref, "/")
	if len(parts) != 3 {
		return w, "", false
	}
	s, ok := lib.Schedules[parts[0]]
	day, err := time.ParseInLocation(time.DateOnly, parts[2], loc)
	if !ok || err != nil {
		return w, "", false
	}
	var win Window
	if id, holiday := strings.CutPrefix(parts[1], "h:"); holiday {
		win = Window{Start: "00:00", End: "24:00", Mode: lib.Holidays[id].Behavior}
	} else if i, err := strconv.Atoi(parts[1]); err == nil && i >= 0 && i < len(s.Windows) {
		win = s.Windows[i]
	} else {
		return w, "", false
	}
	start, end, err := span(day, win, loc)
	return timeWindow(ref, win.Mode, win.LimitMinutes, start, end), win.Mode, err == nil
}

// Known is a temporary window as time is counted in it.
func (t TempWindow) Known() screentime.Window {
	w := timeWindow("temp/"+t.ID, t.Mode, t.LimitMinutes, t.Starts, t.Ends)
	w.Stopped = t.Stopped
	return w
}

// Entries are changes the way time is counted from them.
func Entries(changes []Used) []screentime.Entry {
	out := make([]screentime.Entry, len(changes))
	for i, c := range changes {
		out[i] = screentime.Entry{Kind: c.Kind, Ref: c.Ref, Seconds: c.Seconds, At: c.At}
	}
	return out
}

// Account is a child's time at t. known are the windows besides those of e, see
// [screentime.Windows].
func (e Effective) Account(known []screentime.Window, changes []Used, t time.Time) *screentime.Account {
	pieces := make([]screentime.Piece, len(e.Segments))
	for i, s := range e.Segments {
		pieces[i] = screentime.Piece{Window: timeWindow(s.WindowRef, s.Mode, s.LimitMinutes, s.WindowStart, s.WindowEnd),
			From: s.Start, To: s.End, Temporary: strings.HasPrefix(s.WindowRef, "temp/")}
	}
	return screentime.Replay(screentime.Windows(pieces, known), Entries(changes), t)
}

// Governs is the window that decides at t. extra says that it has ended, and time granted in it
// still goes on because the child has no access otherwise. A temporary window decides in any case.
func (e Effective) Governs(a *screentime.Account, t time.Time) (seg Segment, extra, ok bool) {
	seg, ok = e.At(t)
	if g, more := a.Extra(); ok && more && seg.Mode == "no_access" && !strings.HasPrefix(seg.WindowRef, "temp/") {
		return Segment{Mode: "time_limited", WindowRef: g.Ref}, true, true
	}
	return seg, false, ok
}
