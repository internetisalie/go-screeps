package engine

import "testing"

// openRow finds n walkable, empty tiles in a row, so creeps can stand and step freely.
func openRow(t *testing.T, room *Room, user string, n int) (int, int) {
	t.Helper()
	for y := 5; y < 45; y++ {
		for x := 5; x < 45-n; x++ {
			ok := true
			for i := 0; i < n && ok; i++ {
				ok = room.IsWalkableFor(x+i, y, user, false)
			}
			if ok {
				return x, y
			}
		}
	}
	t.Fatal("no open row")
	return 0, 0
}

// Actions resolve at start-of-tick positions and movement comes after, as in processor.js:
// a creep that attacks and steps away in the same tick still lands its hit, and a target
// that steps out of range is still hit.
func TestActionsResolveBeforeMovement(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	x, y := openRow(t, room, user, 6)
	attacker := addTestCreep(w, room, user, "A1", x+1, y, []string{PartAttack, PartMove})
	target := addTestCreep(w, room, user, "T1", x+2, y, []string{PartMove, PartMove})
	shooter := addTestCreep(w, room, user, "S1", x+5, y, []string{PartRangedAttack, PartMove})
	queue := func(code int, what string) {
		t.Helper()
		if code != OK {
			t.Fatalf("%s: %d", what, code)
		}
	}
	queue(w.QueueCreepAction(user, AttackRequest{ActorID: attacker.ID, TargetID: target.ID}), "attack")
	queue(w.QueueMove(user, MoveRequest{ActorID: attacker.ID, Direction: Left}), "attacker move")
	queue(w.QueueMove(user, MoveRequest{ActorID: target.ID, Direction: Right}), "target move")
	// Range 3 at the start of the tick; the shooter retreats to range 5 (the target also moves).
	queue(w.QueueCreepAction(user, RangedAttackRequest{ActorID: shooter.ID, TargetID: target.ID}), "rangedAttack")
	queue(w.QueueMove(user, MoveRequest{ActorID: shooter.ID, Direction: Right}), "shooter move")
	w.Step()
	if attacker.X != x || target.X != x+3 || shooter.X != x+6 {
		t.Fatalf("moves did not land: attacker %d target %d shooter %d", attacker.X-x, target.X-x, shooter.X-x)
	}
	if want := target.HitsMax - AttackPower - RangedAttackPower; target.Hits != want {
		t.Fatalf("target hits %d, want %d (melee and ranged from start-of-tick range)", target.Hits, want)
	}
}

// harvestTileWithStepAway finds the first walkable tile (mx, my) beside src from which
// direction dir steps onto a walkable tile two away from src.
func harvestTileWithStepAway(t *testing.T, room *Room, user string, src *Entity) (mx, my, dir int) {
	t.Helper()
	for d := Top; d <= TopLeft && dir == 0; d++ {
		nx, ny := src.X+DirDX[d], src.Y+DirDY[d]
		if !room.IsWalkableFor(nx, ny, user, false) {
			continue
		}
		for away := Top; away <= TopLeft; away++ {
			ax, ay := nx+DirDX[away], ny+DirDY[away]
			if ChebyshevDist(ax, ay, src.X, src.Y) == 2 && room.IsWalkableFor(ax, ay, user, false) {
				mx, my, dir = nx, ny, away
				break
			}
		}
	}
	if dir == 0 {
		t.Fatal("no tile beside the source with a step away from it")
	}
	return mx, my, dir
}

// Harvest-then-move keeps the energy, and a drop lands on the tile the creep stood on.
func TestHarvestAndDropBeforeMovement(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	src := firstSource(t, room)
	mx, my, dir := harvestTileWithStepAway(t, room, user, src)
	miner := addTestCreep(w, room, user, "M1", mx, my, []string{PartWork, PartCarry, PartMove, PartMove})
	if code := w.QueueCreepAction(user, HarvestRequest{ActorID: miner.ID, TargetID: src.ID}); code != OK {
		t.Fatalf("harvest: %d", code)
	}
	if code := w.QueueMove(user, MoveRequest{ActorID: miner.ID, Direction: dir}); code != OK {
		t.Fatalf("move: %d", code)
	}
	w.Step()
	if miner.X == mx && miner.Y == my {
		t.Fatal("miner did not move")
	}
	if got := miner.UsedCapacity(ResourceEnergy); got != HarvestPower {
		t.Fatalf("harvest-then-move carried %d, want %d", got, HarvestPower)
	}

	at := [2]int{miner.X, miner.Y}
	if code := w.QueueCreepAction(user, DropRequest{ActorID: miner.ID, ResourceType: ResourceEnergy, Amount: HarvestPower}); code != OK {
		t.Fatalf("drop: %d", code)
	}
	back := (dir+3)%8 + 1 // the opposite direction, onto the tile beside the source
	if code := w.QueueMove(user, MoveRequest{ActorID: miner.ID, Direction: back}); code != OK {
		t.Fatalf("move: %d", code)
	}
	w.Step()
	if miner.X != mx || miner.Y != my {
		t.Fatal("miner did not step back")
	}
	// The pile decays by 1 in the same tick.
	if got := groundEnergyAt(room, at[0], at[1]); got != HarvestPower-1 {
		t.Fatalf("energy on the start tile = %d, want %d", got, HarvestPower-1)
	}
}
