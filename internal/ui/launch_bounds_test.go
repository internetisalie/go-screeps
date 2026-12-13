package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A new world is the whole sector holding the launch room, and a rival or -bot room outside it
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
