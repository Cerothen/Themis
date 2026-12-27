package policy

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
)

// Segment is one stretch of time governed by exactly one window. Segments
// never overlap; a window clipped by a higher layer keeps its own limit and
// window ref, so its limit applies to the part that is left.
type Segment struct {
	Start          time.Time `json:"start"`
	End            time.Time `json:"end"`
	Mode           string    `json:"mode"` // unlimited, time_limited, no_access, pause
	LimitMinutes   int       `json:"limitMinutes,omitempty"`
	EarningAllowed bool      `json:"earningAllowed,omitempty"`
	EarningID      string    `json:"earningId,omitempty"`
	AllowBank      bool      `json:"allowBank,omitempty"`
	LockStatusBar  bool      `json:"lockStatusBar,omitempty"`
	SoftwareGroup  string    `json:"softwareGroup,omitempty"`
	WindowRef      string    `json:"windowRef"` // <schedule>/<window index>/<date>, temp/<id>, or outside/<date>
	HolidayID      string    `json:"holidayId,omitempty"`
	Source         *Source   `json:"source,omitempty"`
}

type layerSchedule struct {
	s   Schedule
	src Source
}

// occurrence is one window on one date, in absolute time, with its rank
// (lower = higher priority).
type occurrence struct {
	seg  Segment
	rank int
}

func clock(hhmm string) (int, int, error) {
	var h, m int
	if _, err := fmt.Sscanf(hhmm, "%d:%d", &h, &m); err != nil || h < 0 || h > 24 || m < 0 || m > 59 || (h == 24 && m != 0) {
		return 0, 0, fmt.Errorf("bad time %q", hhmm)
	}
	return h, m, nil
}

// isoWeekday maps time.Weekday to 1 = Monday … 7 = Sunday.
func isoWeekday(d time.Weekday) int {
	if d == time.Sunday {
		return 7
	}
	return int(d)
}

func holidayFor(lib Library, s Schedule, date string) (Holiday, bool) {
	for _, id := range s.Holidays {
		if h, ok := lib.Holidays[id]; ok && h.StartDate <= date && date <= h.EndDate {
			return h, true
		}
	}
	return Holiday{}, false
}

// windowsOn returns the windows a schedule runs on date (holiday-aware) with
// their stored index, or -1 for a window a holiday synthesizes.
func windowsOn(lib Library, s Schedule, date time.Time) ([]Window, []int, string) {
	ds := date.Format(time.DateOnly)
	wd := isoWeekday(date.Weekday())
	h, hol := holidayFor(lib, s, ds)
	if hol {
		switch h.Behavior {
		case "unlimited", "no_access":
			return []Window{{Days: 127, Start: "00:00", End: "24:00", Mode: h.Behavior}}, []int{-1}, h.ID
		case "as_day":
			wd = h.Weekday
		}
	}
	var ws []Window
	var idx []int
	for i, w := range s.Windows {
		if w.Days&(1<<(wd-1)) != 0 {
			ws, idx = append(ws, w), append(idx, i)
		}
	}
	id := ""
	if hol {
		id = h.ID
	}
	return ws, idx, id
}

func at(day time.Time, hhmm string, loc *time.Location) (time.Time, error) {
	h, m, err := clock(hhmm)
	if err != nil {
		return time.Time{}, err
	}
	return time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, loc), nil
}

// buildSegments lays the schedules out over the coming days and returns the
// segments plus the ids of every Earning they use.
func buildSegments(in Input, settings map[string]Value, layers []layerSchedule) ([]Segment, []string, error) {
	loc := time.UTC
	if in.Device.Timezone != "" {
		l, err := time.LoadLocation(in.Device.Timezone)
		if err != nil {
			return nil, nil, fmt.Errorf("time zone %q: %w", in.Device.Timezone, err)
		}
		loc = l
	}
	days := in.Days
	if days <= 0 {
		days = 8
	}
	now := in.Now.In(loc)
	first := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	from, to := first, first.AddDate(0, 0, days)

	override := ""
	if in.Child != nil {
		override = in.Child.EarningOverride
	}
	var occ []occurrence
	rank := len(in.Temp) // temporary windows rank above every schedule
	for _, l := range layers {
		// The day before is included for windows that run past midnight.
		for d := -1; d < days; d++ {
			day := first.AddDate(0, 0, d)
			ws, idx, hol := windowsOn(in.Library, l.s, day)
			for k, w := range ws {
				start, err := at(day, w.Start, loc)
				if err != nil {
					return nil, nil, fmt.Errorf("schedule %s: %w", l.s.ID, err)
				}
				end, err := at(day, w.End, loc)
				if err != nil {
					return nil, nil, fmt.Errorf("schedule %s: %w", l.s.ID, err)
				}
				if !end.After(start) {
					end, _ = at(day.AddDate(0, 0, 1), w.End, loc)
				}
				ref := fmt.Sprintf("%s/%d/%s", l.s.ID, idx[k], day.Format(time.DateOnly))
				if idx[k] < 0 {
					ref = fmt.Sprintf("%s/h:%s/%s", l.s.ID, hol, day.Format(time.DateOnly))
				}
				src := l.src
				seg := Segment{Start: start, End: end, Mode: w.Mode, LimitMinutes: w.LimitMinutes, AllowBank: w.AllowBank,
					LockStatusBar: w.LockStatusBar, SoftwareGroup: w.SoftwareGroup, WindowRef: ref, HolidayID: hol, Source: &src}
				if w.EarningAllowed && w.Mode != "no_access" {
					seg.EarningAllowed, seg.EarningID = true, w.EarningID
					if override != "" {
						seg.EarningID = override // the child's direct earning wins over every window's
					}
				}
				occ = append(occ, occurrence{seg, rank*1000 + k})
			}
			_ = d
		}
		rank++
	}
	for i, t := range in.Temp {
		mode := t.Mode
		seg := Segment{Start: t.Starts, End: t.Ends, Mode: mode, LimitMinutes: t.LimitMinutes, AllowBank: t.AllowBank && mode == "time_limited",
			WindowRef: "temp/" + t.ID}
		if t.EarningAllowed && (mode == "unlimited" || mode == "time_limited") {
			seg.EarningAllowed, seg.EarningID = true, override
		}
		occ = append(occ, occurrence{seg, i})
	}

	outside, _ := settings["time.outside_windows"].Value.(string)
	if outside == "" {
		outside = "no_access"
	}
	segs := sweep(occ, from, to, outside, loc)
	var earnings []string
	for _, s := range segs {
		if s.EarningID != "" && !slices.Contains(earnings, s.EarningID) {
			earnings = append(earnings, s.EarningID)
		}
	}
	sort.Strings(earnings)
	return segs, earnings, nil
}

// sweep cuts [from, to) at every window edge and gives each piece to the
// highest-ranked window covering it; pieces no window covers follow
// time.outside_windows. Adjacent pieces of the same window merge.
func sweep(occ []occurrence, from, to time.Time, outside string, loc *time.Location) []Segment {
	cuts := []time.Time{from, to}
	for _, o := range occ {
		for _, t := range []time.Time{o.seg.Start, o.seg.End} {
			if t.After(from) && t.Before(to) {
				cuts = append(cuts, t)
			}
		}
	}
	// Outside stretches are cut at local midnight so their ref names a date.
	for d := from.AddDate(0, 0, 1); d.Before(to); d = d.AddDate(0, 0, 1) {
		cuts = append(cuts, d)
	}
	sort.Slice(cuts, func(i, j int) bool { return cuts[i].Before(cuts[j]) })
	cuts = slices.CompactFunc(cuts, func(a, b time.Time) bool { return a.Equal(b) })

	var out []Segment
	for i := 0; i+1 < len(cuts); i++ {
		a, b := cuts[i], cuts[i+1]
		best := -1
		for j, o := range occ {
			if !o.seg.Start.After(a) && !o.seg.End.Before(b) && (best < 0 || o.rank < occ[best].rank) {
				best = j
			}
		}
		var s Segment
		if best >= 0 {
			s = occ[best].seg
		} else {
			s = Segment{Mode: outside, WindowRef: "outside/" + a.In(loc).Format(time.DateOnly)}
		}
		s.Start, s.End = a, b
		if n := len(out); n > 0 && out[n-1].WindowRef == s.WindowRef && out[n-1].End.Equal(a) {
			out[n-1].End = b
			continue
		}
		out = append(out, s)
	}
	return out
}

// At returns the segment covering t.
func (e Effective) At(t time.Time) (Segment, bool) {
	for _, s := range e.Segments {
		if !t.Before(s.Start) && t.Before(s.End) {
			return s, true
		}
	}
	return Segment{}, false
}

// Extra is the window whose granted time still goes on at t, after its end. left tells how many
// granted seconds a window has left. Devices work this out by themselves in the same way.
func (e Effective) Extra(t time.Time, left func(Segment) int64) (Segment, bool) {
	now, ok := e.At(t)
	// Time given in another limited window belongs to that one.
	if !ok || strings.HasPrefix(now.WindowRef, "temp/") || slices.Contains([]string{"unlimited", "pause", "time_limited"}, now.Mode) {
		return Segment{}, false
	}
	seen := map[string]bool{now.WindowRef: true}
	for _, s := range slices.Backward(e.Segments) {
		if s.Start.After(t) {
			seen[s.WindowRef] = true // interrupted, not ended
			continue
		}
		if !s.End.After(t) && s.Mode == "time_limited" && !seen[s.WindowRef] && t.Sub(s.End) < 24*time.Hour && left(s) > 0 {
			return s, true
		}
		seen[s.WindowRef] = true
	}
	return Segment{}, false
}

// GrantedIdle is how long granted time may go unused before it ends.
const GrantedIdle = 30 * time.Minute

// Used is a change to a child's time. The kind "window" stands for a later window with so many
// seconds of its own, see [Effective.Later].
type Used struct {
	Kind    string
	Ref     string
	Seconds int64
	At      time.Time
	Device  string // empty for a parent's
}

// Later are the windows with time of their own that began after s ended, up to t. Temporary ones
// have rules of their own.
func (e Effective) Later(s Segment, t time.Time) (out []Used) {
	seen := map[string]bool{s.WindowRef: true}
	for _, w := range e.Segments {
		if w.Start.Before(s.End) || w.Start.After(t) || seen[w.WindowRef] || strings.HasPrefix(w.WindowRef, "temp/") {
			continue
		}
		seen[w.WindowRef] = true
		switch w.Mode {
		case "time_limited":
			out = append(out, Used{Kind: "window", Ref: w.WindowRef, Seconds: int64(w.LimitMinutes) * 60, At: w.Start})
		case "unlimited":
			out = append(out, Used{Kind: "window", Ref: w.WindowRef, Seconds: math.MaxInt64, At: w.Start})
		}
	}
	return out
}

// GrantedLeft is what remains at t of the time granted in s, whose own time is used up first. It
// ends when the device isn't used for GrantedIdle, and later windows' own time comes off it.
func GrantedLeft(s Segment, changes []Used, t time.Time) int64 {
	own := int64(s.LimitMinutes) * 60
	var granted, after int64
	var last time.Time
	left := func() int64 { return max(min(granted, own+granted)-after, 0) }
	idle := func(t time.Time) {
		if !last.IsZero() && !t.Before(last.Add(GrantedIdle)) {
			granted -= left()
		}
	}
	changes = slices.Clone(changes)
	slices.SortStableFunc(changes, func(a, b Used) int { return a.At.Compare(b.At) })
	for _, c := range changes {
		mine := strings.TrimPrefix(c.Ref, "extra/") == s.WindowRef
		switch {
		case c.Kind == "window":
			idle(c.At)
			granted -= min(left(), c.Seconds)
		case c.Kind == "used": // in any window
			idle(c.At.Add(-time.Duration(c.Seconds) * time.Second))
			if c.Ref == s.WindowRef {
				own -= c.Seconds
			} else if mine {
				after += c.Seconds
			}
			last = c.At
		case c.Kind == "granted" && mine:
			idle(c.At)
			granted += c.Seconds
			last = c.At
		case mine && (c.Kind == "taken" || c.Kind == "revoked_window"):
			own -= c.Seconds
		}
	}
	idle(t)
	return left()
}

// TimeLeft is what remains at t of the time in s with all that was added to it, and what was used.
// extra is [Effective.Extra]'s: s has ended and only its granted time goes on.
func TimeLeft(s Segment, extra bool, changes []Used, t time.Time) (left, used int64) {
	granted := GrantedLeft(s, changes, t)
	own := int64(s.LimitMinutes) * 60
	var given, bank int64
	for _, c := range changes {
		if strings.TrimPrefix(c.Ref, "extra/") != s.WindowRef {
			continue
		}
		switch c.Kind {
		case "used":
			used += c.Seconds
			own -= c.Seconds
		case "granted":
			given += c.Seconds
		case "bank_spent":
			bank += c.Seconds
		case "taken", "revoked_window":
			own -= c.Seconds
		}
	}
	switch {
	case extra:
		return granted, used
	case own < 0 && granted == 0: // banked time is used last
		return max(min(own+given, 0)+bank, 0), used
	}
	return max(own, 0) + granted + bank, used
}

// DayLeft is what remains at t of a limit for the whole day, and what was used. Only granted time
// adds to it.
func DayLeft(minutes int, changes []Used, t time.Time) (left, used int64) {
	today := t.Format(time.DateOnly)
	left = int64(minutes) * 60
	for _, c := range changes {
		day := c.Ref[strings.LastIndex(c.Ref, "/")+1:]
		if _, err := time.Parse(time.DateOnly, day); err != nil { // a temporary window: the day it happened
			day = c.At.In(t.Location()).Format(time.DateOnly)
		}
		if day != today {
			continue
		}
		switch c.Kind {
		case "used":
			used += c.Seconds
			left -= c.Seconds
		case "taken":
			left -= c.Seconds
		case "granted":
			left += c.Seconds
		}
	}
	return max(left, 0), used
}

// EarningProfile is an Earning with its games expanded.
type EarningProfile struct {
	ID                  string         `json:"id"`
	Name                string         `json:"name"`
	SecondsPerCorrect   int            `json:"secondsPerCorrect"`
	MaxMinutesPerWindow int            `json:"maxMinutesPerWindow"`
	Skips               int            `json:"skips"`
	SkipWindowMinutes   int            `json:"skipWindowMinutes"`
	MinSeconds          int            `json:"minSeconds"`
	Bankable            bool           `json:"bankable"`
	TimeMultiplierPct   int            `json:"timeMultiplierPct"` // always 100, for apps from before 2026-12-25 that multiply by it
	ArcadeToLearning    bool           `json:"arcadeToLearning"`
	RepeatPenaltyPct    int            `json:"repeatPenaltyPct"`  // each time a game comes up it gets this much less likely
	RepeatForgetAfter   int            `json:"repeatForgetAfter"` // until so many questions came without it
	Games               []WeightedGame `json:"games"`
}

// WeightedGame is one game in an earning mix.
type WeightedGame struct {
	Key               string `json:"key"`
	Weight            int    `json:"weight"`
	GradeOffset       int    `json:"gradeOffset"`
	TimeMultiplierPct int    `json:"timeMultiplierPct"` // of the time per right answer
}

func earningProfile(lib Library, id string) (EarningProfile, bool) {
	e, ok := lib.Earnings[id]
	if !ok {
		return EarningProfile{}, false
	}
	p := EarningProfile{ID: e.ID, Name: e.Name, SecondsPerCorrect: e.SecondsPerCorrect, MaxMinutesPerWindow: e.MaxMinutesPerWindow,
		Skips: e.Skips, SkipWindowMinutes: e.SkipWindowMinutes, MinSeconds: e.MinSeconds, Bankable: e.Bankable,
		TimeMultiplierPct: 100, ArcadeToLearning: e.ArcadeToLearning,
		RepeatPenaltyPct: e.RepeatPenaltyPct, RepeatForgetAfter: e.RepeatForgetAfter}
	for _, g := range Mix(lib, e.Items) {
		p.Games = append(p.Games, WeightedGame{Key: g.Key, Weight: g.Weight.Value, GradeOffset: g.GradeOffset.Value, TimeMultiplierPct: g.TimeMultiplierPct.Value})
	}
	return p, true
}

// Modifier is a value that applies to a game and the entry it comes from.
type Modifier struct {
	Value int `json:"value"`
	// Both empty: nothing sets it, so the usual value applies.
	Source      string `json:"source,omitempty" enum:"game,group" doc:"The entry that sets it: the game's own or one of a game group; left out when none does"`
	GameGroupID string `json:"gameGroupId,omitempty" doc:"The game group that sets it"`
}

// MixGame is a game of an earning mix with all that applies to it.
type MixGame struct {
	GameID            string   `json:"gameId"`
	Key               string   `json:"key"`
	Name              string   `json:"name"`
	GradeMin          int      `json:"gradeMin"`
	GradeMax          int      `json:"gradeMax"`
	Arcade            bool     `json:"arcade"`
	Weight            Modifier `json:"weight"`
	GradeOffset       Modifier `json:"gradeOffset"`
	TimeMultiplierPct Modifier `json:"timeMultiplierPct"`
}

// Mix is every game of an earning's list once. A game's own entry decides before all game groups,
// and those go from top to bottom; each value comes from the first entry that sets it. An empty
// list stands for every learning game that comes with the server.
func Mix(lib Library, items []EarningItem) []MixGame {
	var own, groups []EarningItem
	for _, it := range items {
		if it.GameID != "" {
			own = append(own, it)
		} else {
			groups = append(groups, it)
		}
	}
	if len(items) == 0 {
		for id, g := range lib.Games {
			if !g.Arcade && !strings.HasPrefix(g.Key, "custom:") {
				own = append(own, EarningItem{GameID: id})
			}
		}
		slices.SortFunc(own, func(a, b EarningItem) int { return strings.Compare(lib.Games[a.GameID].Key, lib.Games[b.GameID].Key) })
	}
	var out []MixGame
	at := map[string]int{}
	add := func(gameID string, it EarningItem) {
		g, ok := lib.Games[gameID]
		if !ok {
			return
		}
		i, ok := at[g.Key]
		if !ok {
			i = len(out)
			at[g.Key] = i
			out = append(out, MixGame{GameID: g.ID, Key: g.Key, Name: g.Name, GradeMin: g.GradeMin, GradeMax: g.GradeMax, Arcade: g.Arcade,
				Weight: Modifier{Value: 1}, TimeMultiplierPct: Modifier{Value: 100}})
		}
		set := func(m *Modifier, v *int) {
			switch {
			case v == nil || m.Source != "":
			case it.GameID != "":
				*m = Modifier{Value: *v, Source: "game"}
			default:
				*m = Modifier{Value: *v, Source: "group", GameGroupID: it.GameGroupID}
			}
		}
		set(&out[i].Weight, it.Weight)
		set(&out[i].GradeOffset, it.GradeOffset)
		set(&out[i].TimeMultiplierPct, it.TimeMultiplierPct)
	}
	for _, it := range own {
		add(it.GameID, it)
	}
	for _, it := range groups {
		for _, id := range lib.GameGroups[it.GameGroupID].Games {
			add(id, it)
		}
	}
	return out
}

// ArcadeGame is a free-time game the child can start.
type ArcadeGame struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	GradeMin int    `json:"gradeMin"`
	GradeMax int    `json:"gradeMax"`
}

func arcade(lib Library, list []ArcadeEntry) []ArcadeGame {
	var out []ArcadeGame
	seen := map[string]bool{}
	add := func(id string) {
		if g, ok := lib.Games[id]; ok && !seen[g.Key] {
			seen[g.Key] = true
			out = append(out, ArcadeGame{Key: g.Key, Name: g.Name, GradeMin: g.GradeMin, GradeMax: g.GradeMax})
		}
	}
	for _, a := range list {
		if a.GameID != "" {
			add(a.GameID)
		} else if gg, ok := lib.GameGroups[a.GameGroupID]; ok {
			for _, id := range gg.Games {
				add(id)
			}
		}
	}
	return out
}
