package api

import (
	"sync"
	"time"
)

// cooldown is how long to leave a server alone that can't be reached or asks for fewer requests.
// A guard in front of it (fail2ban) that blocks this home would go on doing so while every timer
// keeps knocking. The Android app does the same.
type cooldown struct {
	mu       sync.Mutex
	failures int
	early    int // answers 425 and 429 in a row
	until    time.Time
}

const (
	freeFailures = 2 // a single lost request says nothing yet
	firstPause   = 5 * time.Second
	earlyPause   = time.Second
	longestPause = time.Minute
)

func (c *cooldown) allows(now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !now.Before(c.until)
}

// failed: requests that were on their way together count as one try.
func (c *cooldown) failed(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !now.Before(c.until) {
		c.failures++
		if n := c.failures - freeFailures - 1; n >= 0 {
			c.until = now.Add(min(firstPause<<min(n, 10), longestPause))
		}
	}
}

// slower: something in front of the server said "too early" (425) or "too many" (429). It pauses
// a little at once, for asked if it said how long.
func (c *cooldown) slower(now time.Time, asked time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !now.Before(c.until) {
		c.until = now.Add(min(max(asked, earlyPause<<min(c.early, 10)), longestPause))
		c.early++
	}
}

// answered: the server answered what was sent then. An answer to something from before a pause
// doesn't end it.
func (c *cooldown) answered(sent time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !sent.Before(c.until) {
		c.failures, c.early, c.until = 0, 0, time.Time{}
	}
}

func (c *cooldown) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.failures, c.early, c.until = 0, 0, time.Time{}
}
