package policy

import (
	"testing"
	"time"
)

func TestGrantedTimeOutlastsItsWindow(t *testing.T) {
	eight := time.Date(2026, 1, 5, 20, 0, 0, 0, time.UTC)
	at := func(m int) time.Time { return eight.Add(time.Duration(m) * time.Minute) }
	day := Effective{Segments: []Segment{
		{Start: at(-300), End: at(-60), Mode: "time_limited", LimitMinutes: 60, WindowRef: "s/0/2026-01-05"},
		{Start: at(-60), End: at(-50), Mode: "no_access", WindowRef: "temp/a"},
		{Start: at(-50), End: at(0), Mode: "time_limited", LimitMinutes: 60, WindowRef: "s/0/2026-01-05"},
		{Start: at(0), End: at(120), Mode: "no_access", WindowRef: "bed/0/2026-01-05"},
		{Start: at(120), End: at(240), Mode: "unlimited", WindowRef: "temp/b"},
	}}
	for m, want := range map[int]bool{-55: false, -10: false, 10: true, 200: false, 125: false} {
		s, ok := day.Extra(at(m), func(Segment) int64 { return 1800 })
		if ok != want || ok && !s.End.Equal(eight) {
			t.Errorf("%d minutes after the window: %v %+v", m, ok, s)
		}
	}
	if _, ok := day.Extra(at(-55), func(Segment) int64 { return 9e4 }); ok {
		t.Error("an interrupted window has not ended")
	}
}

func TestGrantedTimeEndsUnused(t *testing.T) {
	four := time.Date(2026, 1, 5, 16, 0, 0, 0, time.UTC)
	at := func(m int) time.Time { return four.Add(time.Duration(m) * time.Minute) }
	// An hour of its own, then 30 minutes granted: 20 used in the window, 5 after it.
	list := []Used{{"used", false, 3600, at(0)}, {"granted", false, 1800, at(0)}, {"used", false, 1200, at(20)}, {"used", true, 300, at(40)}}
	for m, want := range map[int]int64{40: 300, 69: 300, 70: 0} {
		if n := GrantedLeft(3600, list, at(m)); n != want {
			t.Errorf("after %d minutes: %d, want %d", m, n, want)
		}
	}
	if n := GrantedLeft(3600, append(list, Used{"granted", false, 600, at(100)}), at(100)); n != 600 {
		t.Errorf("granted again: %d", n)
	}
}
