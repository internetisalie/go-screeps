package ui

import (
	"context"
	"sync"
	"time"
)

// frameClock runs the World page's animation frames (creep easing, the
// followed creep, the model-loading notice, pings, the map's own animations)
// only while there is something to animate. Wake starts it; a frame that
// reports nothing moved stops it, unless a Wake came after that frame was
// posted. Asleep, it posts nothing, so the other pages cost no CPU for it.
type frameClock struct {
	mu    sync.Mutex
	awake bool
	seq   uint64 // counts Wakes, so a stale idle frame cannot undo a newer one
	wake  chan struct{}
}

func newFrameClock() *frameClock { return &frameClock{wake: make(chan struct{}, 1)} }

// Wake makes the clock run frames until one reports nothing to animate. It is
// cheap and safe from any goroutine.
func (c *frameClock) Wake() {
	c.mu.Lock()
	c.awake = true
	c.seq++
	c.mu.Unlock()
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// idle puts the clock to sleep if no Wake came since seq.
func (c *frameClock) idle(seq uint64) {
	c.mu.Lock()
	if c.seq == seq {
		c.awake = false
	}
	c.mu.Unlock()
}

func (c *frameClock) state() (awake bool, seq uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.awake, c.seq
}

// run posts frame every period while awake, until ctx ends. post runs a
// function on the UI thread (gowaku.Post); frame reports whether anything
// still moves.
func (c *frameClock) run(ctx context.Context, period time.Duration, post func(func()), frame func() bool) {
	for {
		if awake, _ := c.state(); !awake {
			select {
			case <-ctx.Done():
				return
			case <-c.wake:
			}
			continue
		}
		timer := time.NewTimer(period)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		_, seq := c.state()
		post(func() {
			if ctx.Err() == nil && !frame() {
				c.idle(seq)
			}
		})
	}
}
