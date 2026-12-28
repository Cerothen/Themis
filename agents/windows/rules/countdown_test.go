package rules

import (
	"testing"
	"time"
)

func TestLastFiveMinutes(t *testing.T) {
	at := now()
	seg := func(from, to int, mode string, limit int, ref string) Segment {
		return Segment{Start: at.Add(time.Duration(from) * time.Minute), End: at.Add(time.Duration(to) * time.Minute), Mode: mode, LimitMinutes: limit, AllowBank: true, WindowRef: ref}
	}
	bed := seg(120, 600, NoAccess, 0, "bed/0/2026-12-22")
	limited, open := seg(-60, 120, TimeLimited, 60, "s/0/2026-12-22"), seg(-60, 120, Unlimited, 0, "s/0/2026-12-22")
	used := func(minutes int64) Entry {
		return Entry{Kind: Used, Seconds: minutes * 60, Ref: limited.WindowRef, At: at}
	}
	for name, c := range map[string]struct {
		segments []Segment
		after    int // minutes from now
		entries  []Entry
		bank     int64
		want     *Ending
	}{
		"six minutes left":        {[]Segment{limited, bed}, 0, []Entry{used(54)}, 0, nil},
		"five minutes left":       {[]Segment{limited, bed}, 0, []Entry{used(55)}, 0, &Ending{300, false}},
		"chosen banked time":      {[]Segment{limited, bed}, 0, []Entry{used(55)}, 60, nil},
		"some banked time":        {[]Segment{limited, bed}, 0, []Entry{used(57)}, 60, &Ending{240, false}},
		"the window ends first":   {[]Segment{limited, bed}, 118, nil, 0, &Ending{120, true}},
		"used up before its end":  {[]Segment{limited, bed}, 118, []Entry{used(59)}, 0, &Ending{60, false}},
		"already closed":          {[]Segment{limited, bed}, 121, nil, 0, nil},
		"a window without limit":  {[]Segment{open, bed}, 117, nil, 0, &Ending{180, true}},
		"another window follows":  {[]Segment{limited, seg(120, 600, TimeLimited, 30, "l/0/2026-12-22")}, 118, nil, 0, nil},
		"a very short one does":   {[]Segment{limited, seg(120, 600, TimeLimited, 1, "l/0/2026-12-22")}, 118, nil, 0, &Ending{180, false}},
		"granted time after that": {[]Segment{limited, bed}, 118, []Entry{{Kind: Used, Seconds: 3000, Ref: limited.WindowRef, At: at.Add(115 * time.Minute)}, {Kind: Granted, Seconds: 1800, Ref: limited.WindowRef, At: at.Add(110 * time.Minute)}}, 0, nil},
	} {
		b := child(nil, c.segments[0])
		b.Children[0].Segments = c.segments
		if c.bank > 0 {
			c.entries = append(c.entries, Entry{Kind: Withdrawn, Seconds: c.bank, Ref: limited.WindowRef, At: at})
		}
		got := Ends(Input{Bundle: b, Child: &b.Children[0], Now: at.Add(time.Duration(c.after) * time.Minute), Zone: time.UTC, Entries: c.entries}, 300)
		if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}

func TestCountdownLook(t *testing.T) {
	for left, want := range map[time.Duration]string{5 * time.Minute: "5:00", 248001 * time.Millisecond: "4:09", time.Millisecond: "0:01", 0: "0:00", -time.Second: "0:00"} {
		if got := CountdownText(left); got != want {
			t.Errorf("%v: %s, want %s", left, got, want)
		}
	}
	set := func(settings map[string]any) *Look { return child(settings, Segment{}).Children[0].Countdown() }
	if set(nil) != nil {
		t.Error("a bar that no policy wants")
	}
	if got := set(map[string]any{"time.countdown": true, "time.countdown_minutes": 10.0, "time.countdown_flash_percent": 5.0}); *got != (Look{10 * time.Minute, 30 * time.Second}) {
		t.Errorf("ten minutes: %v", got)
	}
	l := *set(map[string]any{"time.countdown": true})
	if l != (Look{5 * time.Minute, time.Minute}) || l.Part(150*time.Second) != 0.5 {
		t.Errorf("without more settings: %v", l)
	}
	if l.Color(5*time.Minute, true) != [3]uint8{0xff, 0x94, 0x17} || l.Color(time.Minute+1, true) != [3]uint8{0xe0, 0x20, 0x20} {
		t.Error("it doesn't go from orange to red")
	}
	half := 30 * time.Second
	if l.Back(half, true) == l.Back(half+FlashEvery, true) || l.Back(half, false) != l.Back(half+FlashEvery, false) || l.Color(half, true) == l.Color(half+FlashEvery, true) {
		t.Error("it flashes at the end, and only while time runs")
	}
}
