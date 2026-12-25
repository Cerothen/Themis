package live

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestOneInControl(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var lost []string
		r := &Rooms{Lost: func(device, user string) { lost = append(lost, device+" "+user) }}
		kept := func() int { r.mu.Lock(); defer r.mu.Unlock(); return len(r.rooms) }
		a, b := r.Join("d", "a"), r.Join("d", "b")
		if err := r.Take("d", "a", "1", "Ann", false); err != nil {
			t.Fatal(err)
		}
		r.Pause("d", true)
		if got := r.State(b); got != (State{Viewers: 2, Controller: "Ann", Paused: true}) || !r.State(a).Mine {
			t.Errorf("%+v", got)
		}
		if !r.May("d", "a") || r.May("d", "b") || r.May("d", "") || r.May("e", "b") || !r.May("e", "") {
			t.Error("only who is in control may give input")
		}
		if err := r.Take("d", "b", "2", "Bob", false); !errors.Is(err, ErrInControl) {
			t.Error(err)
		}
		// Taking over keeps the rules paused, and the one before can't end it any more.
		if err := r.Take("d", "b", "2", "Bob", true); err != nil || !r.State(b).Mine || !r.State(b).Paused {
			t.Error(err, r.State(b))
		}
		r.Give("d", "a")
		if user, held, _ := r.Control("d"); !held || user != "2" {
			t.Error(user, held)
		}
		// A short interruption changes nothing.
		r.Leave(b)
		time.Sleep(Away / 2)
		synctest.Wait()
		b = r.Join("d", "b")
		time.Sleep(Away)
		synctest.Wait()
		if !r.State(b).Mine || lost != nil {
			t.Error("lost too early", lost)
		}
		// While they are away for that moment already, somebody else needs no taking over.
		r.Leave(b)
		if err := r.Take("d", "a", "1", "Ann", false); err != nil {
			t.Error(err)
		}
		time.Sleep(2 * Away)
		synctest.Wait()
		if !r.State(a).Mine || lost != nil {
			t.Error("the old one's time ended the new one's control", lost)
		}
		r.Leave(a)
		time.Sleep(2 * Away)
		synctest.Wait()
		if len(lost) != 1 || lost[0] != "d 1" || kept() != 0 {
			t.Error(lost, kept())
		}
		// Somebody who never connects doesn't keep it.
		_ = r.Take("d", "c", "3", "Cem", false)
		time.Sleep(2 * Away)
		synctest.Wait()
		if _, held, _ := r.Control("d"); held || kept() != 0 {
			t.Error("held without a connection")
		}
	})
}
