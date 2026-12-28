package app

import (
	"testing"
	"time"

	"github.com/Cerothen/themis/shared/screentime"
)

// Windows of two policies cover the same time: what is used in one counts in both, and banked time
// that a child took out goes back when nobody uses a device for a while.
func TestWindowsOfAllPoliciesAndTheBank(t *testing.T) {
	const v, d = "/api/v1", "/api/device/v1"
	a, c := startWithAdmin(t)
	dc := enrolTablet(t, c)
	child := newChild(c, "Sam")
	dc.assign(c, child)
	c.do("POST", v+"/locks", obj{"kind": "child", "id": child}, 200, nil)
	policy := func(name string, minutes int) string {
		s := createdID(c, v+"/schedules", obj{"name": name, "holidays": []obj{}, "windows": []obj{{"daysMask": 127, "start": "00:00", "end": "24:00", "mode": "time_limited",
			"limitMinutes": minutes, "earningAllowed": false, "allowBank": true, "lockStatusBar": false}}})
		return createdID(c, v+"/policies", obj{"name": name, "kind": "child", "settings": obj{}, "items": []obj{{"kind": "schedule", "scheduleId": s, "action": "", "limitMinutes": 0}}})
	}
	long, short := policy("Long", 90), policy("Short", 60)
	at := func(ago time.Duration) string { return time.Now().Add(-ago).UTC().Format(time.RFC3339) }
	seq := 0
	note := func(kind, ref string, seconds int, ago time.Duration) {
		t.Helper()
		seq++
		var res obj
		dc.do("POST", d+"/ledger", obj{"entries": []obj{{"seq": seq, "childId": child, "kind": kind, "seconds": seconds, "ref": ref, "at": at(ago)}}}, 200, &res)
		if res["accepted"].(float64) != 1 {
			t.Fatalf("%s: %v", kind, res)
		}
	}
	live := func() obj {
		t.Helper()
		var l struct{ Children []obj }
		c.do("GET", v+"/live", nil, 200, &l)
		return l.Children[0]
	}
	left := func(want float64, ids ...string) {
		t.Helper()
		c.do("PUT", v+"/children/"+child+"/policies", obj{"policyIds": ids}, 200, nil)
		if got, _ := live()["leftSeconds"].(float64); got != want {
			t.Errorf("left with %v in order: %v, want %v", ids, got, want)
		}
	}
	left(5400, long, short)
	var b struct{ Children []struct{ Segments []obj } }
	dc.do("GET", d+"/bundle", nil, 200, &b)
	seg := b.Children[0].Segments[0]
	if seg["windowStart"] == nil || seg["windowEnd"] == nil {
		t.Fatalf("the segment lacks its window: %v", seg)
	}
	note("used", seg["windowRef"].(string), 5, 0)
	left(5395, long, short)
	left(3595, short, long)

	// Out of the bank, unused for more than two hours, and back.
	bank := func(want float64) {
		t.Helper()
		if got := live()["bankSeconds"]; got != want {
			t.Errorf("bank: %v, want %v", got, want)
		}
	}
	c.do("POST", v+"/children/"+child+"/time", obj{"seconds": 900, "target": "bank"}, 204, nil)
	ref := seg["windowRef"].(string)
	note("withdrawn", ref, 600, 0)
	bank(300)
	left(5995, long, short)
	if _, err := a.DB.Exec(`UPDATE time_ledger SET occurred_at = ? WHERE kind IN ('used', 'withdrawn')`, time.Now().Add(-screentime.PoolIdle-time.Minute).UTC().Format("2006-01-02T15:04:05.000Z")); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second time changes nothing
		if err := a.Deps.SettleBanks(t.Context()); err != nil {
			t.Fatal(err)
		}
		bank(900)
	}
}
