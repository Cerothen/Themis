package devices

import (
	"testing"
	"time"
)

func TestState(t *testing.T) {
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) *string { s := now.Add(-d).Format("2006-01-02T15:04:05.000Z"); return &s }
	yes, no := true, false
	for _, c := range []struct {
		want   string
		online bool
		dev    Device
	}{
		{"awake", true, Device{LastSeenAt: ago(time.Hour)}},
		{"new", false, Device{}},
		{"asleep", false, Device{LastSeenAt: ago(20 * time.Minute)}},
		{"asleep", false, Device{LastSeenAt: ago(26 * time.Hour), NextCheckin: ago(-time.Hour)}},
		{"waking", false, Device{LastSeenAt: ago(20 * time.Minute), Wakeups: &Wakeups{SentAt: ago(time.Minute)}}},
		{"waking", false, Device{LastSeenAt: ago(48 * time.Hour), Wakeups: &Wakeups{SentAt: ago(time.Minute)}}},
		{"asleep", false, Device{LastSeenAt: ago(20 * time.Minute), Wakeups: &Wakeups{SentAt: ago(10 * time.Minute)}}},
		{"no_answer", false, Device{LastSeenAt: ago(20 * time.Minute), Wakeups: &Wakeups{SentAt: ago(10 * time.Minute), Answered: &no, Missed: 1}}},
		{"asleep", false, Device{LastSeenAt: ago(5 * time.Minute), Wakeups: &Wakeups{SentAt: ago(10 * time.Minute), Answered: &no, Missed: 1}}},
		{"asleep", false, Device{LastSeenAt: ago(5 * time.Minute), Wakeups: &Wakeups{SentAt: ago(6 * time.Minute), Answered: &yes}}},
		{"quiet", false, Device{LastSeenAt: ago(5 * time.Hour), Wakeups: &Wakeups{SentAt: ago(4 * time.Hour), Answered: &no, Missed: 3}}},
		{"missing", false, Device{LastSeenAt: ago(25 * time.Hour)}},
	} {
		c.dev.SetConnection(c.online, now)
		c.dev.SetState(now)
		if c.dev.State != c.want {
			t.Errorf("%+v: %s, want %s", c.dev, c.dev.State, c.want)
		}
	}
}
