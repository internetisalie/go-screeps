package engine

import (
	"encoding/json"
	"testing"

	"go-screeps/internal/screeps"
)

func coreFixture(t *testing.T) (*World, *Room, *Entity) {
	t.Helper()
	w := NewWorld()
	room, err := w.AddFixtureRoom("W5N5", FixtureRoom{Controller: &[2]int{25, 25}})
	if err != nil {
		t.Fatal(err)
	}
	return w, room, room.FindController()
}

func addCore(room *Room) *Entity {
	core := &Entity{
		ID: "core", Type: StructureInvaderCore, Room: room.Name, X: 10, Y: 10, User: InvaderUserID,
		Hits: InvaderCoreHits, HitsMax: InvaderCoreHits, Level: 1, StrongholdID: "sh1", Core: &CoreInfo{},
	}
	room.Entities[core.ID] = core
	return core
}

func ruinsIn(room *Room) []*Entity {
	var out []*Entity
	for _, e := range room.Entities {
		if e.Type == TypeRuin {
			out = append(out, e)
		}
	}
	return out
}

// place puts one of Alice's creeps in W5N5.
func place(t *testing.T, w *World, name string, x, y int, body ...string) *Entity {
	t.Helper()
	c, err := w.PlaceCreep("Alice", "W5N5", name, x, y, body)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// coreAI queues the core actions it is given, once, through NPCView.CoreDo, in place of the
// stronghold AI (World.corePretick).
type coreAI struct {
	actions []CoreAction
	codes   []int
}

func (*coreAI) User() string { return InvaderUserID }

func (c *coreAI) Tick(v *NPCView) {
	for _, a := range c.actions {
		c.codes = append(c.codes, v.CoreDo(a))
	}
	c.actions = nil
}

// structures/_destroy.js: a structure destroyed by damage leaves a ruin with its store for
// RUIN_DECAY ticks, which drops the store when it goes; one that decays away leaves none.
func TestRuinFromDestroyedStructure(t *testing.T) {
	w, room, _ := coreFixture(t)
	box := &Entity{
		ID: "box", Type: StructureContainer, Room: room.Name, X: 10, Y: 10, User: "", Hits: 30, HitsMax: 250000,
		StoreCapacity: ContainerCapacity, Store: map[string]int{ResourceEnergy: 70, "H": 5},
	}
	room.Entities[box.ID] = box
	a := place(t, w, "A", 10, 11, PartAttack, PartMove)
	if code := w.QueueCreepAction(a.User, AttackRequest{ActorID: a.ID, TargetID: box.ID}); code != OK {
		t.Fatal(code)
	}
	w.Step()
	if room.Entities[box.ID] != nil {
		t.Fatal("container survived")
	}
	r := checkNewRuin(t, w, room)
	checkRuinWithdraw(t, w, a, r)
	checkRuinDecay(t, w, room, r)
}

func checkNewRuin(t *testing.T, w *World, room *Room) *Entity {
	t.Helper()
	ruins := ruinsIn(room)
	if len(ruins) != 1 {
		t.Fatalf("%d ruins, want 1", len(ruins))
	}
	r := ruins[0]
	now := w.GameTime - 1
	if r.X != 10 || r.Y != 10 || r.DestroyTime != now || r.DecayTime != now+RuinDecay {
		t.Errorf("ruin at %d,%d destroyed %d decays %d; want 10,10, %d, %d", r.X, r.Y, r.DestroyTime, r.DecayTime, now, now+RuinDecay)
	}
	if r.Ruin == nil || r.Ruin.ID != "box" || r.Ruin.Type != StructureContainer || r.Ruin.HitsMax != 250000 {
		t.Errorf("ruin structure %+v", r.Ruin)
	}
	if r.Store[ResourceEnergy] != 70 || r.Store["H"] != 5 {
		t.Errorf("ruin store %v", r.Store)
	}
	if r.IsObstacle("Alice") {
		t.Error("a ruin blocks movement")
	}
	return r
}

func checkRuinWithdraw(t *testing.T, w *World, a, r *Entity) {
	t.Helper()
	// Withdraw: a resource the ruin does not hold is ERR_INVALID_TARGET (no capacity for it).
	if code := w.QueueCreepAction(a.User, WithdrawRequest{ActorID: a.ID, TargetID: r.ID, ResourceType: "O"}); code != ErrInvalidTarget {
		t.Errorf("withdraw O from a ruin: %d, want ERR_INVALID_TARGET", code)
	}
	c := place(t, w, "C", 11, 11, PartCarry, PartMove)
	if code := w.QueueCreepAction(c.User, WithdrawRequest{ActorID: c.ID, TargetID: r.ID, ResourceType: ResourceEnergy, Amount: 20}); code != OK {
		t.Fatalf("withdraw from a ruin: %d", code)
	}
	w.Step()
	if c.Store[ResourceEnergy] != 20 || r.Store[ResourceEnergy] != 50 {
		t.Errorf("after withdraw creep %v ruin %v", c.Store, r.Store)
	}
}

func checkRuinDecay(t *testing.T, w *World, room *Room, r *Entity) {
	t.Helper()
	// ruins/tick.js: gone, store dropped, when gameTime >= decayTime-1.
	for w.GameTime < r.DecayTime-1 {
		w.Step()
	}
	if room.Entities[r.ID] == nil {
		t.Fatal("ruin gone a tick early")
	}
	w.Step()
	if room.Entities[r.ID] != nil {
		t.Fatal("ruin outlived its decay time")
	}
	dropped := map[string]int{}
	for _, e := range room.Entities {
		if e.Type == TypeResource && e.X == 10 && e.Y == 10 {
			dropped[e.ResourceType] = e.Amount
		}
	}
	if dropped[ResourceEnergy] == 0 || dropped["H"] == 0 {
		t.Errorf("ruin dropped %v", dropped)
	}
}

// A road worn away leaves no ruin.
func TestDecayLeavesNoRuin(t *testing.T) {
	w, room, _ := coreFixture(t)
	road := &Entity{ID: "road", Type: StructureRoad, Room: room.Name, X: 30, Y: 30, Hits: 1, HitsMax: 5000, NextDecayTime: w.GameTime + 1}
	room.Entities[road.ID] = road
	w.Step()
	if room.Entities[road.ID] != nil || len(ruinsIn(room)) != 0 {
		t.Errorf("decayed road: still there %v, ruins %d", room.Entities[road.ID] != nil, len(ruinsIn(room)))
	}
}

// A ruin lasts at least until its structure's collapse timer would have run out.
func TestRuinKeepsCollapseTime(t *testing.T) {
	w, room, _ := coreFixture(t)
	wall := &Entity{ID: "w", Type: StructureTower, Room: room.Name, X: 10, Y: 10, User: InvaderUserID, Hits: 10, HitsMax: 3000}
	wall.SetEffect(EffectCollapseTimer, w.GameTime+2000, 2000)
	room.Entities[wall.ID] = wall
	a := place(t, w, "A", 10, 11, PartAttack, PartMove)
	w.QueueCreepAction(a.User, AttackRequest{ActorID: a.ID, TargetID: wall.ID})
	w.Step()
	ruins := ruinsIn(room)
	if len(ruins) != 1 || ruins[0].DecayTime != wall.EffectEnd(EffectCollapseTimer) {
		t.Fatalf("ruins %d, decay %d; want one decaying at %d", len(ruins), ruins[0].DecayTime, wall.EffectEnd(EffectCollapseTimer))
	}
}

// Invulnerability: the game API refuses attack, rangedAttack, dismantle and attackController
// on the target; _damage.js spares walls and ramparts; rangedMassAttack skips it.
func TestInvulnerability(t *testing.T) {
	w, room, ctrl := coreFixture(t)
	ramp := &Entity{ID: "ramp", Type: StructureRampart, Room: room.Name, X: 10, Y: 10, User: InvaderUserID, Hits: 1000, HitsMax: 1000}
	ramp.SetEffect(EffectInvulnerability, w.GameTime+3, 3)
	room.Entities[ramp.ID] = ramp
	a := place(t, w, "A", 10, 11, PartAttack, PartRangedAttack, PartWork, PartMove)
	for _, r := range []CreepAction{
		AttackRequest{ActorID: a.ID, TargetID: ramp.ID},
		RangedAttackRequest{ActorID: a.ID, TargetID: ramp.ID},
		DismantleRequest{ActorID: a.ID, TargetID: ramp.ID},
	} {
		if code := w.QueueCreepAction(a.User, r); code != ErrInvalidTarget {
			t.Errorf("%T on an invulnerable rampart: %d, want ERR_INVALID_TARGET", r, code)
		}
	}
	// Mass attack is queued, but skips the rampart and an invulnerable tower; it still hits a
	// tower without the effect.
	shielded := &Entity{ID: "t1", Type: StructureTower, Room: room.Name, X: 11, Y: 12, User: InvaderUserID, Hits: 3000, HitsMax: 3000}
	shielded.SetEffect(EffectInvulnerability, w.GameTime+3, 3)
	open := &Entity{ID: "t2", Type: StructureTower, Room: room.Name, X: 9, Y: 12, User: InvaderUserID, Hits: 3000, HitsMax: 3000}
	room.Entities[shielded.ID], room.Entities[open.ID] = shielded, open
	if code := w.QueueCreepAction(a.User, RangedMassAttackRequest{ActorID: a.ID}); code != OK {
		t.Fatal(code)
	}
	w.Step()
	if ramp.Hits != 1000 || shielded.Hits != 3000 {
		t.Errorf("invulnerable targets took mass attack damage: rampart %d, tower %d", ramp.Hits, shielded.Hits)
	}
	if open.Hits == 3000 {
		t.Error("mass attack missed the tower without the effect")
	}
	delete(room.Entities, shielded.ID)
	delete(room.Entities, open.ID)

	// A tower's shot reaches _damage.js, which spares the wall or rampart.
	tower := &Entity{
		ID: "tw", Type: StructureTower, Room: room.Name, X: 12, Y: 12, User: "", Hits: 3000, HitsMax: 3000,
		StoreCapacityResource: map[string]int{ResourceEnergy: TowerCapacity}, Store: map[string]int{ResourceEnergy: 500},
	}
	deltas := newCombatDeltas(w)
	TowerAttackRequest{ActorID: tower.ID, TargetID: ramp.ID}.applyTower(w, room, tower, ramp, deltas)
	if ramp.Hits != 1000 {
		t.Errorf("invulnerable rampart took tower damage: %d", ramp.Hits)
	}
	// Other structures still take it.
	box := &Entity{ID: "box", Type: StructureContainer, Room: room.Name, X: 11, Y: 12, Hits: 5000, HitsMax: 5000}
	box.SetEffect(EffectInvulnerability, w.GameTime+3, 3)
	room.Entities[box.ID] = box
	deltas.addDamage(box, 100)
	if box.Hits != 4900 {
		t.Errorf("invulnerable container took %d, want 100 (only walls and ramparts are spared)", 5000-box.Hits)
	}
	// dismantle.js: no energy back from an invulnerable target (10 WORK would earn 2).
	d := place(t, w, "D", 12, 13, PartWork, PartWork, PartWork, PartWork, PartWork,
		PartWork, PartWork, PartWork, PartWork, PartWork, PartCarry, PartMove)
	DismantleRequest{ActorID: d.ID, TargetID: box.ID}.apply(creepContext{w, room, d, deltas})
	if box.Hits != 4900-10*DismantlePower {
		t.Fatalf("dismantle did not reach the container: %d hits", box.Hits)
	}
	if d.Store[ResourceEnergy] != 0 {
		t.Errorf("dismantling an invulnerable target paid %d energy", d.Store[ResourceEnergy])
	}

	// Once the effect has run out, the API lets the attack through.
	for ramp.EffectEnd(EffectInvulnerability) > w.GameTime {
		w.Step()
	}
	if code := w.QueueCreepAction(a.User, AttackRequest{ActorID: a.ID, TargetID: ramp.ID}); code != OK {
		t.Errorf("attack after the effect ran out: %d", code)
	}

	// attackController on an invulnerable controller.
	ctrl.User, ctrl.Level, ctrl.DowngradeTime = InvaderUserID, 8, w.GameTime+5000
	ctrl.SetEffect(EffectInvulnerability, w.GameTime+100, 100)
	cl := place(t, w, "CL", 25, 26, PartClaim, PartMove)
	if code := w.QueueCreepAction(cl.User, AttackControllerRequest{ActorID: cl.ID, TargetID: ctrl.ID}); code != ErrInvalidTarget {
		t.Errorf("attackController on an invulnerable controller: %d", code)
	}
	before := ctrl.DowngradeTime
	AttackControllerRequest{ActorID: cl.ID, TargetID: ctrl.ID}.apply(creepContext{w, room, cl, deltas})
	if ctrl.DowngradeTime != before {
		t.Error("the processor's attackController hit an invulnerable controller")
	}
}

// An invader core can't be dismantled (it has no CONSTRUCTION_COST); destroyed, it resets its
// room's controller and leaves a ruin.
func TestInvaderCoreDestroyed(t *testing.T) {
	w, room, ctrl := coreFixture(t)
	core := addCore(room)
	core.Hits = 30
	ctrl.User, ctrl.Level, ctrl.DowngradeTime = InvaderUserID, 8, w.GameTime+5000
	ctrl.SetEffect(EffectInvulnerability, w.GameTime+5000, 5000)
	a := place(t, w, "A", 10, 11, PartAttack, PartWork, PartMove)
	if code := w.QueueCreepAction(a.User, DismantleRequest{ActorID: a.ID, TargetID: core.ID}); code != ErrInvalidTarget {
		t.Errorf("dismantle a core: %d, want ERR_INVALID_TARGET", code)
	}
	if code := w.QueueCreepAction(a.User, AttackRequest{ActorID: a.ID, TargetID: core.ID}); code != OK {
		t.Fatal(code)
	}
	w.Step()
	if room.Entities[core.ID] != nil {
		t.Fatal("core survived")
	}
	if ctrl.User != "" || ctrl.Level != 0 || ctrl.DowngradeTime != 0 || ctrl.Effects != nil {
		t.Errorf("controller not reset: user %q level %d downgrade %d effects %v", ctrl.User, ctrl.Level, ctrl.DowngradeTime, ctrl.Effects)
	}
	ruins := ruinsIn(room)
	if len(ruins) != 1 || ruins[0].Ruin.Type != StructureInvaderCore || ruins[0].Ruin.User != InvaderUserID {
		t.Fatalf("ruins %v", ruins)
	}
}

// processor.js removes whatever's collapse timer has run out, leaving no ruin; a core's
// collapse also resets the controller (invader-core/tick.js).
func TestCollapseTimer(t *testing.T) {
	w, room, ctrl := coreFixture(t)
	core := addCore(room)
	ctrl.User, ctrl.Level = InvaderUserID, 8
	end := w.GameTime + 3
	core.SetEffect(EffectCollapseTimer, end, StrongholdDecayTicks)
	ramp := &Entity{ID: "ramp", Type: StructureRampart, Room: room.Name, X: 10, Y: 10, User: InvaderUserID, Hits: 1000, HitsMax: 1000}
	ramp.SetEffect(EffectCollapseTimer, end, StrongholdDecayTicks)
	room.Entities[ramp.ID] = ramp
	for w.GameTime-1 < end-1 {
		w.Step()
	}
	if room.Entities[core.ID] == nil || room.Entities[ramp.ID] == nil || ctrl.User == "" {
		t.Fatal("collapsed a tick early")
	}
	w.Step() // gameTime == endTime
	if room.Entities[core.ID] != nil || room.Entities[ramp.ID] != nil {
		t.Fatal("collapse timer ran out and the structures stayed")
	}
	if ctrl.User != "" || ctrl.Level != 0 {
		t.Errorf("controller not reset: %q %d", ctrl.User, ctrl.Level)
	}
	if n := len(ruinsIn(room)); n != 0 {
		t.Errorf("collapse left %d ruins", n)
	}
}

// The core's reserveController: +INVADER_CORE_CONTROLLER_POWER a tick from gameTime+1, and
// nothing once that would pass CONTROLLER_RESERVE_MAX.
func TestCoreReserveController(t *testing.T) {
	w, room, ctrl := coreFixture(t)
	core := addCore(room)
	ai := &coreAI{}
	w.corePretick = func(v *NPCView, _ *Entity) { ai.Tick(v) }
	ai.actions = []CoreAction{CoreReserveControllerRequest{CoreID: core.ID, TargetID: ctrl.ID}}
	w.Step()
	if ai.codes[0] != OK {
		t.Fatal(ai.codes)
	}
	now := w.GameTime - 1
	if ctrl.ReservationUser != InvaderUserID || ctrl.ReservationEndTime != now+1+InvaderCoreControllerPower {
		t.Fatalf("reservation %q until %d, want %q until %d", ctrl.ReservationUser, ctrl.ReservationEndTime, InvaderUserID, now+1+InvaderCoreControllerPower)
	}
	if core.ActionLog["reserveController"] == (ActionTarget{}) {
		t.Error("no reserveController action logged")
	}
	ai.actions = []CoreAction{CoreReserveControllerRequest{CoreID: core.ID, TargetID: ctrl.ID}}
	w.Step()
	if want := now + 1 + 2*InvaderCoreControllerPower; ctrl.ReservationEndTime != want {
		t.Errorf("second reserve: until %d, want %d", ctrl.ReservationEndTime, want)
	}
	// Up to the cap it reserves; past it the reservation stays as it is (no clamping).
	ctrl.ReservationEndTime = w.GameTime + ControllerReserveMax - 2 // gameTime+MAX-2 next tick
	ai.actions = []CoreAction{CoreReserveControllerRequest{CoreID: core.ID, TargetID: ctrl.ID}}
	w.Step()
	if want := w.GameTime - 1 + ControllerReserveMax; ctrl.ReservationEndTime != want {
		t.Errorf("to the cap: until %d, want %d", ctrl.ReservationEndTime, want)
	}
	end0 := w.GameTime + ControllerReserveMax - 1
	ctrl.ReservationEndTime = end0
	ai.actions = []CoreAction{CoreReserveControllerRequest{CoreID: core.ID, TargetID: ctrl.ID}}
	w.Step()
	if ctrl.ReservationEndTime != end0 {
		t.Errorf("past the cap: until %d, want it left at %d", ctrl.ReservationEndTime, end0)
	}
	// Another user's reservation stops it.
	ctrl.ReservationUser = "u9"
	end := ctrl.ReservationEndTime
	ai.actions = []CoreAction{CoreReserveControllerRequest{CoreID: core.ID, TargetID: ctrl.ID}}
	w.Step()
	if ctrl.ReservationUser != "u9" || ctrl.ReservationEndTime != end {
		t.Error("core reserved over another user's reservation")
	}
}

// The core's attackController takes INVADER_CORE_CONTROLLER_POWER off a reservation, or
// that times CONTROLLER_CLAIM_DOWNGRADE off an owner's downgrade timer and blocks upgrades.
func TestCoreAttackController(t *testing.T) {
	w, room, ctrl := coreFixture(t)
	core := addCore(room)
	ai := &coreAI{}
	w.corePretick = func(v *NPCView, _ *Entity) { ai.Tick(v) }
	ctrl.ReservationUser, ctrl.ReservationEndTime = "u9", w.GameTime+1000
	ai.actions = []CoreAction{CoreAttackControllerRequest{CoreID: core.ID, TargetID: ctrl.ID}}
	w.Step()
	if want := w.GameTime - 1 + 1000 - InvaderCoreControllerPower; ctrl.ReservationEndTime != want {
		t.Errorf("reservation until %d, want %d", ctrl.ReservationEndTime, want)
	}
	ctrl.ReservationUser, ctrl.ReservationEndTime = "", 0
	ctrl.User, ctrl.Level, ctrl.DowngradeTime = "u9", 3, w.GameTime+10000
	before := ctrl.DowngradeTime
	ai.actions = []CoreAction{CoreAttackControllerRequest{CoreID: core.ID, TargetID: ctrl.ID}}
	w.Step()
	if want := before - InvaderCoreControllerPower*ControllerClaimDowngrade; ctrl.DowngradeTime != want {
		t.Errorf("downgrade at %d, want %d", ctrl.DowngradeTime, want)
	}
	if ctrl.UpgradeBlocked != w.GameTime+ControllerAttackBlockedUpgrade {
		t.Errorf("upgradeBlocked %d", ctrl.UpgradeBlocked)
	}
	// Blocked upgrades also block the next attack.
	before = ctrl.DowngradeTime
	ai.actions = []CoreAction{CoreAttackControllerRequest{CoreID: core.ID, TargetID: ctrl.ID}}
	w.Step()
	if ctrl.DowngradeTime != before {
		t.Error("attacked a controller with upgrades blocked")
	}
}

// The core's upgradeController keeps its own controller invulnerable and from downgrading
// for INVADER_CORE_CONTROLLER_DOWNGRADE ticks; controllers/tick.js leaves user 2's alone.
func TestCoreUpgradeController(t *testing.T) {
	w, room, ctrl := coreFixture(t)
	core := addCore(room)
	ai := &coreAI{}
	w.corePretick = func(v *NPCView, _ *Entity) { ai.Tick(v) }
	ctrl.User, ctrl.Level, ctrl.DowngradeTime = InvaderUserID, 8, w.GameTime+10
	ai.actions = []CoreAction{CoreUpgradeControllerRequest{CoreID: core.ID, TargetID: ctrl.ID}}
	w.Step()
	want := w.GameTime - 1 + InvaderCoreControllerDowngrade
	if ctrl.DowngradeTime != want || ctrl.EffectEnd(EffectInvulnerability) != want {
		t.Errorf("downgrade %d, invulnerable until %d; want both %d", ctrl.DowngradeTime, ctrl.EffectEnd(EffectInvulnerability), want)
	}
	if len(ctrl.Effects) != 1 || ctrl.Effects[0].Duration != InvaderCoreControllerDowngrade {
		t.Errorf("effects %v", ctrl.Effects)
	}
	ai.actions = []CoreAction{CoreUpgradeControllerRequest{CoreID: core.ID, TargetID: ctrl.ID}}
	w.Step()
	if len(ctrl.Effects) != 1 || ctrl.EffectEnd(EffectInvulnerability) != want+1 {
		t.Errorf("renewed effects %v, want one ending %d", ctrl.Effects, want+1)
	}
	// Left alone past its downgrade time, user 2's controller keeps its level.
	ctrl.DowngradeTime = w.GameTime
	for range 3 {
		w.Step()
	}
	if ctrl.Level != 8 || ctrl.User != InvaderUserID {
		t.Errorf("core controller downgraded: %q %d", ctrl.User, ctrl.Level)
	}
	// Upgrades blocked: nothing.
	ctrl.UpgradeBlocked = w.GameTime + 10
	end := ctrl.EffectEnd(EffectInvulnerability)
	ai.actions = []CoreAction{CoreUpgradeControllerRequest{CoreID: core.ID, TargetID: ctrl.ID}}
	w.Step()
	if ctrl.EffectEnd(EffectInvulnerability) != end {
		t.Error("core upgraded a controller with upgrades blocked")
	}
	ctrl.UpgradeBlocked = 0
	// Not its own controller: nothing.
	ctrl.User = "u9"
	ctrl.Effects = nil
	ai.actions = []CoreAction{CoreUpgradeControllerRequest{CoreID: core.ID, TargetID: ctrl.ID}}
	w.Step()
	if ctrl.Effects != nil {
		t.Error("core upgraded another user's controller")
	}
}

// The core's transfer gives energy it never spends to a tower or creep, up to its room.
func TestCoreTransfer(t *testing.T) {
	w, room, _ := coreFixture(t)
	core := addCore(room)
	ai := &coreAI{}
	w.corePretick = func(v *NPCView, _ *Entity) { ai.Tick(v) }
	tower := &Entity{
		ID: "tw", Type: StructureTower, Room: room.Name, X: 12, Y: 12, User: InvaderUserID, Hits: 3000, HitsMax: 3000,
		StoreCapacityResource: map[string]int{ResourceEnergy: TowerCapacity}, Store: map[string]int{ResourceEnergy: 900},
	}
	room.Entities[tower.ID] = tower
	c := place(t, w, "C", 30, 30, PartCarry, PartMove)
	box := &Entity{ID: "box", Type: StructureContainer, Room: room.Name, X: 13, Y: 13, Hits: 5000, HitsMax: 5000, StoreCapacity: ContainerCapacity}
	room.Entities[box.ID] = box
	ai.actions = []CoreAction{
		CoreTransferRequest{CoreID: core.ID, TargetID: tower.ID, Amount: 500},
		CoreTransferRequest{CoreID: core.ID, TargetID: c.ID, Amount: 30}, // replaces the first
	}
	w.Step()
	if tower.Store[ResourceEnergy] != 900 || c.Store[ResourceEnergy] != 30 {
		t.Errorf("tower %d creep %d: the later transfer should replace the earlier", tower.Store[ResourceEnergy], c.Store[ResourceEnergy])
	}
	ai.actions = []CoreAction{CoreTransferRequest{CoreID: core.ID, TargetID: tower.ID, Amount: 500}}
	w.Step()
	if tower.Store[ResourceEnergy] != TowerCapacity {
		t.Errorf("tower %d, want filled to %d", tower.Store[ResourceEnergy], TowerCapacity)
	}
	if ev := room.events; len(ev) != 1 || ev[0].Event != EventTransfer || ev[0].Data["amount"] != TowerCapacity-900 {
		t.Errorf("transfer events %v, want one of %d", ev, TowerCapacity-900)
	}
	ai.actions = []CoreAction{CoreTransferRequest{CoreID: core.ID, TargetID: box.ID, Amount: 50}}
	w.Step()
	if box.Store[ResourceEnergy] != 0 {
		t.Error("core transferred into a container")
	}
	if len(core.Store) != 0 {
		t.Errorf("core store %v", core.Store)
	}
	// CoreDo refuses what is not this user's core.
	ai.actions = []CoreAction{CoreTransferRequest{CoreID: tower.ID, TargetID: c.ID, Amount: 1}}
	ai.codes = nil
	w.Step()
	if ai.codes[0] != ErrInvalidTarget {
		t.Errorf("CoreDo on a tower: %d", ai.codes[0])
	}
}

// Effects, ruins and cores survive a save and show in snapshots.
func TestCoreRuinEffectsPersist(t *testing.T) {
	w, room, ctrl := coreFixture(t)
	core := addCore(room)
	core.Core.DeployTime = 1234
	core.SetEffect(EffectInvulnerability, 1234, 5000)
	room.Entities["r1"] = &Entity{
		ID: "r1", Type: TypeRuin, Room: room.Name, X: 3, Y: 3, Ruin: &RuinInfo{ID: "s", Type: StructureSpawn, HitsMax: 5000, User: "u1"},
		DestroyTime: 7, DecayTime: 507, Store: map[string]int{ResourceEnergy: 9},
	}
	ctrl.SetEffect(EffectInvulnerability, 99, 5000)
	data, err := json.Marshal(w.ExportState())
	if err != nil {
		t.Fatal(err)
	}
	var st WorldState
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatal(err)
	}
	w2 := NewWorld()
	if err := w2.ImportState(st); err != nil {
		t.Fatal(err)
	}
	checkPersisted(t, w2.Rooms[room.Name], room)
	checkSnapshot(t, w.Snapshot(room.Name))
}

func checkPersisted(t *testing.T, r2, room *Room) {
	t.Helper()
	c2, ruin := r2.Entities["core"], r2.Entities["r1"]
	if c2 == nil || c2.Core == nil || c2.Core.DeployTime != 1234 || c2.StrongholdID != "sh1" || c2.EffectEnd(EffectInvulnerability) != 1234 || c2.Level != 1 {
		t.Errorf("core %+v", c2)
	}
	if ruin == nil || *ruin.Ruin != *room.Entities["r1"].Ruin || ruin.DestroyTime != 7 || ruin.DecayTime != 507 || ruin.Store[ResourceEnergy] != 9 {
		t.Errorf("ruin %+v", ruin)
	}
	if r2.FindController().EffectEnd(EffectInvulnerability) != 99 {
		t.Error("controller effects lost")
	}
}

func checkSnapshot(t *testing.T, snap screeps.RoomSnapshot) {
	t.Helper()
	for _, o := range snap.Objects {
		switch o.ID {
		case "core":
			if o.Raw["deployTime"] != float64(1234) || o.Raw["level"] != float64(1) || o.Raw["effects"] == nil {
				t.Errorf("core snapshot %v", o.Raw)
			}
		case "r1":
			st, _ := o.Raw["structure"].(map[string]any)
			if st["type"] != StructureSpawn || st["user"] != "u1" || o.Raw["destroyTime"] != float64(7) || o.Raw["decayTime"] != float64(507) {
				t.Errorf("ruin snapshot %v", o.Raw)
			}
		}
	}
}
