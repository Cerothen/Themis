package core

import (
	"testing"
	"time"

	"github.com/Cerothen/themis/agents/windows/rules"
)

// The timeline of the usage report: what was in front, from when to when, and whether it counted.
func TestTimeline(t *testing.T) {
	var l timeline
	t0 := time.Date(2026, 12, 26, 20, 0, 0, 7e8, time.UTC)
	see := func(second int, app string, counted bool) string {
		d := time.Duration(second) * time.Second
		ended := l.observe(time.Hour+d, t0.Add(d), "2026-12-26", "kid", app, counted, sure)
		if len(ended) == 0 {
			return ""
		}
		e := ended[0]
		return e.Package + " " + e.At[11:19] + " " + (time.Duration(e.Seconds) * time.Second).String() + map[bool]string{true: " counted"}[e.Counted]
	}
	for i, x := range []struct {
		second  int
		app     string
		counted bool
		want    string
	}{
		{0, "game.exe", true, ""},
		{20, "game.exe", true, ""},
		{25, "paint.exe", true, "game.exe 20:00:00 25s counted"},
		{40, "paint.exe", false, "paint.exe 20:00:25 15s counted"},
		{50, "", false, "paint.exe 20:00:40 10s"},
		{60, "game.exe", true, ""},
		{70, "game.exe", true, ""},
		{4000, "game.exe", true, "game.exe 20:01:00 10s counted"}, // the computer slept
	} {
		if got := see(x.second, x.app, x.counted); got != x.want {
			t.Errorf("%d: %q, want %q", i, got, x.want)
		}
	}
	if l.open() != nil {
		t.Error("nothing has lasted a second since the computer woke up")
	}
}

// Nobody touched the computer: after ten minutes three quarters of them are given back, with a touch before all count.
func TestLeftAlone(t *testing.T) {
	t0 := time.Date(2026, 12, 26, 20, 0, 0, 0, time.UTC)
	for _, x := range []struct{ touched, until, used int }{{0, 595, 150}, {0, 3600, 150}, {590, 650, 650}} {
		var l timeline
		var m meter
		used, held := 0, 0
		var ended []string
		for s := 0; s <= x.until; s += 5 {
			d := time.Duration(s) * time.Second
			idle := d
			if s >= x.touched {
				idle = d - time.Duration(x.touched)*time.Second
			}
			u := useOf(idle, 10*time.Minute)
			o := observed{"kid", "w", "game.exe", true}
			if u == isLeft {
				o = observed{}
			}
			for _, n := range m.observe(time.Hour+d, o, u) {
				used += int(n)
			}
			for _, e := range l.observe(time.Hour+d, t0.Add(d), "2026-12-26", "kid", "game.exe", u != isLeft, u) {
				ended = append(ended, e.At[11:19]+" "+(time.Duration(e.Seconds)*time.Second).String())
			}
			held = 0
			for _, h := range m.held {
				held += int(h / time.Second)
			}
		}
		if used != x.used {
			t.Errorf("%+v: %d s noted", x, used)
		}
		switch open := l.open(); {
		case x.until == 595:
			if held != 445 || open.Seconds != 150 || !open.Counted {
				t.Errorf("in doubt: %d held, %+v", held, open)
			}
		case x.until == 3600:
			if held != 0 || len(ended) != 1 || ended[0] != "20:00:00 2m30s" || open.Counted || open.Seconds != 3450 {
				t.Errorf("left: %d held, %v, %+v", held, ended, open)
			}
		default:
			if held != 0 || len(ended) != 0 || open.Seconds != 650 || !open.Counted {
				t.Errorf("touched: %d held, %v, %+v", held, ended, open)
			}
		}
	}
}

func TestWaitFor(t *testing.T) {
	chosen := func(n float64) *rules.Child {
		return &rules.Child{Settings: map[string]any{screenOff: "seconds", "time.untouched_seconds": n}}
	}
	for _, x := range []struct {
		screen time.Duration
		rules  *rules.Child
		want   time.Duration
	}{
		{0, nil, 10 * time.Minute}, {time.Minute, nil, 5 * time.Minute}, {15 * time.Minute, nil, 15 * time.Minute}, {5 * time.Hour, nil, 10 * time.Minute},
		{15 * time.Minute, chosen(420), 7 * time.Minute}, {15 * time.Minute, chosen(60), 5 * time.Minute},
	} {
		if got := waitFor(x.screen, x.rules); got != x.want {
			t.Errorf("%v: %v, want %v", x, got, x.want)
		}
	}
}
