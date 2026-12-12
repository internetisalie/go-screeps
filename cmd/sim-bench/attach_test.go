package main

import (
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
