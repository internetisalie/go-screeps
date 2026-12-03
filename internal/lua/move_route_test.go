package lua

import (
	"testing"

	"go-screeps/internal/engine"
)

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
	vm := &BotVM{world: world, UserID: "owner"}
	room := &engine.Room{Name: "W1N1", Entities: map[string]*engine.Entity{}}
	actor := &engine.Entity{ID: "runner", X: 10, Y: 10}
	dest := routeDest{room: room.Name, x: 13, y: 10}
	vm.rememberRoute(actor.ID, room.Name, dest, straightPath(13))
	room.Entities["wall"] = &engine.Entity{ID: "wall", Type: engine.StructureWall, X: 11, Y: 10}
	for range 5 {
		world.GameTime++
		if dir, _, _, ok := vm.routeStep(actor, room, dest, 5); !ok || dir != engine.Right {
			t.Fatalf("tick %d: blocked creep should keep its path; got dir %d ok %v", world.GameTime, dir, ok)
		}
	}
	world.GameTime++
	if _, _, _, ok := vm.routeStep(actor, room, dest, 5); ok {
		t.Fatal("path older than reusePath must be dropped")
	}
}

// The path is found by position: a creep further along takes the step from its tile, one
// pushed off the path searches again, and another destination or room never reuses it.
func TestReusedRouteFollowsPosition(t *testing.T) {
	world := engine.NewWorld()
	vm := &BotVM{world: world, UserID: "owner"}
	room := &engine.Room{Name: "W1N1", Entities: map[string]*engine.Entity{}}
	actor := &engine.Entity{ID: "runner", X: 12, Y: 10}
	dest := routeDest{room: room.Name, x: 14, y: 10}
	vm.rememberRoute(actor.ID, room.Name, dest, straightPath(14))
	if dir, _, _, ok := vm.routeStep(actor, room, dest, 5); !ok || dir != engine.Right {
		t.Fatalf("creep two steps along: dir %d ok %v", dir, ok)
	}
	if _, _, _, ok := vm.routeStep(actor, room, routeDest{room: room.Name, x: 20, y: 10}, 5); ok {
		t.Fatal("another destination must search again")
	}
	other := &engine.Room{Name: "W2N1", Entities: map[string]*engine.Entity{}}
	if _, _, _, ok := vm.routeStep(actor, other, dest, 5); ok {
		t.Fatal("a path found in another room must be dropped")
	}
	vm.rememberRoute(actor.ID, room.Name, dest, straightPath(14))
	actor.Y = 11
	if _, _, _, ok := vm.routeStep(actor, room, dest, 5); ok {
		t.Fatal("a creep off its path must search again")
	}
}

// A path used up ends moveTo with OK next to the target and ERR_NO_PATH elsewhere.
func TestReusedRouteUsedUp(t *testing.T) {
	world := engine.NewWorld()
	vm := &BotVM{world: world, UserID: "owner"}
	room := &engine.Room{Name: "W1N1", Entities: map[string]*engine.Entity{}}
	actor := &engine.Entity{ID: "runner", X: 12, Y: 10}
	near := routeDest{room: room.Name, x: 13, y: 10}
	vm.rememberRoute(actor.ID, room.Name, near, straightPath(12))
	if _, code, done, ok := vm.routeStep(actor, room, near, 5); !ok || !done || code != engine.OK {
		t.Fatalf("next to the target: code %d done %v ok %v", code, done, ok)
	}
	far := routeDest{room: room.Name, x: 20, y: 10}
	vm.rememberRoute(actor.ID, room.Name, far, straightPath(12))
	if _, code, done, ok := vm.routeStep(actor, room, far, 5); !ok || !done || code != engine.ErrNoPath {
		t.Fatalf("partial path used up: code %d done %v ok %v", code, done, ok)
	}
}
