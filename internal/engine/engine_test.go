package engine

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"go-screeps/internal/screeps"
)

func setupTestRoom(t testing.TB) (*World, *Room, string, *Entity) {
	t.Helper()
	w := NewWorld()
	room := w.GenerateRoom("W1N1", 42)
	spawn, err := w.SpawnBot("Alice", "W1N1")
	if err != nil {
		t.Fatalf("SpawnBot failed: %v", err)
	}
	return w, room, spawn.User, spawn
}

// claimTestController gives user the room's controller at level, adding one in
// the corner when the room has none, so structures placed by hand stay within
// its allowance (structureActive, Entity.Off).
func claimTestController(room *Room, user string, level int) *Entity {
	ctrl := room.FindController()
	if ctrl == nil {
		ctrl = &Entity{ID: "ctrl_test", Type: StructureController, Room: room.Name, X: 2, Y: 2}
		room.Entities[ctrl.ID] = ctrl
		room.passiveIDs = nil
	}
	ctrl.User, ctrl.Level = user, level
	ctrl.DowngradeTime = 1 << 40
	return ctrl
}

func addTestCreep(w *World, room *Room, user, name string, x, y int, bodyParts []string) *Entity {
	body := make([]BodyPart, len(bodyParts))
	carry := 0
	for i, pt := range bodyParts {
		body[i] = BodyPart{Type: pt, Hits: 100}
		if pt == PartCarry {
			carry++
		}
	}
	w.Lock()
	defer w.Unlock()
	id := w.nextEntityID("creep")
	c := &Entity{
		ID:            id,
		Type:          TypeCreep,
		Room:          room.Name,
		X:             x,
		Y:             y,
		User:          user,
		Name:          name,
		Hits:          len(body) * 100,
		HitsMax:       len(body) * 100,
		Body:          body,
		Store:         make(map[string]int),
		StoreCapacity: carry * CarryCapacity,
		AgeTime:       w.GameTime + CreepLifeTime,
	}
	room.Entities[id] = c
	return c
}

func TestGenerateRoomAndSpawnBot(t *testing.T) {
	w := NewWorld()
	w.KeeperRooms = false // W5N5 is a sector's centre; this wants an ordinary room
	room := w.GenerateRoom("w5n5", 12345)
	if room.Name != "W5N5" {
		t.Fatalf("expected normalized room name W5N5, got %s", room.Name)
	}
	if len(room.TerrainString()) != RoomSize*RoomSize {
		t.Fatalf("expected terrain length 2500, got %d", len(room.TerrainString()))
	}

	checkGeneratedRoomEntities(t, room)

	spawn, err := w.SpawnBot("TestBot", "W5N5")
	if err != nil {
		t.Fatalf("SpawnBot failed: %v", err)
	}
	if spawn.Name != "Spawn1" || spawn.UsedCapacity(ResourceEnergy) != SpawnEnergyStart {
		t.Fatalf("unexpected spawn state: %+v", spawn)
	}
	ctrl := room.FindController()
	if ctrl == nil || ctrl.Level != 1 || ctrl.User != spawn.User {
		t.Fatalf("expected claimed RCL 1 controller, got %+v", ctrl)
	}
	checkStartingSafeMode(t, w, ctrl)
	if _, err := w.SpawnBot("TestBot", "NOPE"); err == nil {
		t.Fatal("expected error for unknown room")
	}
	if names := w.RoomNames(); len(names) != 1 || names[0] != "W5N5" {
		t.Fatalf("unexpected RoomNames: %v", names)
	}
	if w.GetRoom("w5n5") == nil || w.GetEntity(spawn.ID) == nil {
		t.Fatal("GetRoom / GetEntity lookup failed")
	}
}

// checkStartingSafeMode: a first room starts in safe mode, with no activation added (backend placeSpawn).
func checkStartingSafeMode(t *testing.T, w *World, ctrl *Entity) {
	t.Helper()
	if ctrl.SafeMode != w.GameTime+SafeModeDuration || ctrl.SafeModeAvailable != 0 {
		t.Fatalf("expected safe mode until %d and none available, got %d and %d", w.GameTime+SafeModeDuration, ctrl.SafeMode, ctrl.SafeModeAvailable)
	}
}

func checkGeneratedRoomEntities(t *testing.T, room *Room) {
	sources, minerals, controllers := 0, 0, 0
	for _, e := range room.Entities {
		switch e.Type {
		case TypeSource:
			sources++
		case TypeMineral:
			minerals++
		case StructureController:
			controllers++
		}
	}
	if sources != 2 || minerals != 1 || controllers != 1 {
		t.Fatalf("expected 2 sources, 1 mineral, 1 controller; got %d, %d, %d", sources, minerals, controllers)
	}
}

func TestLoadFromDBJSON(t *testing.T) {
	terrain := make([]byte, RoomSize*RoomSize)
	for i := range terrain {
		terrain[i] = '0'
	}
	terrain[0] = '1'
	terrain[100] = '2'

	dbJSON := `{
		"collections": [
			{"name": "rooms.terrain", "data": [{"room": "W9N7", "terrain": "` + string(terrain) + `"}]},
			{"name": "rooms.objects", "data": [
				{"_id": "s1", "room": "W9N7", "type": "source", "x": 10, "y": 10, "energy": 3000, "energyCapacity": 3000},
				{"_id": "m1", "room": "W9N7", "type": "mineral", "x": 20, "y": 20, "mineralType": "U", "mineralAmount": 50000},
				{"_id": "c1", "room": "W9N7", "type": "controller", "x": 30, "y": 30}
			]}
		]
	}`

	tmp := filepath.Join(t.TempDir(), "db.json")
	if err := os.WriteFile(tmp, []byte(dbJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	w := NewWorld()
	if err := w.LoadFromDBJSON(tmp); err != nil {
		t.Fatalf("LoadFromDBJSON failed: %v", err)
	}
	room := w.GetRoom("W9N7")
	if room == nil {
		t.Fatal("room W9N7 not loaded")
	}
	if room.TerrainAt(0, 0) != TerrainMaskWall || room.TerrainAt(0, 2) != TerrainMaskSwamp {
		t.Fatalf("unexpected terrain values: (0,0)=%d (0,2)=%d", room.TerrainAt(0, 0), room.TerrainAt(0, 2))
	}
	if len(room.Entities) != 3 {
		t.Fatalf("expected 3 static objects, got %d", len(room.Entities))
	}
	if room.Entities["m1"].MineralType != "U" || room.Entities["m1"].MineralAmount != 50000 {
		t.Fatalf("unexpected mineral: %+v", room.Entities["m1"])
	}

	if err := w.LoadFromDBJSON(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestPathfinderAndCostMatrix(t *testing.T) {
	w := NewWorld()
	room := &Room{Name: "W0N0", Entities: make(map[string]*Entity)}
	w.Rooms["W0N0"] = room

	// Place a vertical wall at x=10 from y=5..15.
	for y := 5; y <= 15; y++ {
		room.Terrain[y*RoomSize+10] = TerrainMaskWall
	}
	// Place a swamp strip at y=4, x=10 and a road at y=16, x=10.
	room.Terrain[4*RoomSize+10] = TerrainMaskSwamp
	checkPathAroundBarrier(t, room)

	// Test CostMatrix override blocking y=4 so it must route around y=16.
	cm := NewCostMatrix()
	cm.Set(10, 4, 255)
	cm.Set(10, 3, 255)
	cm.Set(10, 2, 255)
	cm.Set(10, 1, 255)
	cm.Set(10, 0, 255)
	cmClone := cm.Clone()
	if cmClone.Get(10, 4) != 255 || cmClone.Get(-1, 0) != 255 {
		t.Fatal("CostMatrix Clone/Get mismatch")
	}

	res2 := SearchPath(room, 8, 10, []Goal{{X: 12, Y: 10, Range: 0}}, PathOpts{CostMatrix: cmClone})
	if res2.Incomplete {
		t.Fatal("expected complete path via bottom gap")
	}
	for _, st := range res2.Path {
		if st.X == 10 && st.Y <= 4 {
			t.Fatalf("path ignored CostMatrix block at (%d,%d)", st.X, st.Y)
		}
	}

	// Test Flee mode.
	fleeRes := SearchPath(room, 20, 20, []Goal{{X: 20, Y: 20, Range: 4}}, PathOpts{Flee: true})
	if fleeRes.Incomplete || len(fleeRes.Path) == 0 {
		t.Fatalf("expected valid flee path, got %+v", fleeRes)
	}
	fEnd := fleeRes.Path[len(fleeRes.Path)-1]
	if ChebyshevDist(20, 20, fEnd.X, fEnd.Y) < 4 {
		t.Fatalf("flee path did not reach range 4: (%d,%d)", fEnd.X, fEnd.Y)
	}

	// Test FindDirection.
	dir := FindDirection(room, 5, 5, 8, 5, true)
	if dir != Right {
		t.Fatalf("expected RIGHT (%d), got %d", Right, dir)
	}
	if FindDirection(room, 5, 5, 5, 5, true) != 0 {
		t.Fatal("expected 0 when already at target")
	}
}

func checkPathAroundBarrier(t *testing.T, room *Room) {
	room.Entities["road1"] = &Entity{ID: "road1", Type: StructureRoad, Room: "W0N0", X: 10, Y: 16}

	res := SearchPath(room, 8, 10, []Goal{{X: 12, Y: 10, Range: 0}}, PathOpts{})
	if res.Incomplete || len(res.Path) == 0 {
		t.Fatalf("expected complete path around wall, got %+v", res)
	}
	last := res.Path[len(res.Path)-1]
	if last.X != 12 || last.Y != 10 {
		t.Fatalf("path ended at (%d,%d), want (12,10)", last.X, last.Y)
	}
	for _, st := range res.Path {
		if room.TerrainAt(st.X, st.Y) == TerrainMaskWall {
			t.Fatalf("path stepped on wall at (%d,%d)", st.X, st.Y)
		}
	}
}

func TestCombatTowersLinksAndPassives(t *testing.T) {
	w := NewWorld()
	room := &Room{Name: "W2N2", Entities: make(map[string]*Entity)}
	w.Rooms["W2N2"] = room
	alice := w.EnsureUser("Alice")
	claimTestController(room, alice, 8)
	invader := w.EnsureUser("Mallory")

	// Place tower at (20,20) with 1000 energy.
	tower := &Entity{
		ID: "tower1", Type: StructureTower, Room: "W2N2", X: 20, Y: 20,
		User: alice, Hits: 3000, HitsMax: 3000, Energy: 1000,
		Store:                 map[string]int{ResourceEnergy: 1000},
		StoreCapacityResource: map[string]int{ResourceEnergy: TowerCapacity},
	}
	room.Entities[tower.ID] = tower

	// Hostile creep at optimal range (23,20) dist=3 -> 600 damage!
	enemy := addTestCreep(w, room, invader, "Inv1", 23, 20, []string{PartTough, PartTough, PartTough, PartTough, PartTough, PartTough, PartAttack, PartMove})
	if code := w.QueueTowerAction(alice, TowerAttackRequest{ActorID: tower.ID, TargetID: enemy.ID}); code != OK {
		t.Fatalf("tower attack failed: %d", code)
	}
	w.Step()
	if enemy.Hits != 200 || tower.UsedCapacity(ResourceEnergy) != 990 {
		t.Fatalf("expected enemy 200 hits and tower 990 energy, got hits=%d energy=%d", enemy.Hits, tower.UsedCapacity(ResourceEnergy))
	}
	if _, ok := tower.ActionLog["attack"]; !ok {
		t.Fatal("expected tower attack actionLog")
	}

	// Friendly creep at far range (40,20) dist=20 -> 25% of 400 = 100 heal!
	ally := addTestCreep(w, room, alice, "Ally1", 40, 20, []string{PartTough, PartTough, PartMove})
	ally.TakeDamage(150)
	if code := w.QueueTowerAction(alice, TowerHealRequest{ActorID: tower.ID, TargetID: ally.ID}); code != OK {
		t.Fatalf("tower heal failed: %d", code)
	}
	w.Step()
	if ally.Hits != 250 {
		t.Fatalf("expected ally healed by 100 to 250, got %d", ally.Hits)
	}

	// Tower repair on wall at mid range (32,20) dist=12.
	wall := &Entity{ID: "wall1", Type: StructureWall, Room: "W2N2", X: 32, Y: 20, Hits: 100, HitsMax: 300000000}
	room.Entities[wall.ID] = wall
	if code := w.QueueTowerAction(alice, TowerRepairRequest{ActorID: tower.ID, TargetID: wall.ID}); code != OK {
		t.Fatalf("tower repair failed: %d", code)
	}
	w.Step()
	if wall.Hits <= 100 {
		t.Fatalf("expected wall repaired, got hits=%d", wall.Hits)
	}

	// Link transfer test.
	checkLinkTransferAndCooldown(t, alice, room, w)

	// Creep melee/ranged combat, heal, dismantle, say.
	fighter := addTestCreep(w, room, alice, "Fighter", 24, 20, []string{PartAttack, PartRangedAttack, PartHeal, PartWork, PartCarry, PartMove})
	w.QueueCreepAction(alice, AttackRequest{ActorID: fighter.ID, TargetID: enemy.ID})
	w.QueueCreepAction(alice, RangedAttackRequest{ActorID: fighter.ID, TargetID: enemy.ID})
	w.QueueCreepAction(alice, HealRequest{ActorID: fighter.ID, TargetID: fighter.ID})
	w.QueueCreepAction(alice, SayRequest{ActorID: fighter.ID, Message: "gg"})
	w.Step()
	// creeps/intents.js: heal cancels attack, but not rangedAttack, so only the 10 ranged lands.
	if fighter.SayText != "gg" || enemy.Hits != 190 {
		t.Fatalf("expected say=gg and enemy hits=190, got say=%q hits=%d", fighter.SayText, enemy.Hits)
	}

	// Creep death via AgeTime -> Tombstone -> Tombstone decay drops resources.
	dying := addTestCreep(w, room, alice, "Old", 5, 5, []string{PartCarry, PartMove})
	dying.AddStore(ResourceEnergy, 25)
	checkDeathAndRegeneration(t, dying, w, room)
}

func checkLinkTransferAndCooldown(t *testing.T, alice string, room *Room, w *World) {
	link1 := &Entity{
		ID: "link1", Type: StructureLink, Room: "W2N2", X: 10, Y: 10, User: alice,
		Hits: 1000, HitsMax: 1000, Energy: 500,
		Store:                 map[string]int{ResourceEnergy: 500},
		StoreCapacityResource: map[string]int{ResourceEnergy: LinkCapacity},
	}
	link2 := &Entity{
		ID: "link2", Type: StructureLink, Room: "W2N2", X: 15, Y: 10, User: alice,
		Hits: 1000, HitsMax: 1000, Energy: 0,
		Store:                 map[string]int{ResourceEnergy: 0},
		StoreCapacityResource: map[string]int{ResourceEnergy: LinkCapacity},
	}
	room.Entities[link1.ID] = link1
	room.Entities[link2.ID] = link2
	if code := w.QueueLinkTransfer(alice, LinkTransferRequest{ActorID: link1.ID, TargetID: link2.ID, Amount: 100}); code != OK {
		t.Fatalf("link transfer failed: %d", code)
	}
	w.Step()
	if link1.UsedCapacity(ResourceEnergy) != 400 || link2.UsedCapacity(ResourceEnergy) != 97 || link1.Cooldown != 4 {
		t.Fatalf("unexpected link state: l1=%d l2=%d cd=%d",
			link1.UsedCapacity(ResourceEnergy), link2.UsedCapacity(ResourceEnergy), link1.Cooldown)
	}
}

func checkDeathAndRegeneration(t *testing.T, dying *Entity, w *World, room *Room) {
	dying.AgeTime = w.GameTime + 1
	w.Step()
	if _, exists := room.Entities[dying.ID]; exists {
		t.Fatal("expected dying creep to be removed")
	}
	var tomb *Entity
	for _, e := range room.Entities {
		if e.Type == TypeTombstone {
			tomb = e
			break
		}
	}
	if tomb == nil || tomb.UsedCapacity(ResourceEnergy) != 25 {
		t.Fatalf("expected tombstone with 25 energy, got %+v", tomb)
	}

	// Source regeneration & road decay.
	src := &Entity{ID: "src1", Type: TypeSource, Room: "W2N2", X: 8, Y: 8, Energy: 100, EnergyCapacity: 3000, NextRegenerationTime: w.GameTime + 1}
	road := &Entity{ID: "r1", Type: StructureRoad, Room: "W2N2", X: 9, Y: 9, Hits: 5000, HitsMax: 5000, NextDecayTime: w.GameTime + 1}
	room.Entities[src.ID] = src
	room.Entities[road.ID] = road
	w.Step()
	if src.Energy != 3000 || src.NextRegenerationTime != 0 {
		t.Fatalf("expected source regenerated to 3000, got %d", src.Energy)
	}
	if road.Hits != 5000-RoadDecayAmount {
		t.Fatalf("expected road decayed to %d, got %d", 5000-RoadDecayAmount, road.Hits)
	}
}

func TestSnapshotFidelityAndConcurrency(t *testing.T) {
	w, room, user, spawn := setupTestRoom(t)
	w.SetStatus("Running")

	// Add a visual and a creep with an action log.
	w.AddVisual(room.Name, screeps.VisualOp{Type: "c", X: 25, Y: 25, R: 0.5, Fill: "#ff0000", Opac: 0.8})
	c := addTestCreep(w, room, user, "SnapCreep", spawn.X+1, spawn.Y, []string{PartWork, PartCarry, PartMove})
	c.AddStore(ResourceEnergy, 20)
	w.Step()

	snap := w.Snapshot(room.Name)
	if snap.Status != "Running" || snap.GameTime != 2 || len(snap.Visuals) != 1 {
		t.Fatalf("unexpected snapshot header: status=%q tick=%d visuals=%d", snap.Status, snap.GameTime, len(snap.Visuals))
	}

	checkedCreep, checkedSource, checkedCtrl, checkedMineral := checkSnapshotEntities(t, snap.Objects)

	if !checkedCreep || !checkedSource || !checkedCtrl || !checkedMineral {
		t.Fatalf("missing object types in snapshot: creep=%v src=%v ctrl=%v min=%v",
			checkedCreep, checkedSource, checkedCtrl, checkedMineral)
	}

	// Verify concurrent Snapshot() calls while Step() runs are race-free.
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for range 50 {
			w.Step()
		}
	}()
	go func() {
		defer wg.Done()
		for range 50 {
			_ = w.Snapshot(room.Name)
		}
	}()
	wg.Wait()
}

func checkCreepSnapshot(t *testing.T, obj screeps.RoomObject) {
	if _, ok := obj.Raw["ageTime"].(float64); !ok {
		t.Fatal("creep Raw[ageTime] not float64")
	}
	if _, ok := obj.Raw["fatigue"].(float64); !ok {
		t.Fatal("creep Raw[fatigue] not float64")
	}
	if _, ok := obj.Raw["body"].([]any); !ok {
		t.Fatal("creep Raw[body] not []any")
	}
	if _, ok := obj.Raw["storeCapacity"].(float64); !ok {
		t.Fatal("creep Raw[storeCapacity] not float64")
	}
	if v, ok := obj.Store[ResourceEnergy].(float64); !ok || v != 20 {
		t.Fatalf("creep Store[energy] invalid: %#v", obj.Store)
	}
}

func TestIntentValidationErrors(t *testing.T) {
	w, room, user, spawn := setupTestRoom(t)
	other := w.EnsureUser("Eve")

	// Unknown actor & wrong owner.
	checkInvalidSpawnRequests(t, w, user, other, spawn)

	// Creep with only PartTough part: missing bodyparts for all actions.
	c := addTestCreep(w, room, user, "Dummy", spawn.X+1, spawn.Y, []string{PartTough})
	if code := w.QueueSpawnCreep(user, SpawnCreepRequest{ActorID: spawn.ID, CreepName: "Dummy", Body: []string{PartMove}}); code != ErrNameExists {
		t.Fatalf("expected ERR_NAME_EXISTS, got %d", code)
	}
	if code := w.QueueMove(user, MoveRequest{ActorID: c.ID, Direction: 99}); code != ErrInvalidArgs {
		t.Fatalf("expected ERR_INVALID_ARGS for dir 99, got %d", code)
	}
	if code := w.QueueMove(user, MoveRequest{ActorID: c.ID, Direction: Top}); code != ErrNoBodyPart {
		t.Fatalf("expected ERR_NO_BODYPART for move, got %d", code)
	}
	checkInvalidCreepActions(t, w, user, c, spawn)

	// CreateConstructionSite edge cases.
	if _, code := w.CreateConstructionSite(user, "NOPE", 10, 10, StructureRoad); code != ErrInvalidArgs {
		t.Fatalf("expected ERR_INVALID_ARGS for unknown room, got %d", code)
	}
	if _, code := w.CreateConstructionSite(user, room.Name, 0, 0, StructureRoad); code != ErrInvalidTarget {
		t.Fatalf("expected ERR_INVALID_TARGET for border tile, got %d", code)
	}
	if _, code := w.CreateConstructionSite(user, room.Name, 25, 25, "badStruct"); code != ErrInvalidArgs {
		t.Fatalf("expected ERR_INVALID_ARGS for bad structure type, got %d", code)
	}
	if _, code := w.CreateConstructionSite(user, room.Name, spawn.X, spawn.Y, StructureContainer); code != ErrInvalidTarget {
		t.Fatalf("expected ERR_INVALID_TARGET on spawn tile, got %d", code)
	}
	if capAvail := room.EnergyCapacityAvailable(user); capAvail != SpawnEnergyCapacity {
		t.Fatalf("expected EnergyCapacityAvailable %d, got %d", SpawnEnergyCapacity, capAvail)
	}
	if ents := room.EntitiesAt(spawn.X, spawn.Y); len(ents) != 1 || ents[0].ID != spawn.ID {
		t.Fatalf("unexpected EntitiesAt spawn tile: %+v", ents)
	}
}

func checkInvalidSpawnRequests(t *testing.T, w *World, user string, other string, spawn *Entity) {
	if code := w.QueueMove(user, MoveRequest{ActorID: "nope", Direction: Top}); code != ErrInvalidTarget {
		t.Fatalf("expected ERR_INVALID_TARGET, got %d", code)
	}
	if code := w.QueueSpawnCreep(other, SpawnCreepRequest{ActorID: spawn.ID, CreepName: "X", Body: []string{PartMove}}); code != ErrNotOwner {
		t.Fatalf("expected ERR_NOT_OWNER, got %d", code)
	}

	// Spawn validation errors.
	if code := w.QueueSpawnCreep(user, SpawnCreepRequest{ActorID: spawn.ID, CreepName: "", Body: []string{PartMove}}); code != ErrInvalidArgs {
		t.Fatalf("expected ERR_INVALID_ARGS for empty name, got %d", code)
	}
	if code := w.QueueSpawnCreep(user, SpawnCreepRequest{ActorID: spawn.ID, CreepName: "BadBody", Body: []string{"laser"}}); code != ErrInvalidArgs {
		t.Fatalf("expected ERR_INVALID_ARGS for bad body, got %d", code)
	}
	if code := w.QueueSpawnCreep(user, SpawnCreepRequest{ActorID: spawn.ID, CreepName: "TooBig", Body: []string{PartClaim}}); code != ErrNotEnoughEnergy {
		t.Fatalf("expected ERR_NOT_ENOUGH_ENERGY, got %d", code)
	}
}

func checkInvalidCreepActions(t *testing.T, w *World, user string, c *Entity, spawn *Entity) {
	if code := w.QueueCreepAction(user, HarvestRequest{ActorID: c.ID, TargetID: spawn.ID}); code != ErrNoBodyPart {
		t.Fatalf("expected ERR_NO_BODYPART for harvest, got %d", code)
	}
	if code := w.QueueCreepAction(user, AttackRequest{ActorID: c.ID, TargetID: spawn.ID}); code != ErrNoBodyPart {
		t.Fatalf("expected ERR_NO_BODYPART for attack, got %d", code)
	}
	if code := w.QueueCreepAction(user, RangedAttackRequest{ActorID: c.ID, TargetID: spawn.ID}); code != ErrNoBodyPart {
		t.Fatalf("expected ERR_NO_BODYPART for rangedAttack, got %d", code)
	}
	if code := w.QueueCreepAction(user, HealRequest{ActorID: c.ID, TargetID: c.ID}); code != ErrNoBodyPart {
		t.Fatalf("expected ERR_NO_BODYPART for heal, got %d", code)
	}
	if code := w.QueueCreepAction(user, RangedHealRequest{ActorID: c.ID, TargetID: c.ID}); code != ErrNoBodyPart {
		t.Fatalf("expected ERR_NO_BODYPART for rangedHeal, got %d", code)
	}
	if code := w.QueueCreepAction(user, DismantleRequest{ActorID: c.ID, TargetID: spawn.ID}); code != ErrNoBodyPart {
		t.Fatalf("expected ERR_NO_BODYPART for dismantle, got %d", code)
	}
	if code := w.QueueCreepAction(user, DropRequest{ActorID: c.ID}); code != ErrNotEnoughResources {
		t.Fatalf("expected ERR_NOT_ENOUGH_RESOURCES for drop, got %d", code)
	}
}

func TestDismantleRangedHealMineralDecayAndSites(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)

	// Upgrade controller to RCL 8 so all structure types can be constructed.
	ctrl := room.FindController()
	ctrl.Level = 8
	ctrl.Progress = 0
	ctrl.ProgressTotal = 0

	// Test completing multiple structure construction sites via completeConstructionSite.
	worker := addTestCreep(w, room, user, "SuperBuilder", 20, 20, []string{PartWork, PartWork, PartCarry, PartHeal, PartMove})
	worker.StoreCapacity = 50000
	checkBuildCompletesSites(t, w, room, user, worker)

	// Test dismantle on a wall & rangedHeal on an injured creep.
	wall := &Entity{ID: "w_dismantle", Type: StructureWall, Room: room.Name, X: worker.X + 1, Y: worker.Y, Hits: 200, HitsMax: 300000000}
	room.Entities[wall.ID] = wall
	injured := addTestCreep(w, room, user, "Injured", worker.X+2, worker.Y, []string{PartTough, PartMove})
	injured.TakeDamage(50)

	if c := w.QueueCreepAction(user, DismantleRequest{ActorID: worker.ID, TargetID: wall.ID}); c != OK {
		t.Fatalf("dismantle failed: %d", c)
	}
	if c := w.QueueCreepAction(user, RangedHealRequest{ActorID: worker.ID, TargetID: injured.ID}); c != OK {
		t.Fatalf("rangedHeal failed: %d", c)
	}
	w.Step()
	// creeps/intents.js: rangedHeal cancels dismantle the same tick.
	if wall.Hits != 200 || injured.Hits != 154 {
		t.Fatalf("dismantle+rangedHeal: wall=%d injured=%d, want 200 and 154", wall.Hits, injured.Hits)
	}
	if c := w.QueueCreepAction(user, DismantleRequest{ActorID: worker.ID, TargetID: wall.ID}); c != OK {
		t.Fatalf("dismantle failed: %d", c)
	}
	w.Step()
	if wall.Hits != 100 {
		t.Fatalf("dismantle alone: wall=%d, want 100", wall.Hits)
	}

	// Mineral harvesting is covered in minerals_test.go.
	var minEnt *Entity
	for _, e := range room.Entities {
		if e.Type == TypeMineral {
			minEnt = e
			break
		}
	}

	// Test container, rampart, tombstone decay, and controller downgrade.
	container := &Entity{ID: "cont1", Type: StructureContainer, Room: room.Name, X: 25, Y: 26, Hits: 10000, HitsMax: 250000, NextDecayTime: w.GameTime + 1}
	rampart := &Entity{ID: "ramp1", Type: StructureRampart, Room: room.Name, X: 25, Y: 27, User: user, Hits: 300, HitsMax: 300000000, NextDecayTime: w.GameTime + 1}
	tomb := &Entity{ID: "tomb1", Type: TypeTombstone, Room: room.Name, X: 25, Y: 28, DecayTime: w.GameTime + 1, Store: map[string]int{ResourceEnergy: 40}}
	room.Entities[container.ID] = container
	room.Entities[rampart.ID] = rampart
	room.Entities[tomb.ID] = tomb
	ctrl.DowngradeTime = w.GameTime + 1

	checkDecayAndPathLimits(t, w, container, room, rampart, tomb, ctrl, minEnt)
}

// checkBuildCompletesSites has worker finish one nearly built construction site of each of
// several structure types in turn, and checks each site is gone once completed.
func checkBuildCompletesSites(t *testing.T, w *World, room *Room, user string, worker *Entity) {
	t.Helper()
	types := []string{StructureExtension, StructureTower, StructureLink, StructureStorage, StructureContainer, StructureRampart}
	for i, st := range types {
		x, y := 19+i, 21
		room.Terrain[y*RoomSize+x] = TerrainMaskPlain
		siteID, code := w.CreateConstructionSite(user, room.Name, x, y, st)
		if code != OK {
			t.Fatalf("CreateConstructionSite %s failed: %d", st, code)
		}
		site := room.Entities[siteID]
		site.Progress = site.ProgressTotal - 1
		worker.X, worker.Y = x, y-1
		worker.AddStore(ResourceEnergy, 10)
		if c := w.QueueCreepAction(user, BuildRequest{ActorID: worker.ID, TargetID: siteID}); c != OK {
			t.Fatalf("build %s failed: %d", st, c)
		}
		w.Step()
		if _, exists := room.Entities[siteID]; exists {
			t.Fatalf("expected site %s to complete", st)
		}
	}
}

func checkDecayAndPathLimits(t *testing.T, w *World, container *Entity, room *Room, rampart *Entity, tomb *Entity, ctrl *Entity, minEnt *Entity) {
	w.Step()
	if container.Hits != 10000-ContainerDecay {
		t.Fatalf("expected container decay, got hits=%d", container.Hits)
	}
	if _, exists := room.Entities[rampart.ID]; exists {
		t.Fatal("expected 300-hit rampart to decay and be destroyed")
	}
	if _, exists := room.Entities[tomb.ID]; exists {
		t.Fatal("expected tombstone to decay")
	}
	if ctrl.Level != 7 {
		t.Fatalf("expected controller downgrade 8->7, got %d", ctrl.Level)
	}

	// Test SearchPath incomplete (MaxOps=2) and FindDirection toward impassable mineral.
	inc := SearchPath(room, 5, 5, []Goal{{X: 45, Y: 45, Range: 0}}, PathOpts{MaxOps: 2})
	if !inc.Incomplete {
		t.Fatal("expected incomplete path with MaxOps=2")
	}
	if d := FindDirection(room, minEnt.X+3, minEnt.Y, minEnt.X, minEnt.Y, true); d != Left {
		t.Fatalf("expected LEFT (%d) toward mineral, got %d", Left, d)
	}
}

func checkSnapshotEntities(t *testing.T, objects []screeps.RoomObject) (bool, bool, bool, bool) {
	checkedCreep, checkedSource, checkedCtrl, checkedMineral := false, false, false, false
	for _, obj := range objects {
		switch obj.Type {
		case TypeCreep:
			checkCreepSnapshot(t, obj)
			checkedCreep = true
		case TypeSource:
			checkedSource = true
			if _, ok := obj.Raw["energyCapacity"].(float64); !ok {
				t.Fatal("source Raw[energyCapacity] not float64")
			}
		case StructureController:
			checkedCtrl = true
			if _, ok := obj.Raw["progress"].(float64); !ok {
				t.Fatal("controller Raw[progress] not float64")
			}
			if _, ok := obj.Raw["progressTotal"].(float64); !ok {
				t.Fatal("controller Raw[progressTotal] not float64")
			}
			if _, ok := obj.Raw["downgradeTime"].(float64); !ok {
				t.Fatal("controller Raw[downgradeTime] not float64")
			}
		case TypeMineral:
			checkedMineral = true
			if _, ok := obj.Raw["mineralType"].(string); !ok {
				t.Fatal("mineral Raw[mineralType] not string")
			}
			if _, ok := obj.Raw["mineralAmount"].(float64); !ok {
				t.Fatal("mineral Raw[mineralAmount] not float64")
			}
		}
	}
	return checkedCreep, checkedSource, checkedCtrl, checkedMineral
}
