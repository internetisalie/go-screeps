package main

import (
	"strings"
	"testing"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
)

// A line resumed after the starter has taken the raider's room must leave the room with the
// starter: attaching the raider there would claim its controller back and send the starter's
// waves against its own room.
func TestAttachBotsLeavesConqueredRivalRoom(t *testing.T) {
	world := engine.NewWorld()
	user := world.EnsureUser("Hivemind")
	for _, name := range []string{"W9N7", "W9N8"} {
		room := world.GenerateRoom(name, 1)
		ctrl := room.FindController()
		if ctrl == nil {
			t.Fatalf("%s has no controller", name)
		}
		ctrl.User, ctrl.Level = user, 4
	}
	runner := lua.NewLocalRunner(world, "W9N7")
	defer runner.Close()
	home, rival, err := attachBots(world, runner, "W9N7", "W9N8", "starter", "raider", true)
	if err != nil {
		t.Fatal(err)
	}
	if home != "Hivemind" || rival != "" {
		t.Errorf("attached home %q, rival %q; want Hivemind and none", home, rival)
	}
	if _, owner := world.RoomOwner("W9N8"); owner != "Hivemind" {
		t.Errorf("W9N8 owned by %q after resuming, want Hivemind", owner)
	}
}

// A -rival outside the generated world fails the match, naming the world's bounds.
func TestInWorldRefusesARoomOutsideTheWorld(t *testing.T) {
	world := engine.NewWorld()
	loadMatch(world, "", "", "W9N7", 3)
	if err := inWorld(world, "W9N7", "W9N8"); err != nil {
		t.Errorf("W9N7 and W9N8: %v", err)
	}
	if _, err := playMeasure(3, 10, "W9N7", "W11N8", "starter", "raider"); err == nil || !strings.Contains(err.Error(), "outside the world (W10N10–W0N0)") {
		t.Errorf("-measure with a -rival outside the world: %v", err)
	}
	err := inWorld(world, "W9N7", "W11N8")
	if err == nil || err.Error() != "-rival W11N8 is outside the world (W10N10–W0N0)" {
		t.Errorf("err %v, want -rival W11N8 refused", err)
	}
}
