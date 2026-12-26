package terminal

import (
	"context"
	"testing"
	"time"
)

func TestSession(t *testing.T) {
	now := time.Now()
	s := &Sessions{Now: func() time.Time { return now }}
	ctx := context.Background()
	id := s.Open("tablet", "mum", 80, 24)
	if _, err := s.View(ctx, id, "dad", 0); err != ErrGone {
		t.Fatal("somebody else's terminal opened")
	}
	if _, err := s.Read(ctx, id, "phone", 0, 0, 0); err != ErrGone {
		t.Fatal("another device joined")
	}
	in, err := s.Read(ctx, id, "tablet", 0, 0, 0)
	if err != nil || in.Cols != 80 || in.Rows != 24 {
		t.Fatalf("size: %+v %v", in, err)
	}
	got := make(chan Input)
	go func() { in, _ := s.Read(ctx, id, "tablet", 0, 80, 24); got <- in }()
	if err := s.Type(id, "mum", []byte("ls\r"), 0, 0); err != nil {
		t.Fatal(err)
	}
	if in = <-got; string(in.Data) != "ls\r" || in.Next != 3 {
		t.Fatalf("typed: %+v", in)
	}
	// Asked again from the start, the same comes back: an answer may get lost.
	if in, _ = s.Read(ctx, id, "tablet", 0, 80, 24); string(in.Data) != "ls\r" {
		t.Fatalf("again: %+v", in)
	}
	if on, err := s.Show(id, "tablet", []byte("files\r\n"), false, false, "", "adb"); !on || err != nil {
		t.Fatal(on, err)
	}
	o, err := s.View(ctx, id, "mum", 0)
	if err != nil || string(o.Data) != "files\r\n" || !o.Started || o.Next != 7 {
		t.Fatalf("shown: %+v %v", o, err)
	}
	now = now.Add(2 * time.Minute)
	if in, _ = s.Read(ctx, id, "tablet", 3, 80, 24); !in.Ended {
		t.Fatal("a terminal nobody looks at stays open")
	}
	if o, _ = s.View(ctx, id, "mum", 7); !o.Ended || o.Why != "left" {
		t.Fatalf("end: %+v", o)
	}
	if s.Type(id, "mum", []byte("x"), 0, 0) != ErrGone {
		t.Fatal("typed into a closed terminal")
	}

	id = s.Open("tablet", "mum", 80, 24)
	now = now.Add(3 * time.Minute)
	if o, _ = s.View(ctx, id, "mum", 0); !o.Ended || o.Why != "no_answer" {
		t.Fatalf("a device that never answers: %+v", o)
	}
}
