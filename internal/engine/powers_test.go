package engine

import "testing"

// operator is a spawned power creep at the power spawn (20,20) that has learnt each of powers at
// level 1, in a room whose controller is enabled unless enabled is false.
func operator(t *testing.T, enabled bool, powers ...int) (*World, *Room, string, *PowerCreep, *Entity) {
	t.Helper()
	w, room, owner, s := powerCreepRoom(t, 1+len(powers))
	pc := newPowerCreep(t, w, owner, "Op")
	for _, p := range powers {
		mustQueue(t, w.QueueUpgradePowerCreep(owner, pc.ID, p), "upgrade")
		w.Step()
	}
	e := spawnPowerCreepAt(t, w, owner, pc, s)
	room.FindController().IsPowerEnabled = enabled
	return w, room, owner, pc, e
}

func usePower(w *World, owner string, e *Entity, power int, target *Entity) int {
	r := UsePowerRequest{ActorID: e.ID, Power: power}
	if target != nil {
		r.TargetID = target.ID
	}
	return w.QueueCreepAction(owner, r)
}

// enableRoom needs the creep beside the controller; powers need the room enabled, and a creep
// cannot enable a room.
func TestEnableRoom(t *testing.T) {
	w, room, owner, _, e := operator(t, false, PwrGenerateOps)
	ctrl := room.FindController()
	if got := usePower(w, owner, e, PwrGenerateOps, nil); got != ErrInvalidArgs {
		t.Errorf("usePower before enableRoom: %d, want ERR_INVALID_ARGS", got)
	}
	enable := EnableRoomRequest{ActorID: e.ID, TargetID: ctrl.ID}
	if got := w.QueueCreepAction(owner, enable); got != ErrNotInRange {
		t.Errorf("enableRoom from afar: %d, want ERR_NOT_IN_RANGE", got)
	}
	e.X, e.Y = ctrl.X-1, ctrl.Y-1
	ps := newBuiltStructure(w, room, owner, StructurePowerSpawn, ctrl.X-2, ctrl.Y-1)
	room.Entities[ps.ID] = ps
	if got := w.QueueCreepAction(owner, EnableRoomRequest{ActorID: e.ID, TargetID: ps.ID}); got != ErrInvalidTarget {
		t.Errorf("enableRoom on a power spawn: %d, want ERR_INVALID_TARGET", got)
	}
	c, err := w.PlaceCreep("Owner", room.Name, "C", ctrl.X+1, ctrl.Y, []string{PartMove})
	if err != nil {
		t.Fatal(err)
	}
	if got := w.QueueCreepAction(owner, EnableRoomRequest{ActorID: c.ID, TargetID: ctrl.ID}); got != ErrInvalidTarget {
		t.Errorf("a creep's enableRoom: %d, want ERR_INVALID_TARGET", got)
	}
	mustQueue(t, w.QueueCreepAction(owner, enable), "enableRoom")
	w.Step()
	if !ctrl.IsPowerEnabled {
		t.Fatal("controller not enabled")
	}
	if got := usePower(w, owner, e, PwrGenerateOps, nil); got != OK {
		t.Errorf("usePower after enableRoom: %d", got)
	}

	ctrl.User, ctrl.SafeMode = "someone", w.GameTime+10
	if got := usePower(w, owner, e, PwrGenerateOps, nil); got != ErrInvalidArgs {
		t.Errorf("usePower under another's safe mode: %d, want ERR_INVALID_ARGS", got)
	}
	if got := w.QueueCreepAction(owner, enable); got != ErrInvalidTarget {
		t.Errorf("enableRoom under another's safe mode: %d, want ERR_INVALID_TARGET", got)
	}
}

// GENERATE_OPS adds the level's ops, logs EVENT_POWER and cools down for 50 ticks. A power not
// learnt is refused.
func TestGenerateOps(t *testing.T) {
	w, room, owner, pc, e := operator(t, true, PwrGenerateOps)
	if got := usePower(w, owner, e, PwrOperateSpawn, nil); got != ErrNoBodyPart {
		t.Errorf("a power not learnt: %d, want ERR_NO_BODYPART", got)
	}
	mustQueue(t, usePower(w, owner, e, PwrGenerateOps, nil), "usePower")
	w.Step()
	now := w.GameTime - 1
	if e.Store[ResourceOps] != 1 || pc.Powers[PwrGenerateOps].CooldownTime != now+50 {
		t.Errorf("ops %d, cooldown time %d: want 1 and %d", e.Store[ResourceOps], pc.Powers[PwrGenerateOps].CooldownTime, now+50)
	}
	if ev := room.events; len(ev) != 1 || ev[0].Event != EventPower || ev[0].ObjectID != e.ID || ev[0].Data["power"] != PwrGenerateOps {
		t.Errorf("events %+v, want one EVENT_POWER", ev)
	}
	if got := usePower(w, owner, e, PwrGenerateOps, nil); got != ErrTired {
		t.Errorf("during the cooldown: %d, want ERR_TIRED", got)
	}
}

// At level 5 GENERATE_OPS makes 8; with room for 3, the other 5 go on the ground (less a tick's
// decay).
func TestGenerateOpsOverflow(t *testing.T) {
	w, room, owner, pc, e := operator(t, true, PwrGenerateOps)
	pc.Powers[PwrGenerateOps] = &PowerCreepPower{Level: 5}
	e.Store[ResourceEnergy] = e.StoreCapacity - 3
	mustQueue(t, usePower(w, owner, e, PwrGenerateOps, nil), "usePower when nearly full")
	w.Step()
	dropped := 0
	for _, o := range room.Entities {
		if o.Type == TypeResource && o.ResourceType == ResourceOps {
			dropped += o.Amount
		}
	}
	if e.Store[ResourceOps] != 3 || dropped < 4 || dropped > 5 || e.Store[ResourceEnergy] != e.StoreCapacity-3 {
		t.Errorf("ops %d carried and %d on the ground, energy %d: want 3 and 5 less decay, energy kept", e.Store[ResourceOps], dropped, e.Store[ResourceEnergy])
	}
}

// The reference would carry out every power; only the built ones are taken.
func TestUnbuiltPowerRefused(t *testing.T) {
	w, room, owner, pc, e := operator(t, true, PwrGenerateOps)
	pc.Powers[PwrOperateSpawn] = &PowerCreepPower{Level: 1}
	e.Store[ResourceOps] = 100
	spawn := newBuiltStructure(w, room, owner, StructureSpawn, 21, 21)
	room.Entities[spawn.ID] = spawn
	if got := usePower(w, owner, e, PwrOperateSpawn, spawn); got != ErrInvalidArgs {
		t.Errorf("OPERATE_SPAWN: %d, want ERR_INVALID_ARGS", got)
	}
}

// factoryOperator is an operator with OPERATE_FACTORY and 100 ops, and a factory 3 tiles away
// holding a composite's components twice over.
func factoryOperator(t *testing.T) (*World, *Room, string, *PowerCreep, *Entity, *Entity) {
	t.Helper()
	w, room, owner, pc, e := operator(t, true, PwrGenerateOps, PwrOperateFactory)
	f := newBuiltStructure(w, room, owner, StructureFactory, 23, 20)
	room.Entities[f.ID] = f
	f.Store = map[string]int{ResourceUtriumBar: 40, ResourceZynthiumBar: 40, ResourceEnergy: 40}
	e.Store[ResourceOps] = 100
	return w, room, owner, pc, e, f
}

// usePower's codes for OPERATE_FACTORY; the API takes any target in range, and usePower.js does
// nothing to one that is not a factory.
func TestOperateFactoryCodes(t *testing.T) {
	w, room, owner, _, e, f := factoryOperator(t)
	e.Store[ResourceOps] = 99
	if got := usePower(w, owner, e, PwrOperateFactory, f); got != ErrNotEnoughResources {
		t.Errorf("99 ops: %d, want ERR_NOT_ENOUGH_RESOURCES", got)
	}
	e.Store[ResourceOps] = 100
	if got := usePower(w, owner, e, PwrOperateFactory, nil); got != ErrInvalidTarget {
		t.Errorf("no target: %d, want ERR_INVALID_TARGET", got)
	}
	far := newBuiltStructure(w, room, owner, StructureFactory, 24, 20)
	room.Entities[far.ID] = far
	if got := usePower(w, owner, e, PwrOperateFactory, far); got != ErrNotInRange {
		t.Errorf("4 tiles away: %d, want ERR_NOT_IN_RANGE", got)
	}
	mustQueue(t, usePower(w, owner, e, PwrOperateFactory, e), "operate the creep itself")
	w.Step()
	if e.Store[ResourceOps] != 100 || len(e.Effects) != 0 {
		t.Errorf("operating a non-factory: ops %d, effects %+v", e.Store[ResourceOps], e.Effects)
	}
}

// OPERATE_FACTORY gives a factory with no level the creep's power level for good and the effect
// for 1,000 ticks, which lets it make that level's commodities until it ends; it spends 100 ops.
func TestOperateFactory(t *testing.T) {
	w, _, owner, pc, e, f := factoryOperator(t)
	if got := w.QueueProduce(owner, ProduceRequest{FactoryID: f.ID, ResourceType: ResourceComposite}); got != ErrInvalidTarget {
		t.Errorf("composite at level 0: %d, want ERR_INVALID_TARGET", got)
	}
	mustQueue(t, usePower(w, owner, e, PwrOperateFactory, f), "operate")
	w.Step()
	now := w.GameTime - 1
	eff := f.powerEffect(PwrOperateFactory)
	if f.Level != 1 || eff == nil || eff.Level != 1 || eff.Effect != PwrOperateFactory || eff.EndTime != now+1000 {
		t.Fatalf("factory level %d, effect %+v: want level 1 and the effect to %d", f.Level, eff, now+1000)
	}
	if e.Store[ResourceOps] != 0 || pc.Powers[PwrOperateFactory].CooldownTime != now+800 {
		t.Errorf("ops %d, cooldown time %d", e.Store[ResourceOps], pc.Powers[PwrOperateFactory].CooldownTime)
	}
	mustQueue(t, w.QueueProduce(owner, ProduceRequest{FactoryID: f.ID, ResourceType: ResourceComposite}), "composite")
	w.Step()
	if f.Store[ResourceComposite] != 20 {
		t.Errorf("composite %d, want 20", f.Store[ResourceComposite])
	}

	f.CooldownTime = 0
	eff.EndTime = w.GameTime - 1
	if got := w.QueueProduce(owner, ProduceRequest{FactoryID: f.ID, ResourceType: ResourceComposite}); got != ErrBusy {
		t.Errorf("after the effect: %d, want ERR_BUSY", got)
	}
}

// A higher level's effect is not overwritten, its own level's is, and a creep of another level cannot operate a
// factory that has a level.
func TestOperateFactoryLevels(t *testing.T) {
	w, _, owner, pc, e, f := factoryOperator(t)
	f.Level = 1
	applyPowerEffect(f, PwrOperateFactory, 2, w.GameTime+100)
	if got := usePower(w, owner, e, PwrOperateFactory, f); got != ErrFull {
		t.Errorf("over a level-2 effect: %d, want ERR_FULL", got)
	}
	applyPowerEffect(f, PwrOperateFactory, 1, w.GameTime+100)
	if got := usePower(w, owner, e, PwrOperateFactory, f); got != OK {
		t.Errorf("over its own level's effect: %d, want OK", got)
	}
	f.Effects = nil
	pc.Powers[PwrOperateFactory].Level = 2
	mustQueue(t, usePower(w, owner, e, PwrOperateFactory, f), "operate at level 2")
	w.Step()
	if f.Level != 1 || e.Store[ResourceOps] != 100 || f.Effects != nil {
		t.Errorf("level-2 operate on a level-1 factory: level %d, ops %d, effects %+v", f.Level, e.Store[ResourceOps], f.Effects)
	}
}

// A factory's level and effect and a controller's enabling survive a save.
func TestPowersRoundTrip(t *testing.T) {
	w, room, owner, _, e, f := factoryOperator(t)
	mustQueue(t, usePower(w, owner, e, PwrOperateFactory, f), "operate")
	w.Step()
	w2 := NewWorld()
	if err := w2.ImportState(w.ExportState()); err != nil {
		t.Fatal(err)
	}
	f2 := w2.getEntityLocked(f.ID)
	if eff := f2.powerEffect(PwrOperateFactory); f2.Level != 1 || eff == nil || eff.Level != 1 ||
		!w2.Rooms[room.Name].FindController().IsPowerEnabled {
		t.Errorf("after a round trip: factory %+v", f2)
	}
}

// A power creep saved with nothing in its store loads with no store map; GENERATE_OPS gives it
// one rather than writing to a nil map.
func TestGenerateOpsAfterLoadWithEmptyStore(t *testing.T) {
	w, _, owner, _, e := operator(t, true, PwrGenerateOps)
	clear(e.Store)
	w2 := NewWorld()
	if err := w2.ImportState(w.ExportState()); err != nil {
		t.Fatal(err)
	}
	e2 := w2.getEntityLocked(e.ID)
	if e2.Store != nil {
		t.Fatalf("the loaded power creep has store %v; the test needs a nil one", e2.Store)
	}
	mustQueue(t, usePower(w2, owner, e2, PwrGenerateOps, nil), "usePower after a load")
	w2.Step()
	if e2.Store[ResourceOps] != 1 {
		t.Errorf("ops %d after GENERATE_OPS, want 1", e2.Store[ResourceOps])
	}
}
