package core

import (
	"testing"
	"time"
)

// A slow connection gets smaller pictures, a fast one better ones, and neither runs off the list.
func TestLivePace(t *testing.T) {
	p := livePace{step: 1}
	for range 40 {
		p.sent(time.Second)
	}
	if p.step != len(liveSteps)-1 {
		t.Errorf("slow: step %d", p.step)
	}
	for range 80 {
		p.sent(10 * time.Millisecond)
	}
	if p.step != 0 {
		t.Errorf("fast: step %d", p.step)
	}
	for range 40 {
		p.sent(150 * time.Millisecond)
	}
	if p.step != 0 {
		t.Errorf("steady: step %d", p.step)
	}
}
