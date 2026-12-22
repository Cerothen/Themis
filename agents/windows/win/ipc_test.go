package win

import (
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

func TestWire(t *testing.T) {
	a, b := net.Pipe()
	told := make(chan string, 1)
	helper := newWire(b, func(kind string, data json.RawMessage) (any, error) {
		switch kind {
		case "big":
			return strings.Repeat("x", 3<<20), nil
		case "note":
			told <- string(data)
			return nil, nil
		case "slow":
			time.Sleep(200 * time.Millisecond)
			return 1, nil
		}
		return nil, errors.New("what?")
	})
	service := newWire(a, func(string, json.RawMessage) (any, error) { return nil, nil })
	go helper.listen()
	go service.listen()
	var s string
	if err := service.ask("big", nil, &s, time.Second); err != nil || len(s) != 3<<20 {
		t.Fatalf("%d, %v", len(s), err)
	}
	if err := service.ask("other", nil, nil, time.Second); err == nil || err.Error() != "what?" {
		t.Fatal(err)
	}
	if err := service.tell("note", 7); err != nil || <-told != "7" {
		t.Fatal(err)
	}
	if err := service.ask("slow", nil, nil, 20*time.Millisecond); err == nil || errors.Is(err, errGone) {
		t.Fatal(err)
	}
	b.Close()
	if err := service.ask("big", nil, nil, time.Second); !errors.Is(err, errGone) {
		t.Fatal(err)
	}
}
