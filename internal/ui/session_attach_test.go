package ui

import (
	"fmt"
	"strings"
	"testing"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
)

// When the home player has taken the rival's room, the viewer's rival fallback is refused there,
// warns, and leaves the room to the home player.
func TestAttachRivalLeavesConqueredRoom(t *testing.T) {
	world := engine.NewWorld()
	user := world.EnsureUser("Hivemind")
	for _, name := range []string{"W9N7", "W9N8"} {
		ctrl := world.GenerateRoom(name, 1).FindController()
		ctrl.User, ctrl.Level = user, 4
	}
	runner := lua.NewLocalRunner(world, "W9N7")
	defer runner.Close()
	var warned []string
	attachRival("W9N8", world, "W9N7", "Hivemind", 1, runner, func(f string, a ...any) { warned = append(warned, fmt.Sprintf(f, a...)) })
	if _, owner := world.RoomOwner("W9N8"); owner != "Hivemind" {
		t.Errorf("W9N8 owned by %q, want Hivemind", owner)
	}
	if ctrl := world.GetRoom("W9N8").FindController(); ctrl.Level != 4 {
		t.Errorf("W9N8 controller at level %d, want 4", ctrl.Level)
	}
	if len(runner.Bots()) != 0 {
		t.Errorf("bots %v, want none", runner.Bots())
	}
	if len(warned) != 1 || !strings.Contains(warned[0], "owned by") {
		t.Errorf("warnings %q, want one that the room is owned", warned)
	}
}
