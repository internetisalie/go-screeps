package ui

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go-screeps/bots"
	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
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
		a, b := buildMatch(p, "W9N7", 7, true, presets.WorldShape{}), buildMatch(p, "W9N7", 7, true, presets.WorldShape{})
		if !slices.Equal(a.bots, b.bots) || len(a.world.Rooms) != 121 {
			t.Errorf("%s: bots %v and %v, %d rooms", p.title, a.bots, b.bots, len(a.world.Rooms))
		}
		ta, tb := terrains(a.world), terrains(b.world)
		for room, terr := range ta {
			if tb[room] != terr {
				t.Errorf("%s: %s differs with the same seed", p.title, room)
			}
		}
		other := terrains(buildMatch(p, "W9N7", 8, true, presets.WorldShape{}).world)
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
		duel := buildMatch(mustPreset(t, "duel"), "W9N7", seed, true, presets.WorldShape{})
		if len(duel.bots) != 2 || duel.bots[0].room != "W9N7" || duel.bots[1].script != "raider" || cheb(duel.bots[1].room, "W9N7") != 1 || !duel.world.Invaders || !duel.world.Strongholds {
			t.Errorf("seed %d duel: %v, invaders %v, strongholds %v", seed, duel.bots, duel.world.Invaders, duel.world.Strongholds)
		}
		solo := buildMatch(mustPreset(t, "solo"), "W9N7", seed, true, presets.WorldShape{})
		if len(solo.bots) != 1 || solo.bots[0].room != "W9N7" || solo.world.Invaders || solo.world.Strongholds {
			t.Errorf("seed %d solo: %v, invaders %v, strongholds %v", seed, solo.bots, solo.world.Invaders, solo.world.Strongholds)
		}
		ffa := buildMatch(mustPreset(t, "ffa"), "W9N7", seed, true, presets.WorldShape{})
		checkFFA(t, fmt.Sprintf("seed %d FFA", seed), ffa)
		for _, m := range []builtMatch{duel, solo, ffa} {
			ownAll(t, fmt.Sprintf("seed %d", seed), m)
		}
	}
	if buildMatch(mustPreset(t, "duel"), "W9N7", 1, false, presets.WorldShape{}).world.Strongholds {
		t.Error("a launch without strongholds got them")
	}
}

// checkFFA checks m has four bots in four rooms around its home.
func checkFFA(t *testing.T, what string, m builtMatch) {
	t.Helper()
	rooms := map[string]bool{}
	for _, b := range m.bots {
		rooms[b.room] = true
		if c := cheb(b.room, ffaMiddle(m.home)); c < 1 || c > 2 {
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
	ffa := buildMatch(mustPreset(t, "ffa"), "W5N7", 1, true, presets.WorldShape{})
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
	m := buildMatch(mustPreset(t, "ffa"), "W9N7", 3, true, presets.WorldShape{})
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

// The Industry preset starts two hiveminds at RCL 7 with stocked storages, and no invaders or
// strongholds.
func TestMatchIndustry(t *testing.T) {
	p := mustPreset(t, "industry")
	if p.title != "Industry" {
		t.Fatalf("preset industry is %q", p.title)
	}
	m := buildMatch(p, "W9N7", 5, true, presets.WorldShape{})
	if r := m.world.GetRoom("W9N7"); r.FindController().Level == presets.Industry.RCL {
		t.Fatal("the dialog's build developed the colonies; Start should")
	}
	m.developColonies()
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
		if r.FindController().Level != presets.Industry.RCL || !stocked {
			t.Errorf("%s: RCL %d, storage stocked %v", b.room, r.FindController().Level, stocked)
		}
	}
}

// A match starts its bots on any composition, and a save brings a mix back by its modules.
func TestOpenMatchRunsCompositionsAndSavesThem(t *testing.T) {
	var s viewerSession
	m := buildMatch(mustPreset(t, "duel"), "W9N7", 3, true, presets.WorldShape{})
	m.bots[0].script = "defense+economy+scouting"
	runner := s.openMatch(localLaunch{}, m)
	t.Cleanup(runner.Close)
	if len(s.warnings) > 0 {
		t.Fatalf("warnings: %v", s.warnings)
	}
	runner.StepTick()
	path := filepath.Join(t.TempDir(), "save.json")
	if err := runner.SaveState(path); err != nil {
		t.Fatal(err)
	}
	sf, err := lua.LoadSaveFile(path)
	if err != nil {
		t.Fatal(err)
	}
	next, err := runner.PrepareRestore(sf, "W9N7")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(next.Close)
	got := map[string]string{}
	for _, vm := range next.Bots() {
		got[vm.Username] = vm.Script().Embedded
	}
	want := map[string]string{"Hivemind": "defense+economy+scouting", "Raider": "raider"}
	if !maps.Equal(got, want) {
		t.Fatalf("restored %v, want %v", got, want)
	}
}

// Current bots places the bots playing now in their rooms, on their scripts, in a world from
// another seed, leaving out a bot whose room has no controller there.
func TestCurrentBotsStartAgain(t *testing.T) {
	var s viewerSession
	m := buildMatch(mustPreset(t, "ffa"), "W9N7", 3, true, presets.WorldShape{})
	m.bots[1].script = "economy+raid+scouting"
	runner := s.openMatch(localLaunch{}, m)
	t.Cleanup(runner.Close)
	current := currentBots(runner)
	if len(current) != len(m.bots) {
		t.Fatalf("current bots %v, want %v", current, m.bots)
	}
	for i, b := range current {
		if b != m.bots[i] {
			t.Errorf("current bot %d is %+v, want %+v", i, b, m.bots[i])
		}
	}
	next := buildMatch(matchPreset{place: placeCurrent(current)}, "W9N7", 4, true, presets.WorldShape{})
	if !slices.Equal(next.bots, current) {
		t.Errorf("seed 4 places %v, want %v", next.bots, current)
	}
	gone := append(slices.Clone(current), matchBot{name: "Far", script: "starter", room: "W30N30"})
	if again := buildMatch(matchPreset{place: placeCurrent(gone)}, "W9N7", 4, true, presets.WorldShape{}); len(again.bots) != len(current) {
		t.Errorf("a bot outside the world was placed: %v", again.bots)
	}
}

// Picking a stock composition fills in its modules; a module changed makes a mix, named by its
// modules in ModuleOrder; the required module is in every pick.
func TestCompositionPicks(t *testing.T) {
	c, ok := compositionOf("raider")
	if !ok || c.spec() != "raider" || c.pickValue() != "raider" {
		t.Fatalf("raider: %+v %v", c, ok)
	}
	mix := c.withModule("raid", false).withModule("remotes", true)
	if mix.spec() != "defense+economy+scouting+remotes" || mix.pickValue() != mixPick {
		t.Fatalf("mix %q (%s)", mix.spec(), mix.pickValue())
	}
	if c.spec() != "raider" {
		t.Fatal("withModule changed the composition it was called on")
	}
	if got := mix.withPick("starter").spec(); got != "starter" {
		t.Fatalf("picking Starter: %q", got)
	}
	if got := c.withPick(mixPick).spec(); got != "defense+economy+raid+scouting" {
		t.Fatalf("picking Mix from Raider: %q", got)
	}
	for _, spec := range []string{"starter", "raider", "economy", "economy+raid+assault"} {
		c, ok := compositionOf(spec)
		if !ok || !c.modules[requiredModule] {
			t.Errorf("%s: %+v %v, want %s in it", spec, c, ok, requiredModule)
		}
		if _, err := bots.Script(c.spec()).Open(c.spec() + "/main.lua"); err != nil {
			t.Errorf("%s: no script set %q: %v", spec, c.spec(), err)
		}
	}
	if _, ok := compositionOf("nosuch"); ok {
		t.Error("nosuch is a composition")
	}
	if labels := []string{scriptLabel(matchBot{script: "starter"}), scriptLabel(matchBot{script: "economy+raid"}), scriptLabel(matchBot{dir: "/x/mybot"})}; !slices.Equal(labels, []string{"Starter", "Mix: economy + raid", "Folder mybot"}) {
		t.Errorf("labels %v", labels)
	}
}

// The dialog's map is the world Start runs: a bigger shape builds every room of it, grown
// north-west from W0N0, and the preset's bots stay in the launch room's sector.
func TestBuildMatchWorldShape(t *testing.T) {
	shape := presets.WorldShape{Size: presets.WorldSize{Across: 3, Down: 3}}
	m := buildMatch(mustPreset(t, "ffa"), "W9N7", 3, true, shape)
	if n := len(m.world.RoomNames()); n != 961 || m.world.Bounds.String() != "W30N30–W0N0" {
		t.Fatalf("a 3x3 match has %d rooms in %s, want 961 in W30N30–W0N0", n, m.world.Bounds)
	}
	sector, _ := presets.SectorBounds("W9N7")
	for _, b := range m.bots {
		if wx, wy, _ := engine.ParseRoomCoords(b.room); !sector.Contains(wx, wy) {
			t.Errorf("%s plays in %s, outside the launch room's sector", b.name, b.room)
		}
	}
	if len(m.bots) != 4 {
		t.Errorf("%d bots, want 4", len(m.bots))
	}
}

// mustPreset is the preset named key.
func mustPreset(t *testing.T, key string) matchPreset {
	t.Helper()
	p, ok := presetNamed(key)
	if !ok {
		t.Fatalf("no preset %q", key)
	}
	return p
}
