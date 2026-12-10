package engine

import "testing"

// openTiles are n plain or swamp tiles of room with nothing on them, away
// from the edges.
func openTiles(t *testing.T, room *Room, n int) [][2]int {
	t.Helper()
	used := map[[2]int]bool{}
	for _, e := range room.Entities {
		used[[2]int{e.X, e.Y}] = true
	}
	var out [][2]int
	for y := 5; y < RoomSize-5 && len(out) < n; y++ {
		for x := 5; x < RoomSize-5 && len(out) < n; x++ {
			if room.TerrainAt(x, y) != TerrainMaskWall && !used[[2]int{x, y}] {
				out = append(out, [2]int{x, y})
			}
		}
	}
	if len(out) < n {
		t.Fatalf("only %d open tiles", len(out))
	}
	return out
}

// A site follows the game's rules, which the code reports beforehand: a
// tower needs RCL 3, and raising the RCL in the sandbox allows it.
func TestSandboxSite(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	at := openTiles(t, room, 1)[0]
	if code := w.SandboxSiteCode(user, room.Name, at[0], at[1], StructureTower); code != ErrRCLNotEnough {
		t.Fatalf("tower at RCL 1: code %d", code)
	}
	if code := w.SandboxSite(user, room.Name, at[0], at[1], StructureTower); code != ErrRCLNotEnough {
		t.Fatalf("placed a tower at RCL 1: code %d", code)
	}
	if err := w.SandboxRCL(room.Name, 3); err != nil {
		t.Fatal(err)
	}
	if code := w.SandboxSite(user, room.Name, at[0], at[1], StructureTower); code != OK {
		t.Fatalf("tower at RCL 3: code %d", code)
	}
	var site bool
	for _, e := range room.Entities {
		site = site || (e.Type == TypeConstructionSite && e.StructureType == StructureTower && e.X == at[0] && e.Y == at[1])
	}
	if !site {
		t.Error("no tower site")
	}
}

// A built container or storage comes full of energy, and a terminal with SandboxTerminalEnergy;
// a tile with one already, or a wall, refuses another; an energy pile lands on the ground; the
// sandbox builds no other structure.
func TestSandboxStructure(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	tiles := openTiles(t, room, 4)
	if err := w.SandboxStructure(user, room.Name, tiles[3][0], tiles[3][1], StructureTerminal); err != nil {
		t.Fatal(err)
	}
	if err := w.SandboxStructure(user, room.Name, tiles[2][0], tiles[2][1], StructureTower); err == nil {
		t.Error("the sandbox built a tower")
	}
	if err := w.SandboxStructure(user, room.Name, tiles[0][0], tiles[0][1], StructureContainer); err != nil {
		t.Fatal(err)
	}
	if err := w.SandboxStructure(user, room.Name, tiles[1][0], tiles[1][1], StructureStorage); err != nil {
		t.Fatal(err)
	}
	full := map[string]int{}
	for _, e := range room.Entities {
		full[e.Type] = e.UsedCapacity(ResourceEnergy)
	}
	want := map[string]int{StructureContainer: ContainerCapacity, StructureStorage: StorageCapacity, StructureTerminal: SandboxTerminalEnergy}
	for st, n := range want {
		if full[st] != n {
			t.Errorf("%s holds %d energy, want %d", st, full[st], n)
		}
	}
	if err := w.SandboxStructure(user, room.Name, tiles[0][0], tiles[0][1], StructureStorage); err == nil {
		t.Error("a storage went on the container")
	}
	if err := w.SandboxStructure(user, room.Name, 0, 0, StructureContainer); err == nil {
		t.Error("a container went on a wall")
	}
	if err := w.SandboxEnergyPile(room.Name, tiles[2][0], tiles[2][1], 1000); err != nil || groundEnergyAt(room, tiles[2][0], tiles[2][1]) != 1000 {
		t.Errorf("pile: %d energy, %v", groundEnergyAt(room, tiles[2][0], tiles[2][1]), err)
	}
}

// Setting the RCL starts the level afresh and records it; GCL up reaches the
// next level's start.
func TestSandboxRCLAndGCL(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	if err := w.SandboxRCL(room.Name, 8); err != nil {
		t.Fatal(err)
	}
	ctrl := room.FindController()
	if ctrl.Level != 8 || ctrl.Progress != 0 || ctrl.DowngradeTime != w.GameTime+int64(ControllerDowngrade[8]) {
		t.Errorf("controller %+v", ctrl)
	}
	if ev := w.RecentEvents(1); len(ev) != 1 || ev[0].Kind != "rcl" {
		t.Errorf("events %+v", ev)
	}
	if err := w.SandboxRCL(room.Name, 9); err == nil {
		t.Error("set RCL 9")
	}
	w.RLock()
	before, _, _ := w.UserGCLInfoLocked(user)
	w.RUnlock()
	w.SandboxGCLUp(user)
	w.RLock()
	after, progress, _ := w.UserGCLInfoLocked(user)
	w.RUnlock()
	if after != before+1 || progress != 0 {
		t.Errorf("GCL %d → %d, progress %d", before, after, progress)
	}
}
