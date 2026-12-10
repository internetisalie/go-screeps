package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go-screeps/internal/engine"
	"go-screeps/internal/presets"
)

// terrains are a world's rooms' terrain, by room.
func terrains(w *engine.World) map[string]string {
	out := map[string]string{}
	for name, r := range w.Rooms {
		out[name] = string(r.Terrain[:])
	}
	return out
}

// A preset and a seed always make the same world, bots in the same rooms; a
// different seed makes another.
func TestMatchSameSeedSameWorld(t *testing.T) {
	for _, p := range matchPresets {
		a, b := buildMatch(p, "W9N7", 7, true), buildMatch(p, "W9N7", 7, true)
		if !slices.Equal(a.bots, b.bots) || len(a.world.Rooms) != 25 {
			t.Errorf("%s: bots %v and %v, %d rooms", p.title, a.bots, b.bots, len(a.world.Rooms))
		}
		ta, tb := terrains(a.world), terrains(b.world)
		for room, terr := range ta {
			if tb[room] != terr {
				t.Errorf("%s: %s differs with the same seed", p.title, room)
			}
		}
		other := terrains(buildMatch(p, "W9N7", 8, true).world)
		if other["W9N7"] == ta["W9N7"] {
			t.Errorf("%s: seed 8 made seed 7's home room", p.title)
		}
	}
}

// owns is whether name holds room's controller and a spawn there.
func owns(w *engine.World, name, room string) bool {
	r := w.GetRoom(room)
	id := w.UserByName[name]
	if r == nil || id == "" {
		return false
	}
	ctrl, spawn := r.FindController(), false
	for _, e := range r.Entities {
		spawn = spawn || (e.Type == engine.StructureSpawn && e.User == id)
	}
	return ctrl != nil && ctrl.User == id && spawn
}

// cheb is how many rooms apart a and b are, diagonals counting one.
func cheb(a, b string) int {
	ax, ay, _ := engine.ParseRoomCoords(a)
	bx, by, _ := engine.ParseRoomCoords(b)
	return max(abs(ax-bx), abs(ay-by))
}

// ownAll checks every bot of m owns its room.
func ownAll(t *testing.T, what string, m builtMatch) {
	t.Helper()
	for _, b := range m.bots {
		if !owns(m.world, b.name, b.room) {
			t.Errorf("%s: %s does not own %s", what, b.name, b.room)
		}
	}
}

// Each preset puts its bots where it says, each owning its room, with
// invaders and strongholds as it says.
func TestMatchPresetPlacement(t *testing.T) {
	for seed := int64(1); seed <= 20; seed++ {
		duel := buildMatch(matchPresets[0], "W9N7", seed, true)
		if len(duel.bots) != 2 || duel.bots[0].room != "W9N7" || duel.bots[1].script != "raider" || cheb(duel.bots[1].room, "W9N7") != 1 || !duel.world.Invaders || !duel.world.Strongholds {
			t.Errorf("seed %d duel: %v, invaders %v, strongholds %v", seed, duel.bots, duel.world.Invaders, duel.world.Strongholds)
		}
		solo := buildMatch(matchPresets[1], "W9N7", seed, true)
		if len(solo.bots) != 1 || solo.bots[0].room != "W9N7" || solo.world.Invaders || solo.world.Strongholds {
			t.Errorf("seed %d solo: %v, invaders %v, strongholds %v", seed, solo.bots, solo.world.Invaders, solo.world.Strongholds)
		}
		ffa := buildMatch(matchPresets[2], "W9N7", seed, true)
		checkFFA(t, fmt.Sprintf("seed %d FFA", seed), ffa)
		for _, m := range []builtMatch{duel, solo, ffa} {
			ownAll(t, fmt.Sprintf("seed %d", seed), m)
		}
	}
	if buildMatch(matchPresets[0], "W9N7", 1, false).world.Strongholds {
		t.Error("a launch without strongholds got them")
	}
}

// checkFFA checks m has four bots in four rooms around its home.
func checkFFA(t *testing.T, what string, m builtMatch) {
	t.Helper()
	rooms := map[string]bool{}
	for _, b := range m.bots {
		rooms[b.room] = true
		if c := cheb(b.room, m.home); c < 1 || c > 2 {
			t.Errorf("%s: %s in %s", what, b.name, b.room)
		}
	}
	if len(m.bots) != 4 || len(rooms) != 4 {
		t.Errorf("%s: %v", what, m.bots)
	}
}

// W5N7's diagonal rooms to the north are source keeper rooms, with no
// controller: those corners of a 4-Way FFA take the next room out.
func TestMatchFFABesideKeeperRooms(t *testing.T) {
	ffa := buildMatch(matchPresets[2], "W5N7", 1, true)
	checkFFA(t, "FFA beside keeper rooms", ffa)
	ownAll(t, "FFA beside keeper rooms", ffa)
}

// Starting a match runs the very world it built, with its bots on their
// scripts, and drops the old autosave.
func TestOpenMatchRunsBuiltWorld(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "world.json")
	if err := os.WriteFile(statePath, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	var s viewerSession
	m := buildMatch(matchPresets[2], "W9N7", 3, true)
	runner := s.openMatch(localLaunch{statePath: statePath}, m)
	t.Cleanup(runner.Close)
	if runner.World() != m.world {
		t.Error("the runner runs another world")
	}
	var got []matchBot
	runner.RefreshSummaries()
	for _, b := range runner.BotSummaries() {
		got = append(got, matchBot{name: b.Username, room: b.HomeRoom})
	}
	var want []matchBot
	for _, b := range m.bots {
		want = append(want, matchBot{name: b.name, room: b.room})
	}
	if !slices.Equal(got, want) {
		t.Errorf("bots %v, want %v", got, want)
	}
	if len(s.warnings) > 0 {
		t.Errorf("warnings: %v", s.warnings)
	}
	if _, err := os.Stat(statePath); !os.IsNotExist(err) {
		t.Errorf("the old autosave is still there: %v", err)
	}
}

// The Industry preset starts two hiveminds at RCL 6 with stocked storages, and no invaders or
// strongholds.
func TestMatchIndustry(t *testing.T) {
	p := matchPresets[3]
	if p.title != "Industry" {
		t.Fatalf("preset 3 is %q", p.title)
	}
	m := buildMatch(p, "W9N7", 5, true)
	ownAll(t, "industry", m)
	if len(m.bots) != 2 || m.bots[0].room != "W9N7" || m.bots[1].script != "starter" || m.world.Invaders || m.world.Strongholds {
		t.Fatalf("industry: %v, invaders %v, strongholds %v", m.bots, m.world.Invaders, m.world.Strongholds)
	}
	for _, b := range m.bots {
		r := m.world.GetRoom(b.room)
		stocked := false
		for _, e := range r.Entities {
			stocked = stocked || e.Type == engine.StructureStorage && e.Store[engine.ResourceEnergy] >= presets.Industry.StorageEnergy
		}
		if r.FindController().Level != 6 || !stocked {
			t.Errorf("%s: RCL %d, storage stocked %v", b.room, r.FindController().Level, stocked)
		}
	}
}
