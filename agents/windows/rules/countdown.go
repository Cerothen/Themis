package rules

import (
	"fmt"
	"math"
	"slices"
	"time"
)

// LastSeconds are counted down by a bar on the screen.
const LastSeconds = 300

// Ending is when the child's time ends: after Seconds, which pass by themselves (Clock) or only
// while time is used.
type Ending struct {
	Seconds int64
	Clock   bool
}

// Ends is when apps that follow the schedule get blocked, or nil when that is more than LastSeconds
// away. Unlike Policy.Remaining it knows that a window can end before its time is used up, that
// another may follow it, and that the child chose to use bank more seconds of banked time.
func Ends(in Input, bank int64) *Ending {
	p := Decide(in)
	if in.Child == nil || p.Paused || p.Reason != "" || p.Slot == nil {
		return nil
	}
	in.Entries = slices.Clone(in.Entries)
	add := func(kind string, seconds int64) {
		in.Entries = append(in.Entries, Entry{ChildID: in.Child.ID, Kind: kind, Seconds: seconds, Ref: p.Slot.Ref, At: in.Now})
	}
	if bank > 0 {
		add(BankSpent, bank)
		p = Decide(in)
	}
	var gone int64
	// Each round goes to the next thing that ends. A few are enough for so short a time.
	for range 5 {
		if p.Slot == nil {
			return nil
		}
		clock, left := int64((p.Slot.End.Sub(in.Now)+time.Second-1)/time.Second), int64(math.MaxInt64)
		if p.Remaining != nil {
			left = *p.Remaining
		}
		step := min(clock, left)
		if step > LastSeconds-gone {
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

// BankToCome are the seconds that BankToSpend will still draw into a slot, a minute at a time.
func BankToCome(s *Slot, es []Entry, allowance, bank int64) int64 {
	if !UsesBank(s) {
		return 0
	}
	return max(min(allowance-sum(es, BankSpent, s.Ref), bank), 0)
}

// How the bar looks. Android has the same in CountdownLook.kt.

// FlashEvery is half of one flash in the last minute, slow enough for everybody.
const FlashEvery = 500 * time.Millisecond

// CountdownText is "4:09". It says 0:00 only when nothing is left.
func CountdownText(left time.Duration) string {
	s := max(int64((left+time.Second-1)/time.Second), 0)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func flash(left time.Duration, runs bool) bool {
	return runs && left <= time.Minute && left/FlashEvery%2 == 0
}

// CountdownBack is the colour (r, g, b) behind the filled part. In the last minute that part is
// small, so all of the bar flashes.
func CountdownBack(left time.Duration, runs bool) [3]uint8 {
	if flash(left, runs) {
		return [3]uint8{0xb0, 0x14, 0x14}
	}
	return [3]uint8{0x24, 0x1a, 0x16}
}

// CountdownColor is orange at first and red (r, g, b) from the last minute on, which also flashes
// while time runs.
func CountdownColor(left time.Duration, runs bool) [3]uint8 {
	orange, red := [3]uint8{0xff, 0x94, 0x17}, [3]uint8{0xe0, 0x20, 0x20}
	if left <= time.Minute {
		if flash(left, runs) {
			return [3]uint8{0xff, 0x8a, 0x80}
		}
		return red
	}
	f := min(float64(left-time.Minute)/float64((LastSeconds-60)*time.Second), 1)
	var c [3]uint8
	for i := range c {
		c[i] = uint8(math.Round(float64(red[i]) + (float64(orange[i])-float64(red[i]))*f))
	}
	return c
}
