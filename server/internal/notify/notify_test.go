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

func TestCheckHost(t *testing.T) {
	s := &Service{}
	for service, c := range map[string]Config{
		"smtp": {"host": "127.0.0.1"}, "mattermost": {"url": "http://192.168.1.5:8065"}, "matrix": {"homeserver": "https://10.0.0.2"},
		"syslog": {"address": "127.0.0.1:514"}, "bark": {"server_url": "http://[::1]:8080"}, "rocketchat": {"url": "https://169.254.1.1"},
	} {
		if err := s.checkHost(t.Context(), service, c); err == nil {
			t.Errorf("%s: a private address was accepted", service)
		}
	}
	if err := s.checkHost(t.Context(), "slack", Config{"token": "x"}); err != nil {
		t.Error("a service without an address:", err)
	}
	s.AllowPrivate = true
	if err := s.checkHost(t.Context(), "smtp", Config{"host": "127.0.0.1"}); err != nil {
		t.Error("allowPrivateFetch is on:", err)
	}
}
