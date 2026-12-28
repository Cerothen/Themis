package policy

import (
	"testing"
	"time"

	"github.com/Cerothen/themis/shared/screentime"
)

func TestGrantedTimeOutlastsItsWindow(t *testing.T) {
	eight := time.Date(2026, 1, 5, 20, 0, 0, 0, time.UTC)
	at := func(m int) time.Time { return eight.Add(time.Duration(m) * time.Minute) }
	seg := func(from, to int, mode, ref string) Segment {
		s := Segment{Start: at(from), End: at(to), WindowStart: at(from), WindowEnd: at(to), Mode: mode, WindowRef: ref}
		if mode == "time_limited" {
			s.LimitMinutes, s.WindowStart, s.WindowEnd = 60, at(-300), at(0)
		}
		return s
	}
	day := Effective{Segments: []Segment{
		seg(-300, -60, "time_limited", "s/0/2026-01-05"), seg(-60, -50, "no_access", "temp/a"), seg(-50, 0, "time_limited", "s/0/2026-01-05"),
		seg(0, 120, "no_access", "bed/0/2026-01-05"), seg(120, 240, "unlimited", "temp/b"),
	}}
	for m, want := range map[int]bool{-55: false, -10: false, 10: true, 125: false} {
		changes := []Used{{Kind: "granted", Ref: "s/0/2026-01-05", Seconds: 1800, At: at(m - 5)}}
		s, extra, ok := day.Governs(day.Account(nil, changes, at(m)), at(m))
		if !ok || extra != want || extra && s.WindowRef != "s/0/2026-01-05" {
			t.Errorf("%d minutes after the window: %v %+v", m, extra, s)
		}
	}
}

func TestKnown(t *testing.T) {
	zone, _ := time.LoadLocation("America/Toronto")
	lib := Library{Schedules: map[string]Schedule{"s": {ID: "s", Windows: []Window{{Days: 127, Start: "08:00", End: "16:00", Mode: "time_limited", LimitMinutes: 60}, {Days: 127, Start: "22:00", End: "06:00", Mode: "no_access"}}}},
		Holidays: map[string]Holiday{"x": {ID: "x", Behavior: "unlimited"}}}
	at := func(d, h int) time.Time { return time.Date(2026, 12, d, h, 0, 0, 0, zone) }
	for ref, want := range map[string]screentime.Window{
		"s/0/2026-12-28":   {Start: at(28, 8), End: at(28, 16), Limited: true, Limit: 3600},
		"s/1/2026-12-28":   {Start: at(28, 22), End: at(29, 6)},
		"s/h:x/2026-12-28": {Start: at(28, 0), End: at(29, 0), Unlimited: true},
	} {
		want.Ref = ref
		if w, _, ok := Known(lib, ref, zone); !ok || w != want {
			t.Errorf("%s: %+v", ref, w)
		}
	}
	for _, ref := range []string{"s/2/2026-12-28", "s/-1/2026-12-28", "gone/0/2026-12-28", "s/0/soon", "temp/x", "outside/2026-12-28", "auto", ""} {
		if w, _, ok := Known(lib, ref, zone); ok {
			t.Errorf("%s: %+v", ref, w)
		}
	}
}
