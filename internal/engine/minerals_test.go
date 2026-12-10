package engine

import (
	"encoding/json"
	"testing"
)

// mineralRoom is W1N1 at RCL 6 with two WORK creeps next to its mineral.
func mineralRoom(t *testing.T) (*World, *Room, string, *Entity, [2]*Entity) {
	t.Helper()
	w, room, user, _ := setupTestRoom(t)
	claimTestController(room, user, 6)
	var mineral *Entity
	for _, e := range room.Entities {
		if e.Type == TypeMineral {
			mineral = e
		}
	}
	var creeps [2]*Entity
	for i, dx := range []int{-1, 1} {
		c, err := w.PlaceCreep("Alice", room.Name, "M"+string(rune('a'+i)), mineral.X+dx, mineral.Y, []string{PartWork, PartWork, PartCarry, PartMove})
		if err != nil {
			t.Fatal(err)
		}
		creeps[i] = c
	}
	return w, room, user, mineral, creeps
}

func harvestCode(w *World, user string, c, mineral *Entity) int {
	return w.QueueCreepAction(user, HarvestRequest{ActorID: c.ID, TargetID: mineral.ID})
}

// game/creeps.js's extractor checks, and harvest.js's cooldown: both creeps harvest on one
// tick, then the extractor rests EXTRACTOR_COOLDOWN ticks.
func TestMineralHarvestNeedsExtractor(t *testing.T) {
	w, room, user, mineral, creeps := mineralRoom(t)
	a, b := creeps[0], creeps[1]
	if code := harvestCode(w, user, a, mineral); code != ErrNotFound {
		t.Fatalf("no extractor: %d, want ERR_NOT_FOUND", code)
	}
	ext := &Entity{ID: "ext1", Type: StructureExtractor, Room: room.Name, X: mineral.X, Y: mineral.Y, User: "someone", Hits: 500, HitsMax: 500}
	room.Entities[ext.ID] = ext
	if code := harvestCode(w, user, a, mineral); code != ErrNotOwner {
		t.Fatalf("someone else's extractor: %d, want ERR_NOT_OWNER", code)
	}
	ext.User = user
	claimTestController(room, user, 5)
	if code := harvestCode(w, user, a, mineral); code != ErrRCLNotEnough {
		t.Fatalf("extractor at RCL 5: %d, want ERR_RCL_NOT_ENOUGH", code)
	}
	claimTestController(room, user, 6)

	before := mineral.MineralAmount
	if harvestCode(w, user, a, mineral) != OK || harvestCode(w, user, b, mineral) != OK {
		t.Fatal("harvest refused")
	}
	w.Step()
	if got := before - mineral.MineralAmount; got != 2*2*HarvestMineralPower {
		t.Fatalf("harvested %d, want both creeps' 4", got)
	}
	if a.UsedCapacity(mineral.MineralType) != 2 || b.UsedCapacity(mineral.MineralType) != 2 {
		t.Fatal("creeps did not get the mineral")
	}
	for i := ExtractorCooldown; i >= 1; i-- {
		if ext.Cooldown != i {
			t.Fatalf("cooldown %d, want %d", ext.Cooldown, i)
		}
		if code := harvestCode(w, user, a, mineral); code != ErrTired {
			t.Fatalf("cooling down: %d, want ERR_TIRED", code)
		}
		w.Step()
	}
	if code := harvestCode(w, user, a, mineral); code != OK {
		t.Fatalf("after the cooldown: %d", code)
	}
}

// minerals/tick.js: an empty mineral refills after MINERAL_REGEN_TIME to its density's
// amount; a low or ultra density always changes, and the state survives a snapshot.
func TestMineralRegeneration(t *testing.T) {
	w, _, _, mineral, _ := mineralRoom(t)
	mineral.MineralAmount = 0
	mineral.Density = DensityLow
	w.Step()
	start := w.GameTime - 1
	if mineral.NextRegenerationTime != start+MineralRegenTime {
		t.Fatalf("next regeneration %d, want %d", mineral.NextRegenerationTime, start+MineralRegenTime)
	}

	var st WorldState
	raw, err := json.Marshal(w.ExportState())
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatal(err)
	}
	restored := NewWorld()
	if err := restored.ImportState(st); err != nil {
		t.Fatal(err)
	}
	got := restored.Rooms["W1N1"].Entities[mineral.ID]
	if got.NextRegenerationTime != mineral.NextRegenerationTime || got.Density != DensityLow {
		t.Fatalf("after a snapshot: next %d density %d", got.NextRegenerationTime, got.Density)
	}

	// The reference refills when gameTime >= nextRegenerationTime-1; Step processes
	// GameTime-1, so not on the Step before.
	w.GameTime = mineral.NextRegenerationTime - 2
	w.Step()
	if mineral.MineralAmount != 0 {
		t.Fatal("regenerated a tick early")
	}
	w.Step()
	if mineral.MineralAmount != MineralDensity[DensityLow] || mineral.NextRegenerationTime != 0 {
		t.Fatalf("regenerated to %d (next %d), want %d", mineral.MineralAmount, mineral.NextRegenerationTime, MineralDensity[DensityLow])
	}
	if mineral.Density == DensityLow {
		t.Fatal("a low density mineral keeps its density")
	}
}

func TestPickDensity(t *testing.T) {
	for _, c := range []struct {
		r    float64
		want int
	}{{0, DensityLow}, {0.1, DensityLow}, {0.3, DensityModerate}, {0.9, DensityHigh}, {0.95, DensityUltra}} {
		if got := pickDensity(c.r); got != c.want {
			t.Errorf("pickDensity(%v) = %d, want %d", c.r, got, c.want)
		}
	}
}

// Taking the last of a mineral records an extract event on it; harvesting short of that does not.
func TestMineralExtractEvent(t *testing.T) {
	w, room, user, mineral, creeps := mineralRoom(t)
	room.Entities["ext1"] = &Entity{ID: "ext1", Type: StructureExtractor, Room: room.Name, X: mineral.X, Y: mineral.Y, User: user, Hits: 500, HitsMax: 500}
	mineral.MineralAmount = 3
	extracts := func() []WorldEvent {
		var out []WorldEvent
		for _, ev := range w.RecentEvents(0) {
			if ev.Kind == "extract" {
				out = append(out, ev)
			}
		}
		return out
	}
	harvestCode(w, user, creeps[0], mineral)
	w.Step()
	if len(extracts()) != 0 {
		t.Fatal("an extract event with mineral left")
	}
	w.Rooms[room.Name].Entities["ext1"].Cooldown = 0
	harvestCode(w, user, creeps[1], mineral)
	w.Step()
	ev := extracts()
	if mineral.MineralAmount != 0 || len(ev) != 1 || ev[0].SubjectName != mineral.Name || ev[0].Room != room.Name {
		t.Fatalf("amount %d, events %+v", mineral.MineralAmount, ev)
	}
}
