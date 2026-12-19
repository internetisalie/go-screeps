package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-screeps/internal/presets"
)

// A new world is the sector W10N10 to W0N0, and a rival or -bot room outside it
// is refused with a warning naming the world's bounds, not generated.
func TestOpenLocalGeneratesTheSector(t *testing.T) {
	var s viewerSession
	v := localLaunch{
		source: generatedWorld{}, bots: embeddedBots{rival: "W11N8"}, statePath: filepath.Join(t.TempDir(), "world.json"),
		tickPeriod: time.Hour, seed: 5,
	}
	runner, _ := s.openLocal(v, "W9N7", true)
	t.Cleanup(runner.Close)
	w := runner.World()
	if w.Bounds == nil || w.Bounds.String() != "W10N10–W0N0" || len(w.RoomNames()) != 121 {
		t.Fatalf("bounds %v, %d rooms; want W10N10–W0N0 and 121", w.Bounds, len(w.RoomNames()))
	}
	if w.GetRoom("W11N8") != nil {
		t.Error("the rival's room outside the world was generated")
	}
	if !warned(s.warnings, "rival room W11N8 is outside the world (W10N10–W0N0)") {
		t.Errorf("warnings %q, want the rival refused", s.warnings)
	}

	s.warnings = nil
	attachDirectories("Far=bots/starter@W9N12", nil, w, "W9N7", 5, false, s.warn)
	if w.GetRoom("W9N12") != nil || !warned(s.warnings, "bot room W9N12 is outside the world (W10N10–W0N0)") {
		t.Errorf("-bot outside the world: warnings %q", s.warnings)
	}
}

func warned(warnings []string, want string) bool {
	for _, w := range warnings {
		if strings.Contains(w, want) {
			return true
		}
	}
	return false
}

// A save made before bounds opens with the sectors holding its rooms as its bounds.
func TestOpenLocalBoundsAnOldSave(t *testing.T) {
	var s viewerSession
	v := localLaunch{
		source: generatedWorld{}, bots: embeddedBots{}, statePath: filepath.Join(t.TempDir(), "world.json"),
		tickPeriod: time.Hour, seed: 5,
	}
	runner, _ := s.openLocal(v, "W9N7", true)
	runner.World().Bounds = nil
	if err := runner.SaveState(v.statePath); err != nil {
		t.Fatal(err)
	}
	runner.Close()

	runner, _ = s.openLocal(v, "W9N7", false)
	t.Cleanup(runner.Close)
	if b := runner.World().Bounds; b == nil || b.String() != "W10N10–W0N0" {
		t.Errorf("an old save opened with bounds %v, want W10N10–W0N0", b)
	}
}

// -world-size and -highways shape a new world: a 2x2 world grows north-west from W0N0, and with highways off a room on the 10 line has a controller.
func TestOpenLocalWorldShape(t *testing.T) {
	var s viewerSession
	v := localLaunch{
		source: generatedWorld{}, bots: embeddedBots{}, statePath: filepath.Join(t.TempDir(), "world.json"),
		tickPeriod: time.Hour, seed: 5, shape: presets.WorldShape{Size: presets.WorldSize{Across: 2, Down: 2}, NoHighways: true},
	}
	runner, _ := s.openLocal(v, "W9N7", true)
	t.Cleanup(runner.Close)
	w := runner.World()
	if w.Bounds == nil || w.Bounds.String() != "W20N20–W0N0" || len(w.RoomNames()) != 441 {
		t.Fatalf("bounds %v, %d rooms; want W20N20–W0N0 and 441", w.Bounds, len(w.RoomNames()))
	}
	if w.HighwayRooms || w.GetRoom("W10N7").FindController() == nil {
		t.Error("highways off still laid out W10N7 as a highway")
	}
}

// A launch room outside the world is warned about, and the world is still the one of its size.
func TestOpenLocalRefusesALaunchRoomOutsideTheWorld(t *testing.T) {
	var s viewerSession
	v := localLaunch{
		source: generatedWorld{}, bots: embeddedBots{}, statePath: filepath.Join(t.TempDir(), "world.json"),
		tickPeriod: time.Hour, seed: 5,
	}
	runner, _ := s.openLocal(v, "E5S5", true)
	t.Cleanup(runner.Close)
	w := runner.World()
	if w.Bounds == nil || w.Bounds.String() != "W10N10–W0N0" || w.GetRoom("E5S5") != nil {
		t.Errorf("bounds %v, E5S5 generated %v; want W10N10–W0N0 without it", w.Bounds, w.GetRoom("E5S5") != nil)
	}
	if !warned(s.warnings, "room E5S5 is outside the 1x1 world (W10N10–W0N0)") {
		t.Errorf("warnings %q, want the launch room refused", s.warnings)
	}
}
