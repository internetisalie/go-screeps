package lua

import (
	"testing"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// keep5 is moveTo's default cache: five ticks, serialized.
var keep5 = routeKeep{reuse: 5, serialize: true}

// straightPath runs right along row 10 from x=10 to toX.
func straightPath(toX int) []engine.PathStep {
	var steps []engine.PathStep
	for x := 11; x <= toX; x++ {
		steps = append(steps, engine.PathStep{X: x, Y: 10, DX: 1, Direction: engine.Right})
	}
	return steps
}

// creeps.js moveTo: a blocked creep keeps sending the path's direction until reusePath ticks
// have passed, whatever is on the next tile; then it searches again.
func TestReusedRouteKeepsPushingUntilExpiry(t *testing.T) {
	world := engine.NewWorld()
	vm := &BotVM{world: world, UserID: "owner", screepsMod: rt.NewTable()}
	room := &engine.Room{Name: "W1N1", Entities: map[string]*engine.Entity{}}
	actor := &engine.Entity{ID: "runner", Name: "runner", X: 10, Y: 10}
	dest := routeDest{room: room.Name, x: 13, y: 10}
	vm.rememberRoute(actor.Name, room.Name, dest, straightPath(13), keep5)
	room.Entities["wall"] = &engine.Entity{ID: "wall", Type: engine.StructureWall, X: 11, Y: 10}
	for range 5 {
		world.GameTime++
		if dir, _, _, ok := vm.routeStep(actor, room, dest, keep5); !ok || dir != engine.Right {
			t.Fatalf("tick %d: blocked creep should keep its path; got dir %d ok %v", world.GameTime, dir, ok)
		}
	}
	world.GameTime++
	if _, _, _, ok := vm.routeStep(actor, room, dest, keep5); ok {
		t.Fatal("path older than reusePath must be dropped")
	}
}

// The path is found by position: a creep further along takes the step from its tile, one
// pushed off the path searches again, and another destination or room never reuses it.
func TestReusedRouteFollowsPosition(t *testing.T) {
	world := engine.NewWorld()
	vm := &BotVM{world: world, UserID: "owner", screepsMod: rt.NewTable()}
	room := &engine.Room{Name: "W1N1", Entities: map[string]*engine.Entity{}}
	actor := &engine.Entity{ID: "runner", Name: "runner", X: 12, Y: 10}
	dest := routeDest{room: room.Name, x: 14, y: 10}
	vm.rememberRoute(actor.Name, room.Name, dest, straightPath(14), keep5)
	if dir, _, _, ok := vm.routeStep(actor, room, dest, keep5); !ok || dir != engine.Right {
		t.Fatalf("creep two steps along: dir %d ok %v", dir, ok)
	}
	if _, _, _, ok := vm.routeStep(actor, room, routeDest{room: room.Name, x: 20, y: 10}, keep5); ok {
		t.Fatal("another destination must search again")
	}
	other := &engine.Room{Name: "W2N1", Entities: map[string]*engine.Entity{}}
	if _, _, _, ok := vm.routeStep(actor, other, dest, keep5); ok {
		t.Fatal("a path found in another room must be dropped")
	}
	vm.rememberRoute(actor.Name, room.Name, dest, straightPath(14), keep5)
	actor.Y = 11
	if _, _, _, ok := vm.routeStep(actor, room, dest, keep5); ok {
		t.Fatal("a creep off its path must search again")
	}
}

// A path used up ends moveTo with OK next to the target and ERR_NO_PATH elsewhere.
func TestReusedRouteUsedUp(t *testing.T) {
	world := engine.NewWorld()
	vm := &BotVM{world: world, UserID: "owner", screepsMod: rt.NewTable()}
	room := &engine.Room{Name: "W1N1", Entities: map[string]*engine.Entity{}}
	actor := &engine.Entity{ID: "runner", Name: "runner", X: 12, Y: 10}
	near := routeDest{room: room.Name, x: 13, y: 10}
	vm.rememberRoute(actor.Name, room.Name, near, straightPath(12), keep5)
	if _, code, done, ok := vm.routeStep(actor, room, near, keep5); !ok || !done || code != engine.OK {
		t.Fatalf("next to the target: code %d done %v ok %v", code, done, ok)
	}
	far := routeDest{room: room.Name, x: 20, y: 10}
	vm.rememberRoute(actor.Name, room.Name, far, straightPath(12), keep5)
	if _, code, done, ok := vm.routeStep(actor, room, far, keep5); !ok || !done || code != engine.ErrNoPath {
		t.Fatalf("partial path used up: code %d done %v ok %v", code, done, ok)
	}
}

// The viewer shows the path ahead of a creep: from its tile on, nothing for a creep off the
// path or at its end.
func TestRouteAhead(t *testing.T) {
	route := moveRoute{dest: routeDest{room: "W1N1", x: 14, y: 10}, room: "W1N1", steps: straightPath(14)}
	for _, c := range []struct {
		x, y, first, n int
		ok             bool
	}{
		{10, 10, 11, 4, true}, // at the start: every step
		{12, 10, 13, 2, true}, // two along
		{14, 10, 0, 0, false}, // at the end
		{12, 11, 0, 0, false}, // pushed off
	} {
		got, ok := routeAhead(route, c.x, c.y)
		if ok != c.ok || len(got.Steps) != c.n || (ok && got.Steps[0].X != c.first) {
			t.Errorf("at (%d, %d): ok %v, %d steps %v", c.x, c.y, ok, len(got.Steps), got.Steps)
		}
		if ok && (got.DestX != 14 || got.DestRoom != "W1N1") {
			t.Errorf("at (%d, %d): dest %+v", c.x, c.y, got)
		}
	}
}

// The viewer reads the path from Memory.creeps[name]._move without creating anything.
func TestSavedRoute(t *testing.T) {
	world := engine.NewWorld()
	vm := &BotVM{world: world, UserID: "owner", screepsMod: rt.NewTable()}
	if _, ok := vm.savedRoute("runner"); ok {
		t.Fatal("no Memory: no route")
	}
	if tblGet(vm.screepsMod, "Memory").IsNil() == false {
		t.Fatal("reading must not create Memory")
	}
	dest := routeDest{room: "W1N1", x: 14, y: 10}
	vm.rememberRoute("runner", "W1N1", dest, straightPath(14), keep5)
	r, ok := vm.savedRoute("runner")
	if !ok || r.dest != dest || r.room != "W1N1" || len(r.steps) != 4 || r.steps[3].X != 14 {
		t.Fatalf("saved route %+v ok %v", r, ok)
	}
}
