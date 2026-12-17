package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// bankRoom is a highway room with a power bank b1 at 20,20 holding 1,000 power with hits hits.
func bankRoom(t *testing.T, hits int) (*World, *Room, *Entity, string) {
	t.Helper()
	w := NewWorld()
	room := &Room{Name: "W10N5", Entities: map[string]*Entity{}}
	w.Rooms[room.Name] = room
	id, err := w.AddFixturePowerBank(room.Name, 20, 20, 1000, hits)
	if err != nil {
		t.Fatal(err)
	}
	return w, room, room.Entities[id], w.EnsureUser("Raider")
}

func worldBanks(w *World) []*Entity {
	var out []*Entity
	for _, name := range w.sortedRoomNamesLocked() {
		for _, e := range w.Rooms[name].Entities {
			if e.Type == StructurePowerBank {
				out = append(out, e)
			}
		}
	}
	return out
}

// genPowerBanks' first run gives each highway room a respawn time 37,500 to 62,500 ticks ahead
// and no bank; a world without highway rooms gets none.
func TestGenPowerBanksFirstRun(t *testing.T) {
	w := sectorWorld(true)
	w.GameTime = PowerBankGenInterval - 1
	w.Step()
	now := w.GameTime - 1
	if n := len(worldBanks(w)); n != 0 {
		t.Fatalf("%d banks on the first run, want 0", n)
	}
	for _, name := range w.sortedRoomNamesLocked() {
		got := w.Rooms[name].PowerBankTime
		highway := IsHighwayRoom(name)
		if !highway && got != 0 {
			t.Errorf("%s is not a highway room but has a bank time %d", name, got)
		}
		if highway && (got < now+PowerBankRespawnTime*3/4 || got > now+PowerBankRespawnTime*5/4) {
			t.Errorf("%s: next bank at %d, want %d to %d", name, got, now+37500, now+62500)
		}
	}

	flat := sectorWorld(false)
	flat.GameTime = PowerBankGenInterval - 1
	flat.Step()
	if flat.Rooms["W10N5"].PowerBankTime != 0 {
		t.Error("a world without highway rooms keeps bank times")
	}
}

// Once a room's time has passed genPowerBanks gives it a bank on a wall beside open ground, with
// 2,000,000 hits, 500 to 10,000 power and 5,000 ticks to decay, and gives it its next time.
func TestGenPowerBanks(t *testing.T) {
	w := sectorWorld(true)
	w.GameTime = PowerBankGenInterval - 1
	w.Step()
	room := w.Rooms["W10N5"]
	room.PowerBankTime = w.GameTime - 1 + PowerBankGenInterval
	w.Step()
	for w.GameTime%PowerBankGenInterval != 0 {
		w.Step()
	}
	now := w.GameTime - 1
	banks := worldBanks(w)
	if len(banks) != 1 || banks[0].Room != room.Name {
		t.Fatalf("%d banks after W10N5's time passed, want 1 there", len(banks))
	}
	checkNewBank(t, room, banks[0], now)
	if room.PowerBankTime < now+PowerBankRespawnTime*3/4 {
		t.Errorf("next bank at %d, want at least %d", room.PowerBankTime, now+37500)
	}
}

// checkNewBank checks a bank genPowerBanks placed in room at now.
func checkNewBank(t *testing.T, room *Room, b *Entity, now int64) {
	t.Helper()
	if b.Hits != PowerBankHits || b.HitsMax != PowerBankHits || b.DecayTime != now+PowerBankDecay || b.User != "" {
		t.Errorf("bank hits %d/%d, decays %d, user %q", b.Hits, b.HitsMax, b.DecayTime, b.User)
	}
	if p := b.Store[ResourcePower]; p < PowerBankCapacityMin || p >= 2*PowerBankCapacityMax {
		t.Errorf("bank holds %d power", p)
	}
	if room.TerrainAt(b.X, b.Y)&TerrainMaskWall == 0 || b.X < 5 || b.X > 44 || b.Y < 5 || b.Y > 44 {
		t.Errorf("bank at %d,%d on terrain %d", b.X, b.Y, room.TerrainAt(b.X, b.Y))
	}
}

// _damage.js: a bank strikes back at its attacker with half the damage, melee or ranged, and
// logs it as a hit back.
func TestPowerBankHitsBack(t *testing.T) {
	w, room, b, user := bankRoom(t, PowerBankHits)
	melee := addTestCreep(w, room, user, "M", 21, 20, []string{PartAttack, PartAttack, PartMove})
	ranged := addTestCreep(w, room, user, "R", 23, 20, []string{PartRangedAttack, PartMove})
	mustQueue(t, w.QueueCreepAction(user, AttackRequest{ActorID: melee.ID, TargetID: b.ID}), "attack")
	mustQueue(t, w.QueueCreepAction(user, RangedAttackRequest{ActorID: ranged.ID, TargetID: b.ID}), "rangedAttack")
	w.Step()
	if b.Hits != PowerBankHits-70 {
		t.Errorf("bank hits %d, want %d", b.Hits, PowerBankHits-70)
	}
	if melee.Hits != 300-30 || ranged.Hits != 200-5 {
		t.Errorf("attackers at %d and %d hits, want 270 and 195", melee.Hits, ranged.Hits)
	}
	backs := 0
	for _, ev := range w.RoomEventLog(room.Name) {
		if ev.Event == EventAttack && ev.ObjectID == b.ID && ev.Data["attackType"] == EventAttackTypeHitBack {
			backs++
		}
	}
	if backs != 2 {
		t.Errorf("%d hit-back events, want 2", backs)
	}
}

// rangedMassAttack.js hits a bank, though no one owns it. At range 3 one part deals 1, so the
// bank strikes back with half a hit: the creep owes it until the next half lands.
func TestPowerBankHalfHit(t *testing.T) {
	w, room, b, user := bankRoom(t, PowerBankHits)
	c := addTestCreep(w, room, user, "R", 23, 20, []string{PartRangedAttack, PartMove})
	for tick, want := range []int{200, 199, 199} {
		mustQueue(t, w.QueueCreepAction(user, RangedMassAttackRequest{ActorID: c.ID}), "rangedMassAttack")
		w.Step()
		if b.Hits != PowerBankHits-(tick+1) {
			t.Fatalf("tick %d: bank hits %d", tick, b.Hits)
		}
		if c.Hits != want || c.HalfHit != (tick%2 == 0) {
			t.Fatalf("tick %d: creep hits %d owing a half %v; want %d", tick, c.Hits, c.HalfHit, want)
		}
	}
}

// game/creeps.js and withdraw.js: a bank's power is not withdrawn.
func TestPowerBankRefusesWithdraw(t *testing.T) {
	w, room, b, user := bankRoom(t, PowerBankHits)
	c := addTestCreep(w, room, user, "H", 21, 20, []string{PartCarry, PartMove})
	if code := w.QueueCreepAction(user, WithdrawRequest{ActorID: c.ID, TargetID: b.ID, ResourceType: ResourcePower}); code != ErrInvalidTarget {
		t.Fatalf("withdraw from a bank: %d, want ERR_INVALID_TARGET", code)
	}
}

// A destroyed bank leaves a ruin holding its power for 10 ticks.
func TestPowerBankLeavesRuin(t *testing.T) {
	w, room, b, user := bankRoom(t, 30)
	c := addTestCreep(w, room, user, "M", 21, 20, []string{PartAttack, PartMove})
	mustQueue(t, w.QueueCreepAction(user, AttackRequest{ActorID: c.ID, TargetID: b.ID}), "attack")
	w.Step()
	now := w.GameTime - 1
	if room.Entities[b.ID] != nil {
		t.Fatal("bank survived")
	}
	var ruin *Entity
	for _, e := range room.Entities {
		if e.Type == TypeRuin {
			ruin = e
		}
	}
	if ruin == nil || ruin.Store[ResourcePower] != 1000 || ruin.DecayTime != now+10 || ruin.Ruin.Type != StructurePowerBank {
		t.Fatalf("ruin %+v", ruin)
	}
	if c.Hits != 200-15 {
		t.Errorf("attacker at %d hits, want 185: the breaking blow is struck back too", c.Hits)
	}
}

// processor.js removes a bank on the tick before its decay time.
func TestPowerBankDecays(t *testing.T) {
	w, room, b, _ := bankRoom(t, PowerBankHits)
	w.GameTime = 50
	b.DecayTime = 52 // Step processes tick 51 as the reference's 50: not yet at 52-1
	w.Step()
	if room.Entities[b.ID] == nil {
		t.Fatal("a bank went before its time")
	}
	w.Step()
	if room.Entities[b.ID] != nil {
		t.Fatal("a bank outlived its decay time")
	}
}

// A db.json bank imports with its hits, power and decay; they, a room's next bank time and a
// creep's owed half hit survive a save and load.
func TestPowerBankImportRoundTrip(t *testing.T) {
	db := `{"collections": [
		{"name": "rooms.terrain", "data": [{"room": "W10N5", "terrain": "` + strings.Repeat("0", RoomSize*RoomSize) + `"}]},
		{"name": "rooms.objects", "data": [
			{"_id": "pb1", "room": "W10N5", "type": "powerBank", "x": 20, "y": 21, "hits": 12345,
			 "hitsMax": 2000000, "store": {"power": 4321}, "decayTime": 88}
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
		b := w.GetRoom("W10N5").Entities["pb1"]
		if b == nil || b.Type != StructurePowerBank || b.X != 20 || b.Y != 21 || b.Hits != 12345 ||
			b.HitsMax != PowerBankHits || b.Store[ResourcePower] != 4321 || b.DecayTime != 88 {
			t.Fatalf("%s: bank %+v", stage, b)
		}
	}
	check("imported", w)
	room := w.GetRoom("W10N5")
	room.PowerBankTime = 999
	c := addTestCreep(w, room, w.EnsureUser("Raider"), "R", 5, 5, []string{PartMove})
	c.HalfHit = true
	w2 := NewWorld()
	if err := w2.ImportState(w.ExportState()); err != nil {
		t.Fatal(err)
	}
	check("saved and loaded", w2)
	if got := w2.GetRoom("W10N5"); got.PowerBankTime != 999 || !got.Entities[c.ID].HalfHit {
		t.Errorf("after a load: next bank %d, half hit %v", got.PowerBankTime, got.Entities[c.ID].HalfHit)
	}
}

// A bank is an obstacle, and one NPC paths may go through when told to ignore what can be destroyed.
func TestPowerBankIsObstacle(t *testing.T) {
	if !obstacleTypes[StructurePowerBank] || !npcObstacles[StructurePowerBank].destructible {
		t.Error("a power bank is not an obstacle, destructible for NPC paths")
	}
}

// ColonyOutput's PowerHarvested counts the power a player's creeps take from a power bank's
// ruin or pick up in a highway room, and nothing else: not other ruins, other rooms or other
// resources.
func TestPowerHarvestedOutput(t *testing.T) {
	w, room, b, user := bankRoom(t, 30)
	other := &Room{Name: "W9N5", Entities: map[string]*Entity{}}
	w.Rooms[other.Name] = other
	w.TrackOutput()
	c := addTestCreep(w, room, user, "M", 21, 20, []string{PartAttack, PartCarry, PartMove})
	mustQueue(t, w.QueueCreepAction(user, AttackRequest{ActorID: c.ID, TargetID: b.ID}), "attack")
	w.Step()
	var ruin *Entity
	for _, e := range room.Entities {
		if e.Type == TypeRuin {
			ruin = e
		}
	}
	mustQueue(t, w.QueueCreepAction(user, WithdrawRequest{ActorID: c.ID, TargetID: ruin.ID, ResourceType: ResourcePower, Amount: 30}), "withdraw")
	w.Step()
	if got := w.ColonyOutput(user).PowerHarvested; got != 30 {
		t.Fatalf("from the bank's ruin: %d, want 30", got)
	}
	// Another ruin holding power, and power on the ground outside a highway, are not a bank's.
	room.Entities["r2"] = &Entity{
		ID: "r2", Type: TypeRuin, Room: room.Name, X: 22, Y: 21, DecayTime: w.GameTime + 100,
		Ruin: &RuinInfo{Type: StructureStorage}, Store: map[string]int{ResourcePower: 5},
	}
	mustQueue(t, w.QueueCreepAction(user, WithdrawRequest{ActorID: c.ID, TargetID: "r2", ResourceType: ResourcePower, Amount: 5}), "withdraw r2")
	d := addTestCreep(w, other, user, "D", 20, 20, []string{PartCarry, PartMove})
	other.Entities["p"] = &Entity{ID: "p", Type: TypeResource, Room: other.Name, X: 20, Y: 21, ResourceType: ResourcePower, Amount: 7}
	mustQueue(t, w.QueueCreepAction(user, PickupRequest{ActorID: d.ID, TargetID: "p"}), "pickup outside")
	w.Step()
	if got := w.ColonyOutput(user).PowerHarvested; got != 30 {
		t.Fatalf("after another ruin and a pickup outside a highway: %d, want 30", got)
	}
	h := addTestCreep(w, room, user, "H", 25, 25, []string{PartCarry, PartMove})
	room.Entities["e"] = &Entity{ID: "e", Type: TypeResource, Room: room.Name, X: 24, Y: 26, ResourceType: ResourceEnergy, Amount: 11}
	mustQueue(t, w.QueueCreepAction(user, PickupRequest{ActorID: h.ID, TargetID: "e"}), "pickup energy")
	w.Step()
	if got := w.ColonyOutput(user).PowerHarvested; got != 30 {
		t.Fatalf("after picking up energy in the highway: %d, want 30", got)
	}
	room.Entities["q"] = &Entity{ID: "q", Type: TypeResource, Room: room.Name, X: 25, Y: 26, ResourceType: ResourcePower, Amount: 9}
	mustQueue(t, w.QueueCreepAction(user, PickupRequest{ActorID: h.ID, TargetID: "q"}), "pickup")
	w.Step()
	if got := w.ColonyOutput(user).PowerHarvested; got != 39 {
		t.Errorf("after picking up 9 in the highway: %d, want 39", got)
	}
}
