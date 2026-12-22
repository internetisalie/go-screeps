package ui

import (
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// The clock posts frames only while they report motion, and a Wake starts it
// again; a still view posts nothing.
func TestFrameClockSleepsWhenStill(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newFrameClock()
		var frames, moving atomic.Int32
		post := func(f func()) { f() }
		go c.run(t.Context(), time.Millisecond, post, func() bool {
			frames.Add(1)
			return moving.Add(-1) >= 0
		})
		// after is how many frames the clock posted in a second, and that it then sleeps.
		after := func() int32 {
			t.Helper()
			before := frames.Load()
			time.Sleep(time.Second)
			synctest.Wait()
			if awake, _ := c.state(); awake {
				t.Fatal("still awake after a second")
			}
			return frames.Load() - before
		}

		moving.Store(3) // three frames of motion, then still
		c.Wake()
		if n := after(); n != 4 {
			t.Fatalf("%d frames before sleeping, want 4 (3 moving, 1 still)", n)
		}
		if n := after(); n != 0 {
			t.Fatalf("asleep, the clock posted %d frames", n)
		}
		moving.Store(1)
		c.Wake()
		if n := after(); n != 2 {
			t.Fatalf("%d frames after a second Wake, want 2 (1 moving, 1 still)", n)
		}
	})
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
