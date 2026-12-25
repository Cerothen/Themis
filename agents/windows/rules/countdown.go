package rules

import (
	"fmt"
	"math"
	"slices"
	"time"
)

// Ending is when the child's time ends: after Seconds, which pass by themselves (Clock) or only
// while time is used.
type Ending struct {
	Seconds int64
	Clock   bool
}

// Ends is when apps that follow the schedule get blocked, or nil when that is more than within
// seconds away. Unlike Policy.Total it knows that a window can end before its time is used up, and that
// another may follow it.
func Ends(in Input, within int64) *Ending {
	p := Decide(in)
	if in.Child == nil || p.Paused || p.Reason != "" || p.Slot == nil {
		return nil
	}
	in.Entries = slices.Clone(in.Entries)
	add := func(kind string, seconds int64) {
		in.Entries = append(in.Entries, Entry{ChildID: in.Child.ID, Kind: kind, Seconds: seconds, Ref: p.Slot.Ref, At: in.Now})
	}
	in.Allowance = nil
	if p.Planned > 0 { // the banked time the child added counts as drawn already
		add(BankSpent, p.Planned)
		p = Decide(in)
	}
	var gone int64
	// Each round goes to the next thing that ends.
	for range 10 {
		if p.Slot == nil {
			return nil
		}
		clock, left := int64((p.Slot.End.Sub(in.Now)+time.Second-1)/time.Second), int64(math.MaxInt64)
		if p.Remaining != nil {
			left = *p.Remaining
		}
		step := min(clock, left)
		if step > within-gone {
			return nil
		}
		gone += step
		in.Now = in.Now.Add(time.Duration(step) * time.Second)
		add(Used, step)
		p = Decide(in)
		if p.Paused {
			return nil
		}
		if p.Reason != "" {
			return &Ending{gone, clock < left}
		}
	}
	return nil
}

// FlashEvery is half of one flash of the bar, slow enough for everybody.
const FlashEvery = 500 * time.Millisecond

// CountdownText is "4:09". It says 0:00 only when nothing is left.
func CountdownText(left time.Duration) string {
	s := max(int64((left+time.Second-1)/time.Second), 0)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// Look is how the bar with the last minutes looks: full at Full before the end, and flashing from
// Flash on. Android has the same in CountdownLook.kt.
type Look struct {
	Full  time.Duration `json:"full"`
	Flash time.Duration `json:"flash"`
}

// Countdown is what the policies want, or nil without a bar.
func (c *Child) Countdown() *Look {
	if !c.Flag("time.countdown", false) {
		return nil
	}
	full := time.Duration(c.Int("time.countdown_minutes", 5)) * time.Minute
	return &Look{full, full * time.Duration(c.Int("time.countdown_flash_percent", 20)) / 100}
}

// Part is how much of the bar is filled, 0 to 1.
func (l Look) Part(left time.Duration) float64 {
	return max(min(float64(left)/float64(l.Full), 1), 0)
}

func (l Look) flash(left time.Duration, runs bool) bool {
	return runs && left <= l.Flash && left/FlashEvery%2 == 0
}

// Back is the colour (r, g, b) behind the filled part. That part is small in the end, so all of the
// bar flashes.
func (l Look) Back(left time.Duration, runs bool) [3]uint8 {
	if l.flash(left, runs) {
		return [3]uint8{0xb0, 0x14, 0x14}
	}
	return [3]uint8{0x24, 0x1a, 0x16}
}

// Color is orange at first, turning red (r, g, b) until the bar flashes, which it does only while
// time runs.
func (l Look) Color(left time.Duration, runs bool) [3]uint8 {
	orange, red := [3]uint8{0xff, 0x94, 0x17}, [3]uint8{0xe0, 0x20, 0x20}
	if left <= l.Flash {
		if l.flash(left, runs) {
			return [3]uint8{0xff, 0x8a, 0x80}
		}
		return red
	}
	f := min(float64(left-l.Flash)/float64(max(l.Full-l.Flash, 1)), 1)
	var c [3]uint8
	for i := range c {
		c[i] = uint8(math.Round(float64(red[i]) + (float64(orange[i])-float64(red[i]))*f))
	}
	return c
}
