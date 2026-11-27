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
	room.Entities["blocker"] = &engine.Entity{Type: engine.TypeCreep, X: 13, Y: 10}
	if got := vm.nextRouteStep(actor, room, key, 5); got != 0 {
		t.Fatalf("occupied next step must replan, got %d", got)
	}
}
