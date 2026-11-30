package engine

import "testing"

// besideSource returns a walkable tile next to the source and a walkable tile next to that one.
func besideSource(t *testing.T, room *Room, user string, src *Entity) (mx, my, hx, hy int) {
	t.Helper()
	for d := Top; d <= TopLeft; d++ {
		mx, my = src.X+DirDX[d], src.Y+DirDY[d]
		if !room.IsWalkableFor(mx, my, user, false) {
			continue
		}
		for e := Top; e <= TopLeft; e++ {
			hx, hy = mx+DirDX[e], my+DirDY[e]
			if (hx != src.X || hy != src.Y) && room.IsWalkableFor(hx, hy, user, false) {
				return
			}
		}
	}
	t.Fatal("no free tiles beside the source")
	return
}

func mustQueue(t *testing.T, code int, what string) {
	t.Helper()
	if code != OK {
		t.Fatalf("%s: %d", what, code)
	}
}

// creepActions order: transfer runs before harvest whatever the call order, so a full miner
// that harvests and hands off keeps the new energy instead of dropping it.
func TestFullMinerTransfersBeforeHarvesting(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	src := firstSource(t, room)
	mx, my, hx, hy := besideSource(t, room, user, src)
	miner := addTestCreep(w, room, user, "M1", mx, my, []string{PartWork, PartCarry, PartMove})
	hauler := addTestCreep(w, room, user, "H1", hx, hy, []string{PartCarry, PartCarry, PartMove})
	miner.AddStore(ResourceEnergy, CarryCapacity)
	mustQueue(t, w.QueueCreepAction(user, HarvestRequest{ActorID: miner.ID, TargetID: src.ID}), "harvest")
	mustQueue(t, w.QueueCreepAction(user, TransferRequest{ActorID: miner.ID, TargetID: hauler.ID, ResourceType: ResourceEnergy}), "transfer")
	w.Step()
	if got := miner.UsedCapacity(ResourceEnergy); got != HarvestPower {
		t.Fatalf("miner energy %d, want %d", got, HarvestPower)
	}
	if got := hauler.UsedCapacity(ResourceEnergy); got != CarryCapacity {
		t.Fatalf("hauler energy %d, want %d", got, CarryCapacity)
	}
	if got := groundEnergyAt(room, mx, my); got != 0 {
		t.Fatalf("dropped %d energy, want 0", got)
	}
}

// Priorities: repair cancels build whatever the call order, heal cancels attack but not
// rangedAttack, and upgradeController runs alongside harvest.
func TestIntentPriorities(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	x, y := openRow(t, room, user, 6)
	worker := addTestCreep(w, room, user, "W1", x+1, y, []string{PartWork, PartCarry, PartMove})
	worker.AddStore(ResourceEnergy, CarryCapacity)
	wall := &Entity{ID: "wall_p", Type: StructureWall, Room: room.Name, X: x + 1, Y: y + 1, Hits: 100, HitsMax: StructureHitsMax[StructureWall]}
	room.Entities[wall.ID] = wall
	siteID, code := w.CreateConstructionSite(user, room.Name, x, y, StructureRoad)
	mustQueue(t, code, "site")
	site := room.Entities[siteID]
	mustQueue(t, w.QueueCreepAction(user, BuildRequest{ActorID: worker.ID, TargetID: siteID}), "build")
	mustQueue(t, w.QueueCreepAction(user, RepairRequest{ActorID: worker.ID, TargetID: wall.ID}), "repair")

	fighter := addTestCreep(w, room, user, "F1", x+3, y, []string{PartAttack, PartRangedAttack, PartHeal, PartMove})
	target := addTestCreep(w, room, user, "T1", x+4, y, []string{PartMove, PartMove})
	mustQueue(t, w.QueueCreepAction(user, AttackRequest{ActorID: fighter.ID, TargetID: target.ID}), "attack")
	mustQueue(t, w.QueueCreepAction(user, RangedAttackRequest{ActorID: fighter.ID, TargetID: target.ID}), "rangedAttack")
	mustQueue(t, w.QueueCreepAction(user, HealRequest{ActorID: fighter.ID, TargetID: fighter.ID}), "heal")

	src := firstSource(t, room)
	mx, my, _, _ := besideSource(t, room, user, src)
	upgrader := addTestCreep(w, room, user, "U1", mx, my, []string{PartWork, PartCarry, PartMove})
	upgrader.AddStore(ResourceEnergy, 10)
	ctrl := room.FindController()
	ctrl.X, ctrl.Y = mx, my+2 // within upgrade range 3
	if ctrl.X == src.X && ctrl.Y == src.Y {
		ctrl.Y = my - 2
	}
	mustQueue(t, w.QueueCreepAction(user, HarvestRequest{ActorID: upgrader.ID, TargetID: src.ID}), "harvest")
	mustQueue(t, w.QueueCreepAction(user, UpgradeControllerRequest{ActorID: upgrader.ID, TargetID: ctrl.ID}), "upgrade")
	progress := ctrl.Progress

	w.Step()
	if site.Progress != 0 || wall.Hits <= 100 {
		t.Fatalf("build+repair: site progress %d, wall hits %d; want repair only", site.Progress, wall.Hits)
	}
	if want := target.HitsMax - RangedAttackPower; target.Hits != want {
		t.Fatalf("attack+rangedAttack+heal: target hits %d, want %d (ranged only)", target.Hits, want)
	}
	if _, harvested := upgrader.ActionLog["harvest"]; ctrl.Progress == progress || !harvested {
		t.Fatalf("harvest+upgrade: progress %d->%d, actions %v; want both", progress, ctrl.Progress, upgrader.ActionLog)
	}
}

// towers/intents.js: heal beats repair beats attack, whatever the call order.
func TestTowerIntentPrecedence(t *testing.T) {
	w, room, user, spawn := setupTestRoom(t)
	claimTestController(room, user, 3)
	x, y := openRow(t, room, user, 4)
	tower := &Entity{
		ID: "tower_p", Type: StructureTower, Room: room.Name, X: x, Y: y, User: user, Hits: 3000, HitsMax: 3000,
		Store: map[string]int{ResourceEnergy: 1000}, StoreCapacityResource: map[string]int{ResourceEnergy: TowerCapacity},
	}
	room.Entities[tower.ID] = tower
	hurt := addTestCreep(w, room, user, "Hurt", x+2, y, []string{PartTough, PartMove})
	hurt.TakeDamage(150)
	enemy := addTestCreep(w, room, user, "Foe", x+3, y, []string{PartMove})
	spawn.Hits = spawn.HitsMax - 1000
	mustQueue(t, w.QueueTowerAction(user, TowerHealRequest{ActorID: tower.ID, TargetID: hurt.ID}), "heal")
	mustQueue(t, w.QueueTowerAction(user, TowerRepairRequest{ActorID: tower.ID, TargetID: spawn.ID}), "repair")
	mustQueue(t, w.QueueTowerAction(user, TowerAttackRequest{ActorID: tower.ID, TargetID: enemy.ID}), "attack")
	w.Step()
	if hurt.Hits != hurt.HitsMax || enemy.Hits != enemy.HitsMax || spawn.Hits != spawn.HitsMax-1000 {
		t.Fatalf("heal+repair+attack: hurt %d/%d, enemy %d, spawn %d; want heal only", hurt.Hits, hurt.HitsMax, enemy.Hits, spawn.Hits)
	}
}
