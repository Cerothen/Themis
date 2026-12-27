package policy

import (
	"testing"
	"time"
)

func TestOnce(t *testing.T) {
	t0 := time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC)
	used := func(device, ref string, from, to int) Used {
		return Used{Kind: "used", Ref: ref, Seconds: int64(to-from) * 60, At: t0.Add(time.Duration(to) * time.Minute), Device: device}
	}
	total := func(l []Used) (n int64) {
		for _, u := range l {
			n += u.Seconds
		}
		return n / 60
	}
	list := []Used{
		used("a", "w", 0, 10), used("a", "w", 10, 20), used("a", "w", 40, 50),
		used("b", "w", 5, 15), used("b", "extra/w", 15, 45), // 5 to 20 and 40 to 45 were used on a too
		used("c", "w", 18, 25), // all of it on a or b
		used("c", "other", 0, 10),
	}
	for _, first := range []string{"", "a", "b", "c"} {
		if got := total(Once(list, first)); got != 60 { // 0 to 50, and 10 in the other window
			t.Errorf("first %q: %d minutes, want 60", first, got)
		}
	}
	if list[3].Seconds != 600 {
		t.Error("the list itself changed")
	}
	// What each device adds to its own time makes the same 50 minutes.
	for device, own := range map[string]int64{"a": 30, "b": 40, "c": 7} {
		var others int64
		for _, u := range Shared(list, device) {
			if u.Ref != "other" {
				others += u.Seconds / 60
			}
		}
		if own+others != 50 {
			t.Errorf("%s: %d own and %d of others", device, own, others)
		}
	}
	// One device alone is never cut, though rounding makes its entries touch.
	alone := []Used{{Kind: "used", Ref: "w", Seconds: 16, At: t0, Device: "a"}, {Kind: "used", Ref: "w", Seconds: 16, At: t0.Add(15 * time.Second), Device: "a"}}
	if got := Once(alone, ""); got[0].Seconds != 16 || got[1].Seconds != 16 {
		t.Error(got)
	}
	// A grant keeps the totals in steps of ten minutes, and a parent's entries whole.
	granted := Shared(append(list, Used{Kind: "granted", Ref: "w", Seconds: 600, At: t0}), "c")
	n := 0
	for _, u := range granted {
		if u.Kind == "used" && u.Ref == "w" {
			n++
		}
		if u.Kind == "granted" && u.Seconds != 600 {
			t.Error(u)
		}
	}
	if n < 3 {
		t.Errorf("%d steps: %v", n, granted)
	}
}
