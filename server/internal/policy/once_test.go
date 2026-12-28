package policy

import (
	"slices"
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
		used("c", "w", 18, 25),    // all of it on a or b
		used("c", "other", 0, 10), // on a too, in another window
	}
	for _, first := range []string{"", "a", "b", "c"} {
		if got := total(Once(list, first)); got != 50 {
			t.Errorf("first %q: %d minutes, want 50", first, got)
		}
	}
	if list[3].Seconds != 600 {
		t.Error("the list itself changed")
	}
	// What each device adds to its own time makes the same 50 minutes.
	for device, own := range map[string]int64{"a": 30, "b": 40, "c": 17} {
		var others int64
		for _, u := range Shared(list, device) {
			others += u.Seconds
		}
		if own+others/60 != 50 {
			t.Errorf("%s: %d own and %d of others", device, own, others/60)
		}
	}
	// One device alone is never cut, though rounding makes its entries touch.
	alone := []Used{{Kind: "used", Ref: "w", Seconds: 16, At: t0, Device: "a"}, {Kind: "used", Ref: "w", Seconds: 16, At: t0.Add(15 * time.Second), Device: "a"}}
	if got := Once(alone, ""); got[0].Seconds != 16 || got[1].Seconds != 16 {
		t.Error(got)
	}
	// Used time comes in steps of five minutes, for its order matters, and what was withdrawn or granted whole.
	steps := Shared([]Used{used("a", "w", 0, 1), used("a", "w", 4, 5), used("a", "w", 5, 6), {Kind: "withdrawn", Ref: "w", Seconds: 60, At: t0}, {Kind: "withdrawn", Ref: "w", Seconds: 60, At: t0}}, "b")
	want := []Used{{Kind: "used", Ref: "w", Seconds: 120, At: t0.Add(5 * time.Minute)}, {Kind: "used", Ref: "w", Seconds: 60, At: t0.Add(6 * time.Minute)},
		{Kind: "withdrawn", Ref: "w", Seconds: 60, At: t0}, {Kind: "withdrawn", Ref: "w", Seconds: 60, At: t0}}
	if !slices.Equal(steps, want) {
		t.Error(steps)
	}
}
