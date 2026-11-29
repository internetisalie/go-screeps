package lua

import (
	"testing"

	"go-screeps/internal/engine"
)

func TestReusedRouteRequiresProgressAndWalkableNextTile(t *testing.T) {
	world := engine.NewWorld()
	vm := &BotVM{world: world, UserID: "owner"}
	room := &engine.Room{Name: "W1N1", Entities: map[string]*engine.Entity{}}
	actor := &engine.Entity{ID: "runner", X: 10, Y: 10}
	key := routeKey{room: room.Name, goal: engine.Goal{X: 13, Y: 10}}
	path := []engine.PathStep{{X: 11, Y: 10, Direction: engine.Right}, {X: 12, Y: 10, Direction: engine.Right}, {X: 13, Y: 10, Direction: engine.Right}}
	vm.rememberRoute(actor.ID, key, 5, path)
	world.GameTime++
	if got := vm.nextRouteStep(actor, room, key, 5); got != 0 {
		t.Fatalf("failed first move must replan, got %d", got)
	}
	vm.rememberRoute(actor.ID, key, 5, path)
	actor.X = 11
	if got := vm.nextRouteStep(actor, room, key, 5); got != engine.Right {
		t.Fatalf("clear next step: got %d", got)
	}
	actor.X = 12
	room.Entities["wall"] = &engine.Entity{Type: engine.StructureWall, X: 13, Y: 10}
	if got := vm.nextRouteStep(actor, room, key, 5); got != 0 {
		t.Fatalf("obstructed next step must replan, got %d", got)
	}
}

// A creep on the next tile must not force a re-plan: two creeps meeting head-on keep their
// routes and swap, instead of both side-stepping and oscillating.
func TestReusedRouteKeepsGoingThroughACreep(t *testing.T) {
	world := engine.NewWorld()
	vm := &BotVM{world: world, UserID: "owner"}
	room := &engine.Room{Name: "W1N1", Entities: map[string]*engine.Entity{}}
	actor := &engine.Entity{ID: "runner", X: 11, Y: 10}
	key := routeKey{room: room.Name, goal: engine.Goal{X: 13, Y: 10}}
	path := []engine.PathStep{{X: 11, Y: 10, Direction: engine.Right}, {X: 12, Y: 10, Direction: engine.Right}, {X: 13, Y: 10, Direction: engine.Right}}
	vm.rememberRoute(actor.ID, key, 5, path)
	room.Entities["oncoming"] = &engine.Entity{ID: "oncoming", Type: engine.TypeCreep, User: "owner", X: 12, Y: 10}
	if got := vm.nextRouteStep(actor, room, key, 5); got != engine.Right {
		t.Fatalf("creep on next step: got %d, want %d", got, engine.Right)
	}
}
