package core

import (
	"testing"
	"time"
)

// A slow connection gets smaller pictures, a fast one better ones, and neither runs off the list.
func TestLivePace(t *testing.T) {
	p, now := livePace{step: 1}, time.Now()
	sent := func(n int, took time.Duration, bytes int, whole bool) {
		for range n {
			now = now.Add(took)
			p.sent(took, bytes, whole, now)
		}
	}
	want := func(what string, step int) {
		t.Helper()
		if p.step != step {
			t.Errorf("%s: step %d, want %d", what, p.step, step)
		}
	}
	const full = 100_000
	sent(40, time.Second, full, true)
	want("slow", len(liveSteps)-1)
	sent(80, 10*time.Millisecond, full, true)
	want("fast", 0)
	sent(40, 150*time.Millisecond, full, true)
	want("steady", 0)

	// Small changes tell nothing by being fast, and little ones nothing by being slow.
	sent(40, time.Second, full, true)
	sent(80, 10*time.Millisecond, full/20, false)
	want("small and fast", len(liveSteps)-1)
	p = livePace{step: 1}
	sent(1, 100*time.Millisecond, full, true)
	sent(40, 400*time.Millisecond, 500, false)
	want("tiny and far away", 1)
	sent(40, 400*time.Millisecond, full/5, false)
	want("small and slow", len(liveSteps)-1)
}

// A screen on which little happens gets sharp, and a try that was too much isn't repeated all the time.
func TestLivePaceRest(t *testing.T) {
	p, now := livePace{step: 3}, time.Now()
	p.sent(150*time.Millisecond, 50_000, true, now)
	p.rest(now.Add(liveTry / 2))
	if p.step != 3 {
		t.Error("too early")
	}
	for range 5 {
		now = now.Add(liveTry + time.Second)
		p.rest(now)
	}
	if p.step != 0 {
		t.Errorf("not sharp: step %d", p.step)
	}
	p, ups := livePace{step: 4}, 0
	p.sent(150*time.Millisecond, 100_000, true, now)
	for range 1200 { // two minutes of a small video that only the smallest size is quick enough for
		now = now.Add(100 * time.Millisecond)
		was := p.step
		p.rest(now)
		if p.step < was {
			ups++
		}
		p.sent(time.Duration(5-p.step)*150*time.Millisecond, map[bool]int{true: 100_000, false: 20_000}[p.step != was], p.step != was, now)
	}
	if ups == 0 || ups > 12 {
		t.Errorf("%d tries", ups)
	}
	p = livePace{step: 4}
	p.sent(3*time.Second, 50_000, true, now)
	if p.rest(now.Add(time.Hour)); p.step != 4 {
		t.Error("tries a better one though this one takes seconds")
	}
}
