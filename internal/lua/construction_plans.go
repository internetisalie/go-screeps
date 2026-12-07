package lua

import (
	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// PlannedStructure is a tile in a colony's saved construction plan.
type PlannedStructure struct {
	Kind string
	X, Y int
}

// ConstructionPlans copies just the requested rooms' plans for a reader outside the VM.
// Reading Memory under stepMu keeps Lua tables confined to the bot runtime.
func (r *LocalRunner) ConstructionPlans(owners map[string]string) map[string][]PlannedStructure {
	if r.lockStep() != nil {
		return nil
	}
	defer r.stepMu.Unlock()
	plans := make(map[string][]PlannedStructure)
	for _, vm := range r.bots {
		rooms := nestedTable(vm.screepsMod, "Memory", "rooms")
		if rooms == nil {
			continue
		}
		for room, owner := range owners {
			if owner != vm.UserID {
				continue
			}
			mem := nestedTable(rooms, room)
			if mem == nil {
				continue
			}
			plans[room] = roomConstructionPlan(mem)
		}
	}
	return plans
}

func nestedTable(t *rt.Table, keys ...string) *rt.Table {
	for _, key := range keys {
		if t == nil {
			return nil
		}
		t, _ = tblGet(t, key).TryTable()
	}
	return t
}

func roomConstructionPlan(mem *rt.Table) []PlannedStructure {
	p := nestedTable(mem, "plan")
	if p == nil {
		p = nestedTable(mem, "raiderPlan")
	}
	if p == nil {
		return nil
	}
	var result []PlannedStructure
	for _, field := range []struct{ key, kind string }{{"roads", engine.StructureRoad}, {"ramparts", engine.StructureRampart}, {"extensions", engine.StructureExtension}, {"containers", engine.StructureContainer}, {"links", engine.StructureLink}, {"towers", engine.StructureTower}} {
		list := nestedTable(p, field.key)
		if list == nil {
			continue
		}
		n := min(int(list.Len()), engine.RoomSize*engine.RoomSize)
		for i := 1; i <= n; i++ {
			pt, _ := tblGetInt(list, i).TryTable()
			result = appendPlanTile(result, field.kind, pt)
		}
	}
	return appendPlanTile(result, engine.StructureStorage, nestedTable(p, "storage"))
}

func appendPlanTile(plan []PlannedStructure, kind string, pt *rt.Table) []PlannedStructure {
	if pt == nil {
		return plan
	}
	x, xok := asInt(tblGet(pt, "x"))
	y, yok := asInt(tblGet(pt, "y"))
	if xok && yok && engine.InBounds(x, y) {
		return append(plan, PlannedStructure{kind, x, y})
	}
	return plan
}
