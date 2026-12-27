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

func TestGrantedTimeEnds(t *testing.T) {
	four := time.Date(2026, 1, 5, 16, 0, 0, 0, time.UTC)
	at := func(m int) time.Time { return four.Add(time.Duration(m) * time.Minute) }
	w := Segment{Start: at(-60), End: at(30), Mode: "time_limited", LimitMinutes: 60, WindowRef: "a"}
	// An hour of its own, then 30 minutes granted: 20 used in the window, 5 after it.
	list := []Used{{"used", "a", 3600, at(0), ""}, {"granted", "a", 1800, at(0), ""}, {"used", "a", 1200, at(20), ""}, {"used", "extra/a", 300, at(40), ""}}
	for m, want := range map[int]int64{40: 300, 69: 300, 70: 0} {
		if n := GrantedLeft(w, list, at(m)); n != want {
			t.Errorf("after %d minutes: %d, want %d", m, n, want)
		}
	}
	if n := GrantedLeft(w, append(list, Used{"granted", "a", 600, at(100), ""}), at(100)); n != 600 {
		t.Errorf("granted again: %d", n)
	}
	// 40 minutes left and a new window with 30.
	e := Effective{Segments: []Segment{w, {Start: at(30), End: at(90), Mode: "time_limited", LimitMinutes: 30, WindowRef: "b"}, {Start: at(90), End: at(200), Mode: "no_access", WindowRef: "c"}}}
	forty := []Used{{"used", "a", 3600, at(20), ""}, {"granted", "a", 2400, at(20), ""}, {"used", "b", 1800, at(75), ""}}
	for m, want := range map[int]int64{29: 2400, 30: 600, 100: 600, 105: 0} {
		if n := GrantedLeft(w, append(e.Later(w, at(m)), forty[:min(3, 2+m/75)]...), at(m)); n != want {
			t.Errorf("with a new window, after %d minutes: %d, want %d", m, n, want)
		}
	}
}

func TestTimeLeft(t *testing.T) {
	four := time.Date(2026, 1, 5, 16, 0, 0, 0, time.UTC)
	at := func(m int) time.Time { return four.Add(time.Duration(m) * time.Minute) }
	w := Segment{Start: at(-60), End: at(60), Mode: "time_limited", LimitMinutes: 60, WindowRef: "a/2026-01-05"}
	use := func(kind string, n int64) Used { return Used{kind, "a/2026-01-05", n, at(0), ""} }
	for name, c := range map[string]struct {
		list       []Used
		left, used int64
	}{
		"nothing used":            {nil, 3600, 0},
		"half":                    {[]Used{use("used", 1800)}, 1800, 1800},
		"offline devices over it": {[]Used{use("used", 4000)}, 0, 4000},
		"granted":                 {[]Used{use("used", 3000), use("granted", 900)}, 1500, 3000},
		"into the granted time":   {[]Used{use("used", 4000), use("granted", 900)}, 500, 4000},
		"banked time comes last":  {[]Used{use("used", 4000), use("granted", 300), use("bank_spent", 600)}, 500, 4000},
		"taken":                   {[]Used{use("used", 600), use("taken", 1200)}, 1800, 600},
	} {
		if l, u := TimeLeft(w, false, c.list, at(1)); l != c.left || u != c.used {
			t.Errorf("%s: %d left, %d used", name, l, u)
		}
	}
	if l, _ := TimeLeft(w, true, []Used{use("used", 1800), use("granted", 900)}, at(1)); l != 900 {
		t.Errorf("only granted time outlasts the window: %d", l)
	}
	day := []Used{use("used", 1200), {"used", "b/2026-01-04", 999, at(-1000), ""}, {"granted", "temp/x", 60, at(0), ""}, use("bank_spent", 500)}
	if l, u := DayLeft(30, day, at(1)); l != 660 || u != 1200 {
		t.Errorf("the day's limit: %d left, %d used", l, u)
	}
}
