package notify

import (
	"testing"
	"time"
)

func TestQuiet(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 1, 5, h, 0, 0, 0, time.UTC) }
	for _, c := range []struct {
		now        time.Time
		start, end string
		want       bool
	}{
		{at(23), "22:00", "07:00", true},
		{at(6), "22:00", "07:00", true},
		{at(7), "22:00", "07:00", false},
		{at(12), "09:00", "17:00", true},
		{at(12), "", "", false},
	} {
		if got := Quiet(c.now, "", c.start, c.end); got != c.want {
			t.Errorf("Quiet(%v, %s-%s) = %v", c.now.Hour(), c.start, c.end, got)
		}
	}
}
