package engine

import (
	"os"
	"path/filepath"
	"testing"
)

// terminalRoom is W1N1 owned by Owner at the given RCL.
func terminalRoom(t *testing.T, level int) (*World, *Room, string) {
	t.Helper()
	w := NewWorld()
	ctrlAt := [2]int{40, 40}
	room, err := w.AddFixtureRoom("W1N1", FixtureRoom{Controller: &ctrlAt})
	if err != nil {
		t.Fatal(err)
	}
	owner := w.EnsureUser("Owner")
	ctrl := room.FindController()
	ctrl.User, ctrl.Level = owner, level
	return w, room, owner
}

// A terminal can be placed from RCL 6, one per room, as CONTROLLER_STRUCTURES has it.
func TestTerminalSiteNeedsRCL6(t *testing.T) {
	w, _, owner := terminalRoom(t, 5)
	if _, code := w.CreateConstructionSite(owner, "W1N1", 20, 20, StructureTerminal); code != ErrRCLNotEnough {
		t.Errorf("terminal site at RCL 5: %d, want ERR_RCL_NOT_ENOUGH", code)
	}
	w.GetRoom("W1N1").FindController().Level = 6
	if _, code := w.CreateConstructionSite(owner, "W1N1", 20, 20, StructureTerminal); code != OK {
		t.Errorf("terminal site at RCL 6: %d, want OK", code)
	}
	if _, code := w.CreateConstructionSite(owner, "W1N1", 22, 20, StructureTerminal); code != ErrRCLNotEnough {
		t.Errorf("second terminal site at RCL 6: %d, want ERR_RCL_NOT_ENOUGH", code)
	}
	site := &Entity{Type: TypeConstructionSite, User: owner, StructureType: StructureTerminal}
	if !site.IsObstacle(owner) {
		t.Error("its owner's terminal site does not block its creeps")
	}
	if ConstructionCost[StructureTerminal] != 100000 {
		t.Errorf("terminal cost %d, want 100000", ConstructionCost[StructureTerminal])
	}
}

// A built terminal has TERMINAL_HITS and holds TERMINAL_CAPACITY of any mix of resources
// while its owner holds the room at RCL 6+; below that it keeps what it has and takes nothing.
func TestTerminalStore(t *testing.T) {
	w, room, owner := terminalRoom(t, 6)
	term := newBuiltStructure(w, room, owner, StructureTerminal, 20, 20)
	room.Entities[term.ID] = term
	if term.Hits != 3000 || term.HitsMax != 3000 || term.StoreCapacity != 300000 {
		t.Fatalf("built terminal: hits %d/%d, capacity %d; want 3000/3000, 300000", term.Hits, term.HitsMax, term.StoreCapacity)
	}
	if cost := npcCostMatrix(room, "", NPCPathOpts{}).Get(20, 20); cost != 255 {
		t.Errorf("an NPC path costs the terminal's tile %d, want 255", cost)
	}
	term.AddStore(ResourceEnergy, 200000)
	term.AddStore(ResourceHydrogen, 90000)
	if got := term.FreeCapacity(ResourceUtrium); got != 10000 {
		t.Errorf("free for U with 290,000 of energy and H: %d, want 10000", got)
	}
	ctrl := room.FindController()
	ctrl.Level = 5
	w.Step()
	if term.StoreCapacity != 0 || term.Store[ResourceHydrogen] != 90000 {
		t.Errorf("at RCL 5: capacity %d, H %d; want 0, 90000 kept", term.StoreCapacity, term.Store[ResourceHydrogen])
	}
	ctrl.Level = 6
	w.Step()
	if term.StoreCapacity != TerminalCapacity {
		t.Errorf("back at RCL 6: capacity %d, want %d", term.StoreCapacity, TerminalCapacity)
	}
}

// A db.json terminal imports with its store and cooldownTime, and both survive a save and load.
func TestTerminalImportRoundTrip(t *testing.T) {
	terrain := make([]byte, RoomSize*RoomSize)
	for i := range terrain {
		terrain[i] = '0'
	}
	db := `{"collections": [
		{"name": "rooms.terrain", "data": [{"room": "W9N7", "terrain": "` + string(terrain) + `"}]},
		{"name": "rooms.objects", "data": [
			{"_id": "c1", "room": "W9N7", "type": "controller", "x": 30, "y": 30, "level": 6, "user": "u1"},
			{"_id": "t1", "room": "W9N7", "type": "terminal", "x": 20, "y": 20, "user": "u1",
			 "store": {"energy": 5000, "O": 700}, "cooldownTime": 1234}
		]}
	]}`
	path := filepath.Join(t.TempDir(), "db.json")
	if err := os.WriteFile(path, []byte(db), 0o644); err != nil {
		t.Fatal(err)
	}
	w := NewWorld()
	if err := w.ImportFullDBJSON(path); err != nil {
		t.Fatal(err)
	}
	check := func(stage string, w *World) {
		t.Helper()
		term := w.GetRoom("W9N7").Entities["t1"]
		if term == nil || term.Type != StructureTerminal {
			t.Fatalf("%s: no terminal t1", stage)
		}
		if term.HitsMax != TerminalHits || term.StoreCapacity != TerminalCapacity || term.Store[ResourceOxygen] != 700 ||
			term.Store[ResourceEnergy] != 5000 || term.CooldownTime != 1234 {
			t.Errorf("%s: hitsMax %d, capacity %d, store %v, cooldownTime %d", stage, term.HitsMax, term.StoreCapacity, term.Store, term.CooldownTime)
		}
		if !term.IsStructure() {
			t.Errorf("%s: terminal is not a structure", stage)
		}
	}
	check("imported", w)
	w2 := NewWorld()
	if err := w2.ImportState(w.ExportState()); err != nil {
		t.Fatal(err)
	}
	check("saved and loaded", w2)
}
