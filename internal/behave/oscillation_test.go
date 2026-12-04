package behave_test

import (
	"strings"
	"testing"

	"go-screeps/internal/behave"
	"go-screeps/internal/engine"
)

// world is one room with one creep of user Alice, which run moves and acts tick by tick.
func world() (*engine.World, *engine.Entity) {
	w := engine.NewWorld()
	w.Users["1"] = "Alice"
	c := &engine.Entity{ID: "c1", Name: "hauler1", Type: engine.TypeCreep, User: "1", X: 10, Y: 10}
	w.Rooms["W1N1"] = &engine.Room{Name: "W1N1", Entities: map[string]*engine.Entity{c.ID: c}}
	return w, c
}

// run steps the world n ticks; step places the creep for tick i and says what it did.
func run(wt *behave.Watcher, w *engine.World, c *engine.Entity, n int, step func(i int) (x int, action string)) {
	for i := range n {
		w.GameTime++
		x, action := step(i)
		c.X, c.ActionLog = x, nil
		if action != "" {
			c.SetAction(action, 0, 0)
		}
		wt.Observe(w)
	}
}

func TestOscillationFlagged(t *testing.T) {
	w, c := world()
	wt := &behave.Watcher{Describe: func(user, creep string) string { return user + ":" + creep + " role=hauler" }}
	run(wt, w, c, 50, func(i int) (int, string) { return 10 + i%2, "" })
	eps := wt.Episodes()
	if len(eps) != 1 {
		t.Fatalf("episodes = %d, want 1", len(eps))
	}
	e := eps[0]
	if e.Creep != "hauler1" || e.User != "Alice" || e.Ticks() != 50 || e.Moves != 49 || len(e.Tiles) != 2 {
		t.Fatalf("episode = %+v", e)
	}
	if e.Note != "Alice:hauler1 role=hauler" {
		t.Fatalf("note = %q", e.Note)
	}
	if r := behave.Report(eps, 0); !strings.Contains(r, "Alice=1") || !strings.Contains(r, "W1N1 10,10; W1N1 11,10") {
		t.Fatalf("report:\n%s", r)
	}
}

func TestOscillationNotFlagged(t *testing.T) {
	cases := map[string]func(i int) (int, string){
		"walking":   func(i int) (int, string) { return i % 50, "" },
		"working":   func(i int) (int, string) { return 10 + i%2, map[bool]string{true: "harvest"}[i%5 == 0] },
		"parked":    func(int) (int, string) { return 10, "" },
		"few moves": func(i int) (int, string) { return 10 + (i/4)%2, "" },
	}
	for name, step := range cases {
		t.Run(name, func(t *testing.T) {
			w, c := world()
			wt := &behave.Watcher{}
			run(wt, w, c, 60, step)
			if eps := wt.Episodes(); len(eps) != 0 {
				t.Fatalf("episodes = %+v, want none", eps)
			}
		})
	}
}

// A creep that is only healed or handed energy is still not acting itself.
func TestOscillationPassiveActions(t *testing.T) {
	w, c := world()
	wt := &behave.Watcher{}
	run(wt, w, c, 30, func(i int) (int, string) { return 10 + i%2, "healed" })
	if eps := wt.Episodes(); len(eps) != 1 {
		t.Fatalf("episodes = %d, want 1", len(eps))
	}
}

func TestOscillationEndsOnDeathAndWork(t *testing.T) {
	w, c := world()
	wt := &behave.Watcher{}
	run(wt, w, c, 30, func(i int) (int, string) { return 10 + i%2, "" })
	run(wt, w, c, 5, func(int) (int, string) { return 10, "build" })
	run(wt, w, c, 30, func(i int) (int, string) { return 10 + i%2, "" })
	delete(w.Rooms["W1N1"].Entities, c.ID)
	w.GameTime++
	wt.Observe(w)
	eps := wt.Episodes()
	if len(eps) != 2 {
		t.Fatalf("episodes = %+v, want 2", eps)
	}
	if eps[0].Start != 2 || eps[0].End != 31 || eps[1].End != 66 {
		t.Fatalf("episodes = %+v", eps)
	}
}

// A creep moving on every other tick sits at the MinMoves limit, so windows qualify and lapse
// in turn; that is one episode, not a run of overlapping ones.
func TestOscillationFlickerIsOneEpisode(t *testing.T) {
	w, c := world()
	wt := &behave.Watcher{}
	run(wt, w, c, 60, func(i int) (int, string) { return 10 + (i/2)%2, "" })
	eps := wt.Episodes()
	if len(eps) != 1 || eps[0].Ticks() < 40 || len(eps[0].Tiles) != 2 {
		t.Fatalf("episodes %+v", eps)
	}
	if eps[0].Moves != 29 {
		t.Errorf("moves %d, want 29", eps[0].Moves)
	}
}
