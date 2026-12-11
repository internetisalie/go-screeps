package behave_test

import (
	"strings"
	"testing"

	"go-screeps/internal/behave"
	"go-screeps/internal/engine"
)

func body(parts ...string) []engine.BodyPart {
	out := make([]engine.BodyPart, len(parts))
	for i, p := range parts {
		out[i] = engine.BodyPart{Type: p, Hits: 100}
	}
	return out
}

// runIdle steps the world n ticks; step places the creep for tick i and says what it did.
func runIdle(iw *behave.IdleWatcher, w *engine.World, c *engine.Entity, n int, step func(i int) (x int, action string)) {
	for i := range n {
		w.GameTime++
		x, action := step(i)
		c.X, c.ActionLog = x, nil
		if action != "" {
			c.SetAction(action, 0, 0)
		}
		iw.Observe(w)
	}
}

func TestIdleWandering(t *testing.T) {
	w, c := world()
	c.Body = body(engine.PartWork, engine.PartCarry, engine.PartMove)
	iw := &behave.IdleWatcher{Config: behave.IdleConfig{Window: 100}, Describe: func(user, creep string) string { return "role=builder" }}
	// Works on tick 0, then walks up and down a corridor for 150 ticks, then works again.
	runIdle(iw, w, c, 160, func(i int) (int, string) {
		switch {
		case i == 0 || i == 151:
			return 10, "build"
		case i > 151:
			return 10, "build"
		}
		return 10 + i%8, ""
	})
	eps := iw.Episodes()
	if len(eps) != 1 {
		t.Fatalf("episodes %+v", eps)
	}
	e := eps[0]
	if e.Creep != "hauler1" || e.User != "Alice" || e.Ticks() != 150 || !e.Wandering() || e.Tiles != 8 || e.Note != "role=builder" {
		t.Fatalf("episode %+v", e)
	}
	if r := behave.IdleReport(eps, 0); !strings.Contains(r, "wandering=1 Alice=1") || !strings.Contains(r, "(150) wandering") {
		t.Fatalf("report:\n%s", r)
	}
}

// TestIdleTravelling follows a creep that walks a long way to its work, a tile every five
// ticks: slow, but onto a new tile each time, so not wandering.
func TestIdleTravelling(t *testing.T) {
	w, c := world()
	c.Body = body(engine.PartWork, engine.PartCarry, engine.PartMove)
	iw := &behave.IdleWatcher{Config: behave.IdleConfig{Window: 100}}
	runIdle(iw, w, c, 150, func(i int) (int, string) { return 1 + i/5, "" })
	eps := iw.Episodes()
	if len(eps) != 1 || eps[0].Wandering() || !eps[0].Travelling() || eps[0].Moves != 29 || eps[0].Tiles != 30 {
		t.Fatalf("episodes %+v", eps)
	}
	if r := behave.IdleReport(eps, 0); !strings.Contains(r, "wandering=0\n") || !strings.Contains(r, "travelling") {
		t.Fatalf("report:\n%s", r)
	}
}

func TestIdleWaiting(t *testing.T) {
	w, c := world()
	c.Body = body(engine.PartCarry, engine.PartMove)
	iw := &behave.IdleWatcher{Config: behave.IdleConfig{Window: 100}}
	runIdle(iw, w, c, 120, func(i int) (int, string) { return 10 + (i/50)%2, "" })
	eps := iw.Episodes()
	if len(eps) != 1 || eps[0].Ticks() != 120 || eps[0].Wandering() || eps[0].Moves != 2 {
		t.Fatalf("episodes %+v", eps)
	}
	if r := behave.IdleReport(eps, 0); !strings.Contains(r, "wandering=0\n") || !strings.Contains(r, "waiting") {
		t.Fatalf("report:\n%s", r)
	}
}

func TestIdleNotFlagged(t *testing.T) {
	cases := map[string]struct {
		body []engine.BodyPart
		step func(i int) (int, string)
	}{
		"working often": {body(engine.PartWork, engine.PartMove), func(i int) (int, string) {
			return i % 40, map[bool]string{true: "harvest"}[i%90 == 0]
		}},
		"handed energy": {body(engine.PartCarry, engine.PartMove), func(i int) (int, string) {
			return 10, map[bool]string{true: "receive"}[i%90 == 0]
		}},
		"soldier":   {body(engine.PartAttack, engine.PartCarry, engine.PartMove), func(i int) (int, string) { return i % 40, "" }},
		"claimer":   {body(engine.PartClaim, engine.PartMove), func(i int) (int, string) { return i % 40, "" }},
		"scout":     {body(engine.PartMove), func(i int) (int, string) { return i % 40, "" }},
		"too short": {body(engine.PartWork, engine.PartMove), func(i int) (int, string) { return i % 40, "" }},
	}
	for name, c := range cases {
		w, cr := world()
		cr.Body = c.body
		iw := &behave.IdleWatcher{Config: behave.IdleConfig{Window: 100}}
		n := 300
		if name == "too short" {
			n = 99
		}
		runIdle(iw, w, cr, n, c.step)
		if eps := iw.Episodes(); len(eps) != 0 {
			t.Errorf("%s: %+v", name, eps)
		}
	}
}

// A creep that dies idle ends its episode where it was last seen.
func TestIdleDeath(t *testing.T) {
	w, c := world()
	c.Body = body(engine.PartWork, engine.PartMove)
	iw := &behave.IdleWatcher{Config: behave.IdleConfig{Window: 100}}
	runIdle(iw, w, c, 130, func(i int) (int, string) { return 10 + i%5, "" })
	delete(w.Rooms["W1N1"].Entities, c.ID)
	w.GameTime++
	iw.Observe(w)
	if eps := iw.Episodes(); len(eps) != 1 || eps[0].Ticks() != 130 || eps[0].End != w.GameTime-1 {
		t.Fatalf("episodes %+v", eps)
	}
}
