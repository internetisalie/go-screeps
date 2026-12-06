package ui

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// The clock posts frames only while they report motion, and a Wake starts it
// again; a still view posts nothing.
func TestFrameClockSleepsWhenStill(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := newFrameClock()
	var frames, moving atomic.Int32
	moving.Store(3) // three frames of motion, then still
	post := func(f func()) { f() }
	go c.run(ctx, time.Millisecond, post, func() bool {
		frames.Add(1)
		return moving.Add(-1) >= 0
	})

	c.Wake()
	waitFor(t, func() bool { awake, _ := c.state(); return !awake })
	if n := frames.Load(); n != 4 {
		t.Fatalf("%d frames before sleeping, want 4 (3 moving, 1 still)", n)
	}
	time.Sleep(20 * time.Millisecond)
	if n := frames.Load(); n != 4 {
		t.Fatalf("asleep, the clock posted %d more frames", n-4)
	}

	moving.Store(1)
	c.Wake()
	waitFor(t, func() bool { return frames.Load() == 6 })
	waitFor(t, func() bool { awake, _ := c.state(); return !awake })
}

// A frame posted before a Wake that reports still must not put the clock to
// sleep: the Wake's change has not been drawn yet.
func TestFrameClockStaleIdleKeepsNewerWake(t *testing.T) {
	c := newFrameClock()
	c.Wake()
	_, seq := c.state()
	c.Wake()
	c.idle(seq)
	if awake, _ := c.state(); !awake {
		t.Fatal("a stale idle frame undid a newer Wake")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not reached")
		}
		time.Sleep(time.Millisecond)
	}
}
