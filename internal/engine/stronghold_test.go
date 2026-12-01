package engine

import (
	"strings"
	"testing"
)

// openRoom adds a room that is wall but for the rectangle x0..x1, y0..y1, so a template whose
// footprint is that rectangle has exactly one spot.
func openRoom(t *testing.T, w *World, name string, x0, y0, x1, y1 int, ctrl *[2]int) *Room {
	t.Helper()
	rows := make([]string, RoomSize)
	for y := range RoomSize {
		var b strings.Builder
		for x := range RoomSize {
			if x >= x0 && x <= x1 && y >= y0 && y <= y1 {
				b.WriteByte('.')
			} else {
				b.WriteByte('#')
			}
		}
		rows[y] = b.String()
	}
	room, err := w.AddFixtureRoom(name, FixtureRoom{Rows: rows, Controller: ctrl})
	if err != nil {
		t.Fatal(err)
	}
	return room
}

func ofType(room *Room, typ string) []*Entity {
	var out []*Entity
	for _, id := range sortedEntityIDs(room) {
		if e := room.Entities[id]; e.Type == typ {
			out = append(out, e)
		}
	}
	return out
}

func coreOf(t *testing.T, room *Room) *Entity {
	t.Helper()
	cores := ofType(room, StructureInvaderCore)
	if len(cores) != 1 {
		t.Fatalf("%d cores in %s", len(cores), room.Name)
	}
	return cores[0]
}

// spawnStrongholdTest places bunker at (20, 20) of a keeper room and returns the room and core.
func spawnStrongholdTest(t *testing.T, w *World, bunker string, delay int64) (*Room, *Entity) {
	t.Helper()
	box := map[string][4]int{
		"bunker1": {20, 20, 21, 21},
		"bunker2": {19, 19, 21, 21},
		"bunker3": {18, 19, 21, 22},
		"bunker4": {18, 18, 22, 22},
		"bunker5": {17, 17, 23, 23},
	}[bunker]
	room := openRoom(t, w, "W4N4", box[0], box[1], box[2], box[3], nil)
	if err := w.SpawnStronghold("W4N4", bunker, delay); err != nil {
		t.Fatal(err)
	}
	return room, coreOf(t, room)
}

// placeIn puts one of Alice's creeps in W4N4.
func placeIn(t *testing.T, w *World, name string, x, y int, body ...string) *Entity {
	t.Helper()
	c, err := w.PlaceCreep("Alice", "W4N4", name, x, y, body)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func stepUntil(w *World, tick int64) {
	for w.GameTime < tick {
		w.Step()
	}
}

func assertSpawnedRamparts(t *testing.T, room *Room, strongholdID string, deploy int64) {
	t.Helper()
	ramps := ofType(room, StructureRampart)
	if len(ramps) != 9 {
		t.Fatalf("%d ramparts, want 9", len(ramps))
	}
	for _, r := range ramps {
		if !r.IsPublic || r.Hits != 1 || r.HitsMax != 1 || r.User != InvaderUserID || r.StrongholdID != strongholdID || r.NextDecayTime != deploy {
			t.Errorf("rampart %+v", r)
		}
	}
	if n := len(ofType(room, StructureTower)) + len(ofType(room, StructureContainer)) + len(ofType(room, StructureRoad)); n != 0 {
		t.Errorf("%d structures before deploying", n)
	}
}

// spawnStronghold places the core, invulnerable until it deploys, and public 1-hit ramparts
// on the template's rampart tiles; nothing else.
func TestSpawnStronghold(t *testing.T) {
	w := NewWorld()
	t0 := w.GameTime
	room, core := spawnStrongholdTest(t, w, "bunker2", StrongholdDeployTime)
	deploy := t0 + StrongholdDeployTime
	if core.X != 20 || core.Y != 20 || core.User != InvaderUserID || core.Level != 2 || core.Hits != InvaderCoreHits {
		t.Fatalf("core %+v", core)
	}
	c := core.Core
	if c.TemplateName != "bunker2" || c.Behavior != "bunker2" || c.DeployTime != deploy || c.NextExpandTime != deploy+InvaderCoreExpandTime[2] {
		t.Errorf("core info %+v", c)
	}
	if core.StrongholdID != "W4N4_1" {
		t.Errorf("strongholdId %q", core.StrongholdID)
	}
	if !strings.Contains("silicon metal biomass mist", c.DepositType) || c.DepositType == "" {
		t.Errorf("deposit %q", c.DepositType)
	}
	if core.EffectEnd(EffectInvulnerability) != deploy {
		t.Errorf("invulnerable until %d, want %d", core.EffectEnd(EffectInvulnerability), deploy)
	}
	assertSpawnedRamparts(t, room, core.StrongholdID, deploy)
}

// A template does not go where a wall or an obstacle is in the way; with no spot, nothing is
// placed.
func TestSpawnStrongholdSpots(t *testing.T) {
	w := NewWorld()
	room := openRoom(t, w, "W4N4", 20, 20, 21, 21, nil)
	room.Entities["src"] = &Entity{ID: "src", Type: TypeSource, Room: room.Name, X: 21, Y: 21}
	if err := w.SpawnStronghold("W4N4", "bunker1", 10); err == nil {
		t.Fatal("placed over a source")
	}
	if len(room.Entities) != 1 {
		t.Errorf("%d objects", len(room.Entities))
	}
	delete(room.Entities, "src")
	room.Entities["road"] = &Entity{ID: "road", Type: StructureRoad, Room: room.Name, X: 21, Y: 21, Hits: 1, HitsMax: 1}
	if err := w.SpawnStronghold("W4N4", "bunker1", 10); err != nil {
		t.Fatalf("a road is not an obstacle: %v", err)
	}
	if err := w.SpawnStronghold("W4N4", "nope", 10); err == nil {
		t.Error("unknown template accepted")
	}
}

// A neutral controller is taken over; an owned or reserved one keeps the stronghold out.
func TestSpawnStrongholdController(t *testing.T) {
	w := NewWorld()
	room := openRoom(t, w, "W4N4", 20, 20, 25, 25, &[2]int{25, 25})
	ctrl := room.FindController()
	ctrl.ReservationUser = "u1"
	if err := w.SpawnStronghold("W4N4", "bunker1", 100); err == nil {
		t.Fatal("placed in a reserved room")
	}
	ctrl.ReservationUser = ""
	if err := w.SpawnStronghold("W4N4", "bunker1", 100); err != nil {
		t.Fatal(err)
	}
	if ctrl.User != InvaderUserID || ctrl.Level != 8 || ctrl.DowngradeTime != w.GameTime+100 || ctrl.EffectEnd(EffectInvulnerability) != w.GameTime+100 {
		t.Errorf("controller %+v", ctrl)
	}
	if err := w.SpawnStronghold("W4N4", "bunker1", 100); err == nil {
		t.Error("placed in an owned room")
	}
}

// genStrongholds puts one stronghold in a keeper room of each sector that has neither a core
// nor a core's ruin, every StrongholdGenInterval ticks, when the world has them on.
func TestGenStrongholds(t *testing.T) {
	w := NewWorld()
	for _, name := range []string{"W4N4", "W5N5", "W5N4", "W14N15", "W15N15", "W7N7", "E4N4"} {
		openRoom(t, w, name, 10, 10, 30, 30, nil)
	}
	count := func() map[string]int {
		n := map[string]int{}
		for name, room := range w.Rooms {
			n[name] = len(ofType(room, StructureInvaderCore))
		}
		return n
	}
	stepUntil(w, StrongholdGenInterval)
	for name, n := range count() {
		if n != 0 {
			t.Fatalf("%s has a core with strongholds off", name)
		}
	}
	w.SetStrongholds(true)
	w.Rooms["E4N4"].Entities["ruin"] = &Entity{ID: "ruin", Type: TypeRuin, Room: "E4N4", X: 5, Y: 5, Ruin: &RuinInfo{Type: StructureInvaderCore}, DecayTime: 1 << 40}
	stepUntil(w, 2*StrongholdGenInterval-1)
	if c := count(); c["W4N4"]+c["W5N4"] != 0 {
		t.Fatalf("cores between intervals: %v", c)
	}
	w.Step()
	c := count()
	if c["W4N4"]+c["W5N4"] != 1 || c["W14N15"] != 1 || c["W5N5"]+c["W15N15"]+c["W7N7"]+c["E4N4"] != 0 {
		t.Fatalf("cores %v", c)
	}
	stepUntil(w, 3*StrongholdGenInterval)
	if c2 := count(); c2["W4N4"]+c2["W5N4"] != 1 || c2["W14N15"] != 1 {
		t.Fatalf("a sector with a core got another: %v", c2)
	}
}

// A sector whose keeper rooms are all claimed, reserved or visited by a CLAIM creep gets none.
func TestGenStrongholdsSkipsClaimedRooms(t *testing.T) {
	w := NewWorld()
	w.SetStrongholds(true)
	a := openRoom(t, w, "W4N4", 10, 10, 30, 30, &[2]int{30, 30})
	b := openRoom(t, w, "W6N6", 10, 10, 30, 30, &[2]int{30, 30})
	openRoom(t, w, "W6N4", 10, 10, 30, 30, &[2]int{30, 30})
	a.FindController().User = "u1"
	b.FindController().ReservationUser = "u1"
	w.Rooms["W6N4"].Entities["c"] = &Entity{ID: "c", Type: TypeCreep, Room: "W6N4", X: 12, Y: 12, User: "u1", Body: []BodyPart{{Type: PartClaim, Hits: 0}}}
	w.Lock()
	w.GameTime = StrongholdGenInterval
	w.genStrongholdsLocked()
	w.Unlock()
	for _, room := range w.Rooms {
		if len(ofType(room, StructureInvaderCore)) != 0 {
			t.Fatalf("stronghold in %s", room.Name)
		}
	}
}

func assertDeployClearedObstacles(t *testing.T, room *Room, victimID string) {
	t.Helper()
	if room.Entities["site"] != nil || room.Entities["wall"] != nil || room.Entities[victimID] != nil {
		t.Errorf("an object on the stronghold's tiles stayed: %v %v %v", room.Entities["site"], room.Entities["wall"], room.Entities[victimID])
	}
	if len(ofType(room, TypeTombstone)) != 1 || len(ruinsIn(room)) != 1 {
		for _, r := range ruinsIn(room) {
			t.Logf("ruin %+v %+v", r, r.Ruin)
		}
		t.Errorf("%d tombstones, %d ruins", len(ofType(room, TypeTombstone)), len(ruinsIn(room)))
	}
	energy := 0
	for _, r := range ofType(room, TypeResource) {
		if r.X == 19 && r.Y == 21 {
			energy += r.Amount
		}
	}
	if energy != 5-1 { // floor(11/2), less the tick's decay (the drop joins roomObjects)
		t.Errorf("site left %d energy, want 4", energy)
	}
	if room.Entities["drop"] == nil {
		t.Error("a dropped resource was removed")
	}
}

func assertContainerLoot(t *testing.T, c *Entity, end int64) {
	t.Helper()
	if c.User != "" || c.StoreCapacity != 0 || c.UsedCapacity("") == 0 || c.NextDecayTime != end {
		t.Errorf("container %+v", c)
	}
	density := 0
	for res, n := range c.Store {
		d := 0
		for _, r := range containerRewards {
			if r.resource == res {
				d = r.density
			}
		}
		if d == 0 {
			t.Errorf("container holds %s", res)
		}
		density += n * d
	}
	if len(c.Store) > 3 || density < 4000/2 || density > 4000*2 {
		t.Errorf("container loot %v (density %d)", c.Store, density)
	}
}

func assertDeployedCounts(t *testing.T, room *Room, strongholdID string, end int64) {
	t.Helper()
	want := map[string]int{StructureRampart: 9, StructureTower: 2, StructureRoad: 6, StructureContainer: 2}
	for typ, n := range want {
		got := ofType(room, typ)
		if len(got) != n {
			t.Errorf("%d %s, want %d", len(got), typ, n)
		}
		for _, e := range got {
			if e.StrongholdID != strongholdID || e.DecayTime != end || e.EffectEnd(EffectCollapseTimer) != end {
				t.Errorf("%s %+v", typ, e)
			}
		}
	}
}

func assertDeployedStructures(t *testing.T, room *Room, strongholdID string, end int64) {
	t.Helper()
	assertDeployedCounts(t, room, strongholdID, end)
	for _, r := range ofType(room, StructureRampart) {
		if r.IsPublic || r.Hits != StrongholdRampartHits[2] || r.HitsMax != RampartHitsMax[8] || r.User != InvaderUserID || r.NextDecayTime != end {
			t.Errorf("rampart %+v", r)
		}
	}
	for _, tw := range ofType(room, StructureTower) {
		if tw.User != InvaderUserID || tw.Store[ResourceEnergy] != TowerCapacity || tw.Capacity(ResourceEnergy) != TowerCapacity || tw.Hits != 3000 {
			t.Errorf("tower %+v", tw)
		}
	}
	assertDeployedLootAndRoads(t, room, end)
}

func assertDeployedLootAndRoads(t *testing.T, room *Room, end int64) {
	t.Helper()
	for _, c := range ofType(room, StructureContainer) {
		assertContainerLoot(t, c, end)
	}
	for _, r := range ofType(room, StructureRoad) {
		if r.Hits != 5000 || r.NextDecayTime != end {
			t.Errorf("road %+v", r)
		}
	}
}

// The stronghold deploys on the tick its deployTime is due: the temporary ramparts go, the
// template is built with the stronghold's collapse timer, and whatever else stood on its tiles
// is killed, removed or destroyed.
func TestStrongholdDeploy(t *testing.T) {
	w := NewWorld()
	room, core := spawnStrongholdTest(t, w, "bunker2", 5)
	deploy := core.Core.DeployTime
	victim := placeIn(t, w, "victim", 21, 19, PartMove) // a road and a rampart go there
	room.Entities["site"] = &Entity{ID: "site", Type: TypeConstructionSite, Room: room.Name, X: 19, Y: 21, User: victim.User, StructureType: StructureExtension, Progress: 11, ProgressTotal: 3000}
	room.Entities["wall"] = &Entity{ID: "wall", Type: StructureWall, Room: room.Name, X: 21, Y: 20, Hits: 100, HitsMax: 100}
	room.Entities["drop"] = &Entity{ID: "drop", Type: TypeResource, Room: room.Name, X: 20, Y: 21, ResourceType: ResourceEnergy, Amount: 500}

	stepUntil(w, deploy-1)
	if core.Core.DeployTime == 0 || len(ofType(room, StructureTower)) != 0 {
		t.Fatal("deployed a tick early")
	}
	w.Step()
	now := w.GameTime - 1
	if core.Core.DeployTime != 0 {
		t.Fatal("not deployed")
	}
	end := core.EffectEnd(EffectCollapseTimer)
	if d := end - now; d < 67500 || d > 82500 || core.DecayTime != end {
		t.Fatalf("collapse in %d, decayTime %d", d, core.DecayTime)
	}
	assertDeployClearedObstacles(t, room, victim.ID)
	assertDeployedStructures(t, room, core.StrongholdID, end)
}

// While it waits to deploy, anyone may walk through a stronghold's ramparts.
func TestPublicRampart(t *testing.T) {
	w := NewWorld()
	room := openRoom(t, w, "W4N4", 10, 10, 20, 20, nil)
	room.Entities["r"] = &Entity{ID: "r", Type: StructureRampart, Room: room.Name, X: 12, Y: 10, User: InvaderUserID, Hits: 1, HitsMax: 1, IsPublic: true}
	c := placeIn(t, w, "walker", 11, 10, PartMove)
	if code := w.QueueMove(c.User, MoveRequest{ActorID: c.ID, Direction: Right}); code != OK {
		t.Fatal(code)
	}
	w.Step()
	if c.X != 12 {
		t.Fatalf("stopped at a public rampart: x=%d", c.X)
	}
	room.Entities["r2"] = &Entity{ID: "r2", Type: StructureRampart, Room: room.Name, X: 13, Y: 10, User: InvaderUserID, Hits: 1, HitsMax: 1}
	w.QueueMove(c.User, MoveRequest{ActorID: c.ID, Direction: Right})
	w.Step()
	if c.X != 12 {
		t.Fatal("walked onto a closed rampart")
	}
}
