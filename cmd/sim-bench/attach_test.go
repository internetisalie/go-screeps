package main

import (
	"path/filepath"
	"strings"
	"testing"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
	"go-screeps/internal/presets"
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
	home, rival, err := attachBots(world, runner, "W9N7", "W9N8", "starter", "raider", &lua.SaveFile{})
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
	loadMatch(world, "", "", "W9N7", 3, presets.WorldShape{})
	if err := inWorld(world, "W9N7", "W9N8"); err != nil {
		t.Errorf("W9N7 and W9N8: %v", err)
	}
	if _, err := playMeasure(3, 10, "W9N7", "W11N8", "starter", "raider", false); err == nil || !strings.Contains(err.Error(), "outside the world (W10N10–W0N0)") {
		t.Errorf("-measure with a -rival outside the world: %v", err)
	}
	err := inWorld(world, "W9N7", "W11N8")
	if err == nil || err.Error() != "-rival W11N8 is outside the world (W10N10–W0N0)" {
		t.Errorf("err %v, want -rival W11N8 refused", err)
	}
}

// A -state save made before bounds loads with the sector holding its rooms as its bounds.
func TestLoadMatchBoundsAnOldSave(t *testing.T) {
	old := engine.NewWorld()
	presets.EnsureNeighborhood(old, "W5N5", 3, 2)
	runner := lua.NewLocalRunner(old, "W5N5")
	path := filepath.Join(t.TempDir(), "old.json")
	if err := runner.SaveState(path); err != nil {
		t.Fatal(err)
	}
	runner.Close()

	world := engine.NewWorld()
	loadMatch(world, path, "", "W5N5", 3, presets.WorldShape{})
	if world.Bounds == nil || world.Bounds.String() != "W10N10–W0N0" || len(world.RoomNames()) != 121 {
		t.Errorf("old save loaded with bounds %v and %d rooms", world.Bounds, len(world.RoomNames()))
	}
}

// -world-size and -highways shape a new match's world.
func TestLoadMatchWorldShape(t *testing.T) {
	world := engine.NewWorld()
	loadMatch(world, "", "", "W9N7", 3, presets.WorldShape{Size: presets.WorldSize{Across: 2, Down: 1}, NoHighways: true})
	if world.Bounds.String() != "W20N10–W0N0" || len(world.RoomNames()) != 231 {
		t.Errorf("a 2x1 world: %s with %d rooms", world.Bounds, len(world.RoomNames()))
	}
	if world.GetRoom("W10N5").FindController() == nil {
		t.Error("highways off still laid out W10N5 as a highway")
	}
}

// A replayed save keeps its bots' scripts; -rival-bot changes the one in -rival.
func TestAttachBotsKeepsSavedScripts(t *testing.T) {
	world := engine.NewWorld()
	loadMatch(world, "", "", "W9N7", 3, presets.WorldShape{})
	runner := lua.NewLocalRunner(world, "W9N7")
	if _, _, err := attachBots(world, runner, "W9N7", "W9N8", "", "merchant", nil); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "save.json")
	if err := runner.SaveState(path); err != nil {
		t.Fatal(err)
	}
	runner.Close()
	for spec, want := range map[string]string{"": "merchant", "raider": "raider"} {
		world := engine.NewWorld()
		saved := loadMatch(world, path, "", "W9N7", 3, presets.WorldShape{})
		runner := lua.NewLocalRunner(world, "W9N7")
		defer runner.Close()
		home, rival, err := attachBots(world, runner, "W9N7", "W9N8", "", spec, saved)
		if err != nil {
			t.Fatal(err)
		}
		if h, r := scriptOf(runner, home), scriptOf(runner, rival); h != "starter" || r != want {
			t.Errorf("-rival-bot %q: %s plays %q and %s %q, want starter and %q", spec, home, h, rival, r, want)
		}
	}
}
