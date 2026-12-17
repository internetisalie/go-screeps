package engine

import (
	"slices"
	"testing"

	"go-screeps/internal/screeps"
)

// snapshotObject is the object with id in W1N1's snapshot.
func snapshotObject(t *testing.T, w *World, id string) screeps.RoomObject {
	t.Helper()
	for _, o := range w.Snapshot("W1N1").Objects {
		if o.ID == id {
			return o
		}
	}
	t.Fatalf("no %s in the W1N1 snapshot", id)
	return screeps.RoomObject{}
}

// A power creep's snapshot carries its class, level, life and each power by name with its
// level, cooldown left, full cooldown and effect at its level.
func TestSnapshotPowerCreep(t *testing.T) {
	w, _, owner, s := powerCreepRoom(t, 1)
	pc := newPowerCreep(t, w, owner, "Op")
	e := spawnPowerCreepAt(t, w, owner, pc, s)
	pc.Level = 1
	pc.Powers = map[int]*PowerCreepPower{PwrGenerateOps: {Level: 1, CooldownTime: w.GameTime + 18}}
	raw := snapshotObject(t, w, e.ID).Raw
	if raw["className"] != PowerClassOperator || raw["level"] != 1.0 || raw["ageTime"] != float64(e.AgeTime) {
		t.Errorf("class %v, level %v, ageTime %v", raw["className"], raw["level"], raw["ageTime"])
	}
	powers, _ := raw["powers"].(map[string]any)
	gen, _ := powers["GENERATE_OPS"].(map[string]any)
	info := PowerInfoTable[PwrGenerateOps]
	if gen["level"] != 1.0 || gen["cooldown"] != 18.0 || gen["cooldownMax"] != float64(info.Cooldown) || gen["effect"] != info.Effect[0] {
		t.Errorf("GENERATE_OPS %v", gen)
	}
	w.GameTime += 30
	gen = snapshotObject(t, w, e.ID).Raw["powers"].(map[string]any)["GENERATE_OPS"].(map[string]any)
	if gen["cooldown"] != 0.0 {
		t.Errorf("cooldown %v past its end, want 0", gen["cooldown"])
	}
}

// The viewer's list of a player's power creeps is by name, with life, ops and room only for one
// in the world.
func TestUserPowerCreeps(t *testing.T) {
	w, _, owner, s := powerCreepRoom(t, 4)
	for _, name := range []string{"d", "c", "a"} {
		newPowerCreep(t, w, owner, name)
	}
	b := newPowerCreep(t, w, owner, "b")
	e := spawnPowerCreepAt(t, w, owner, b, s)
	e.Store[ResourceOps] = 7
	got := w.UserPowerCreepsLocked(owner)
	want := []PowerCreepStatus{
		{Name: "a"},
		{Name: "b", Room: "W1N1", Spawned: true, TTL: int(e.AgeTime - w.GameTime), Ops: 7},
		{Name: "c"},
		{Name: "d"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("power creeps %+v, want %+v", got, want)
	}
	if other := w.UserPowerCreepsLocked(w.EnsureUser("Other")); len(other) != 0 {
		t.Errorf("another player's list %+v", other)
	}
}

// A power spawn's snapshot carries what it has processed and its owner's power total; an
// observer's the room it observes, and the room it last observed and how long ago, through a
// save; a power bank's the ticks to its decay.
func TestSnapshotPowerStructures(t *testing.T) {
	w, room, owner, s := powerSpawnRoom(t, map[string]int{ResourceEnergy: 120, ResourcePower: 2})
	w.UserPower[owner] = 500
	mustQueue(t, w.QueueProcessPower(owner, ProcessPowerRequest{SpawnID: s.ID}), "processPower")
	w.Step()
	raw := snapshotObject(t, w, s.ID).Raw
	if raw["processed"] != 1.0 || raw["ownerPower"] != 501.0 {
		t.Errorf("processed %v, ownerPower %v; want 1, 501", raw["processed"], raw["ownerPower"])
	}

	o := newBuiltStructure(w, room, owner, StructureObserver, 30, 30)
	room.Entities[o.ID] = o
	if _, ok := snapshotObject(t, w, o.ID).Raw["observeRoom"]; ok {
		t.Error("an idle observer's snapshot names a room")
	}
	mustQueue(t, w.QueueObserveRoom(owner, ObserveRoomRequest{ObserverID: o.ID, RoomName: "W3N3"}), "observe")
	w.Step()
	if got := snapshotObject(t, w, o.ID).Raw["observeRoom"]; got != "W3N3" {
		t.Errorf("observeRoom %v, want W3N3", got)
	}
	for range 3 {
		w.Step()
	}
	raw = snapshotObject(t, w, o.ID).Raw
	if _, ok := raw["observeRoom"]; ok || raw["lastObserved"] != "W3N3" || raw["lastObservedAgo"] != 3.0 {
		t.Errorf("three ticks on: observeRoom %v, lastObserved %v, %v ticks ago; want none, W3N3, 3",
			raw["observeRoom"], raw["lastObserved"], raw["lastObservedAgo"])
	}
	w2 := NewWorld()
	if err := w2.ImportState(w.ExportState()); err != nil {
		t.Fatal(err)
	}
	if e := w2.getEntityLocked(o.ID); e.LastObserved != "W3N3" || e.LastObservedTime != o.LastObservedTime {
		t.Errorf("after a load: last observed %q at %d, want W3N3 at %d", e.LastObserved, e.LastObservedTime, o.LastObservedTime)
	}

	id := w.addPowerBank(room, 40, 40, 3000, w.GameTime+1200)
	if got := snapshotObject(t, w, id).Raw["ticksToDecay"]; got != 1200.0 {
		t.Errorf("ticksToDecay %v, want 1200", got)
	}
}

// An operated factory's snapshot names the power on its effect, the level it was used at and
// how long it lasts; and counts what it has made of each product.
func TestSnapshotOperatedFactory(t *testing.T) {
	w, _, owner, _, e, f := factoryOperator(t)
	mustQueue(t, usePower(w, owner, e, PwrOperateFactory, f), "operate")
	w.Step()
	f.Made = map[string]int{ResourceComposite: 40, ResourceUtriumBar: 100}
	raw := snapshotObject(t, w, f.ID).Raw
	list, _ := raw["effects"].([]any)
	if len(list) != 1 {
		t.Fatalf("effects %v, want one", raw["effects"])
	}
	eff, _ := list[0].(map[string]any)
	if eff["power"] != float64(PwrOperateFactory) || eff["level"] != 1.0 || eff["duration"] != 1000.0 || eff["endTime"] != float64(f.Effects[0].EndTime) {
		t.Errorf("effect %v, want OPERATE_FACTORY at level 1 for 1000 ticks to %d", eff, f.Effects[0].EndTime)
	}
	madeOf, _ := raw["madeOf"].(map[string]any)
	if madeOf[ResourceComposite] != 40.0 || madeOf[ResourceUtriumBar] != 100.0 {
		t.Errorf("madeOf %v, want composite 40, utrium_bar 100", raw["madeOf"])
	}
}
