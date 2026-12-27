package rules

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"
)

// The cases every agent is held to.
func TestTriggersAsInEveryAgent(t *testing.T) {
	b, err := os.ReadFile("../../../shared/fixtures/triggers.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Match []struct {
			Name        string
			When        Trigger
			Facts       Surroundings
			Met, Search bool
		}
		Clock []struct {
			Name     string
			Policies []string
			Steps    []struct {
				At, Next    time.Duration
				Met, Active []string
			}
		}
	}
	if err := json.Unmarshal(b, &f); err != nil || len(f.Match) < 10 || len(f.Clock) < 3 {
		t.Fatal(err, len(f.Match), len(f.Clock))
	}
	for _, c := range f.Match {
		if met, search := c.When.Met(c.Facts), c.When.NeedsSearch(c.Facts, BluetoothSeen, WifiSeen); met != c.Met || search != c.Search {
			t.Errorf("%s: met %v, search %v", c.Name, met, search)
		}
	}
	for _, c := range f.Clock {
		var clock TriggerClock
		if clock.Next() != 0 {
			t.Error("the first look is due at once")
		}
		for _, s := range c.Steps {
			clock = clock.Looked(s.At*time.Second, c.Policies, s.Met)
			if !reflect.DeepEqual(clock.Active, s.Active) || clock.Next() != s.Next*time.Second {
				t.Errorf("%s at %d: %v, next %v", c.Name, s.At, clock.Active, clock.Next())
			}
		}
		if a := clock.Looked(time.Hour, nil, c.Policies).Active; len(a) != 0 {
			t.Errorf("%s: a policy taken away still applies: %v", c.Name, a)
		}
	}
}

func TestVariantsChangeOnlyWhatTheySay(t *testing.T) {
	b := load(t, fixtures+"triggers.json").Bundle
	if b.During(nil) != &b {
		t.Error("nothing active")
	}
	kid, car := b.Children[0], b.During([]string{"car", "unknown"}).Children[0]
	if kid.Software[0].LimitMinutes != 30 || car.Software[0].LimitMinutes != 45 {
		t.Errorf("limits: %d, %d", kid.Software[0].LimitMinutes, car.Software[0].LimitMinutes)
	}
	car.Software, car.Segments, car.Week, car.Earnings = kid.Software, kid.Segments, kid.Week, kid.Earnings
	x, _ := json.Marshal(kid)
	y, _ := json.Marshal(car)
	if string(x) != string(y) {
		t.Errorf("something else changed:\n%s\n%s", x, y)
	}
}
