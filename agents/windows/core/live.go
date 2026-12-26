package core

import (
	"bytes"
	"context"
	"time"

	"github.com/Cerothen/themis/agents/windows/api"
	"github.com/Cerothen/themis/agents/windows/tiles"
)

const (
	liveGap     = 80 * time.Millisecond // at most about 12 pictures a second
	liveRepeat  = 3 * time.Second       // a screen that stays the same is still sent this often
	soundGap    = 100 * time.Millisecond
	soundRepeat = 2 * time.Second  // that sound is on is still told this often while nothing plays
	livePatient = 30 * time.Second // without a picture for so long, the live view ends
)

// liveSteps are the pictures of a live view, from the best to what a slow connection carries.
var liveSteps = []Picture{
	{Width: 1600, Quality: 70, Live: true}, {Width: 1280, Quality: 60, Live: true}, {Width: 1024, Quality: 50, Live: true},
	{Width: 800, Quality: 45, Live: true}, {Width: 640, Quality: 40, Live: true},
}

// livePace picks the step by how long pictures take to send. What changed in a small part of the screen
// says little about a whole picture, so that only counts when it is slow. Once nothing larger came for
// a while the next better step is tried, so that a screen that stands still gets sharp.
type livePace struct {
	step    int
	took    time.Duration // on average
	full    int           // bytes of the last whole picture
	fullIn  time.Duration // and how long it took
	counted time.Time     // when the last one came that counts
	wait    time.Duration // before a better step is tried
	tried   bool          // the last step up was only a try
}

const (
	liveSlow, liveFast = 250 * time.Millisecond, 80 * time.Millisecond
	liveStart          = 150 * time.Millisecond
	liveTry            = 3 * time.Second
	liveTryMost        = 48 * time.Second
	liveSmall          = 8 << 10 // so few bytes tell only how far away the server is
)

func (p *livePace) sent(took time.Duration, bytes int, whole bool, now time.Time) {
	if p.took == 0 {
		p.took, p.wait = took, liveTry
	}
	if whole {
		p.full, p.fullIn = bytes, took
	}
	if !whole && 4*bytes < p.full && (bytes < liveSmall || took <= p.took) {
		return
	}
	p.counted = now
	p.took = (3*p.took + took) / 4
	switch {
	case p.took > liveSlow && p.step < len(liveSteps)-1:
		p.step++
		if p.tried {
			p.wait = min(2*p.wait, liveTryMost)
		}
		p.tried = false
	case p.took < liveFast && p.step > 0:
		p.step--
		p.wait, p.tried = liveTry, false
	default:
		return
	}
	p.took = liveStart // see how the new size does before changing again
}

// rest is called while little changes on the screen.
func (p *livePace) rest(now time.Time) {
	if p.step == 0 || p.full == 0 || p.fullIn > time.Second || now.Sub(p.counted) < p.wait {
		return
	}
	p.step--
	p.took, p.counted, p.tried = liveStart, now, true
}

// pictures takes pictures of the screen and sends them, until nobody watches live view number
// mine any more: a whole one first, then what changed. While one is on its way the next is taken already.
func (a *Agent) pictures(mine int) {
	pace := livePace{step: 1}
	type result struct {
		api.FrameAnswer
		err   error
		took  time.Duration
		bytes int
		whole bool
	}
	var (
		base   uint64 // the picture that the server has, or gets now; 0 for none
		at     int    // the step it was taken with
		last   []byte // the last whole picture
		sum    uint32 // that one's
		number uint32 // how many messages came since
		parts  bool   // the server takes them
		sentAt time.Time
	)
	var way chan result // the picture on its way, if any
	good := time.Now()
	// arrived waits for it; false ends the live view.
	arrived := func() bool {
		if way == nil {
			return true
		}
		r := <-way
		way = nil
		if r.err != nil {
			a.log.Debug("live view", "err", r.err)
			time.Sleep(time.Second)
			base = 0
			return true
		}
		good = time.Now()
		pace.sent(r.took, r.bytes, r.whole, good)
		parts = r.Tiles
		if r.Whole || !parts && number > 0 {
			base = 0
		}
		return r.KeepSharing
	}
	for time.Since(good) < livePatient {
		began := time.Now()
		pace.rest(began)
		a.mu.Lock()
		on, seat := a.sharing && a.shares == mine && a.seat.Active(), a.seat
		step := pace.step
		how := liveSteps[step]
		how.Awake = a.live // whoever only watches leaves the display as it is
		a.mu.Unlock()
		if !on {
			break
		}
		how.Parts = parts
		if step == at { // another size or quality is for all of the screen
			how.Base = base
		}
		shot, err := a.os.View(seat, how)
		if !arrived() {
			return
		}
		if err != nil {
			a.log.Debug("live view", "err", err)
			time.Sleep(time.Second)
			continue
		}
		if base == 0 && shot.Whole == nil {
			continue // it builds on a picture that got lost
		}
		var send []byte
		switch {
		case shot.Whole != nil:
			send, last, sum, number = shot.Whole, shot.Whole, tiles.Sum(shot.Whole), 0
		case shot.Part != nil || parts && time.Since(sentAt) > liveRepeat:
			number++
			send = tiles.Message(sum, number, shot)
		case time.Since(sentAt) > liveRepeat:
			send = last
		}
		base, at = shot.ID, step
		if send != nil {
			sentAt = time.Now()
			c := make(chan result, 1)
			way = c
			whole := number == 0
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				at := time.Now()
				answer, err := a.Client.PutFrame(ctx, send)
				c <- result{answer, err, time.Since(at), len(send), whole}
			}()
		} else {
			good = time.Now()
		}
		time.Sleep(liveGap - time.Since(began))
	}
	arrived()
}

// sounds sends what the computer plays while live view number mine goes on and a parent wants to hear it.
func (a *Agent) sounds(mine int) {
	os, ok := a.os.(Listener)
	if !ok {
		return
	}
	var said time.Time
	for ; ; time.Sleep(soundGap) {
		a.mu.Lock()
		on, loud, seat := a.sharing && a.shares == mine, a.loud && a.seat.Active(), a.seat
		a.mu.Unlock()
		if !on {
			return
		}
		if !loud {
			continue
		}
		b, err := os.Sound(seat)
		if err != nil {
			a.log.Debug("live sound", "err", err)
			time.Sleep(time.Second)
			continue
		}
		if len(bytes.Trim(b, "\x00")) == 0 {
			if time.Since(said) < soundRepeat {
				continue
			}
			b = nil
		}
		said = time.Now()
		// Long, because giving up in the middle of a message closes the connection.
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := a.Client.PutSound(ctx, SoundRate, b); err != nil {
			a.log.Debug("live sound", "err", err)
		}
		cancel()
	}
}
