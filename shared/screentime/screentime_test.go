package screentime

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"
)

func at(hhmm string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", "2026-12-28 "+hhmm)
	if err != nil {
		panic(err)
	}
	return t
}

func TestExamples(t *testing.T) {
	b, err := os.ReadFile("../fixtures/time/overlap.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []struct {
			Name    string
			Windows []struct {
				Ref, Start, End, Mode, Begins string
				LimitMinutes                  *int64
			}
			Entries []struct {
				At, Kind, Ref string
				Minutes       int64
			}
			Expect []struct {
				At, Ref                                                             string
				LeftMinutes, UsedMinutes, PoolMinutes, OverMinutes, ReturnedMinutes *int64
			}
		}
	}
	if err := json.Unmarshal(b, &f); err != nil || len(f.Cases) == 0 {
		t.Fatal(err)
	}
	for _, c := range f.Cases {
		var ws []Window
		for _, w := range c.Windows {
			x := Window{Ref: w.Ref, Start: at(w.Start), End: at(w.End), Unlimited: w.Mode == "unlimited"}
			if w.LimitMinutes != nil {
				x.Limited, x.Limit = true, *w.LimitMinutes*60
			}
			if w.Begins != "" {
				x.Begins = at(w.Begins)
			}
			ws = append(ws, x)
		}
		for _, x := range c.Expect {
			var es []Entry
			for _, e := range c.Entries {
				if !at(e.At).After(at(x.At)) {
					es = append(es, Entry{e.Kind, e.Ref, e.Minutes * 60, at(e.At)})
				}
			}
			a := Replay(ws, es, at(x.At))
			back := int64(0)
			for _, r := range a.Returns {
				back += r.Seconds
			}
			for what, v := range map[string]struct {
				want *int64
				got  int64
			}{"left": {x.LeftMinutes, a.Left(x.Ref)}, "used": {x.UsedMinutes, a.Used[x.Ref]}, "pool": {x.PoolMinutes, a.Pool}, "over": {x.OverMinutes, a.Over[x.Ref]}, "returned": {x.ReturnedMinutes, back}} {
				if v.want != nil && v.got != *v.want*60 {
					t.Errorf("%s, %s %s: %d s %s, want %d min", c.Name, x.At, x.Ref, v.got, what, *v.want)
				}
			}
		}
	}
}

// The balance of the server and what a device works out alone add up, before and after the server noted the return.
func TestUnsettled(t *testing.T) {
	es := []Entry{{Withdrawn, "a", 600, at("09:00")}}
	a := Replay(nil, es, at("12:00"))
	if len(a.Returns) != 1 || !a.Returns[0].At.Equal(at("11:00")) || a.Unsettled(es) != 600 || a.Withdrawn != 0 {
		t.Errorf("%+v", a)
	}
	if a.Counts() || !Replay(nil, es, at("10:00")).Counts() || !Replay([]Window{{Ref: "a", Start: at("08:00"), End: at("16:00"), Limited: true}}, nil, at("12:00")).Counts() {
		t.Error("what has to be noted")
	}
	es = append(es, Entry{Returned, AutoRef, 600, at("11:00")})
	if n := Replay(nil, es, at("12:00")).Unsettled(es); n != 0 {
		t.Error(n)
	}
}

func TestDay(t *testing.T) {
	es := []Entry{{Used, "a/2026-12-28", 1200, at("09:00")}, {Used, "b/2026-12-27", 999, at("00:10")}, {Granted, "temp/x", 60, at("09:00")}, {Withdrawn, "a/2026-12-28", 500, at("09:00")}}
	if left, used := Replay(nil, es, at("09:01")).Day(30, "2026-12-28", time.UTC, es); left != 660 || used != 1200 {
		t.Errorf("%d left, %d used", left, used)
	}
}

func TestWindows(t *testing.T) {
	w := func(ref, from, to string) Window {
		return Window{Ref: ref, Start: at(from), End: at(to), Limited: true, Limit: 60}
	}
	a, b, c := w("a", "00:00", "16:00"), w("b", "11:00", "13:00"), w("temp/c", "15:00", "17:00")
	stopped := w("temp/c", "15:00", "15:10")
	stopped.Stopped = true
	got := Windows([]Piece{{Window: a, From: at("08:00"), To: at("11:00")}, {Window: b, From: at("11:00"), To: at("13:00")}, {Window: a, From: at("13:00"), To: at("15:00")},
		{Window: c, From: at("15:00"), To: at("17:00"), Temporary: true}}, []Window{w("a", "01:00", "02:00"), w("old", "01:00", "02:00"), stopped})
	a.Begins, a.Last, b.Begins, b.Last = at("00:00"), at("15:00"), at("11:00"), at("13:00")
	if want := []Window{a, b, stopped, w("old", "01:00", "02:00")}; !slices.Equal(got, want) {
		t.Errorf("%+v", got)
	}
	// Granted time goes on once its window doesn't apply any more, though it lasts longer.
	es := []Entry{{Granted, "a", 1200, at("14:50")}}
	if _, ok := Replay(got, es, at("14:59")).Extra(); ok {
		t.Error("too early")
	}
	if g, ok := Replay(got, es, at("15:05")).Extra(); !ok || g.Ref != "a" || g.Left != 1200 {
		t.Error(g)
	}
}
