package core

import (
	"bytes"
	"context"
	"time"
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

// livePace picks the step by how long pictures take to send.
type livePace struct {
	step int
	took time.Duration // on average
}

func (p *livePace) sent(took time.Duration) {
	if p.took == 0 {
		p.took = took
	}
	p.took = (3*p.took + took) / 4
	switch {
	case p.took > 250*time.Millisecond && p.step < len(liveSteps)-1:
		p.step++
	case p.took < 80*time.Millisecond && p.step > 0:
		p.step--
	default:
		return
	}
	p.took = 150 * time.Millisecond // see how the new size does before changing again
}

// pictures takes pictures of the screen and sends them, until nobody watches live view number
// mine any more. While one is on its way the next is taken already.
func (a *Agent) pictures(mine int) {
	pace := livePace{step: 1}
	type result struct {
		keep bool
		err  error
		took time.Duration
	}
	var last []byte
	var sentAt time.Time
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
			last = nil
			return true
		}
		good = time.Now()
		pace.sent(r.took)
		return r.keep
	}
	for time.Since(good) < livePatient {
		began := time.Now()
		a.mu.Lock()
		on, seat := a.sharing && a.shares == mine && a.seat.Active(), a.seat
		how := liveSteps[pace.step]
		how.Awake = a.live // whoever only watches leaves the display as it is
		a.mu.Unlock()
		if !on {
			break
		}
		jpeg, err := a.os.Screenshot(seat, how)
		if !arrived() {
			return
		}
		if err != nil {
			a.log.Debug("live view", "err", err)
			time.Sleep(time.Second)
			continue
		}
		if !bytes.Equal(jpeg, last) || time.Since(sentAt) > liveRepeat {
			last, sentAt = jpeg, time.Now()
			c := make(chan result, 1)
			way = c
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				at := time.Now()
				keep, err := a.Client.PutFrame(ctx, jpeg)
				c <- result{keep, err, time.Since(at)}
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
