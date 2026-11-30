package engine

import "sort"

// Structures beyond what the controller's level allows stop working, as after
// a downgrade. Two rules decide which, as in the reference:
//
//   - structureActive (utils.js checkStructureAgainstController) for links,
//     towers, Structure.isActive and spawning a creep;
//   - Entity.Off (processor/intents/_calc_spawns.js), computed for spawns and
//     extensions at the start of each tick, for room energy and which
//     structures a spawn draws from.
//
// Both keep the ones nearest the controller (Chebyshev distance, ties by ID).

// structureActive reports whether e works under its room's controller.
// Unowned structures, and types the controller does not limit, always do.
func structureActive(room *Room, e *Entity) bool {
	if e.User == "" {
		return true
	}
	limits, ok := ControllerStructures[e.Type]
	if !ok {
		return true
	}
	ctrl := room.FindController()
	if ctrl == nil || ctrl.Level < 1 || ctrl.User != e.User {
		return false
	}
	allowed := limits[ctrl.Level]
	if allowed == 0 {
		return false
	}
	if limits[8] == 1 {
		return true
	}
	return nearerSameKind(room, e, ctrl) < allowed
}

// nearerSameKind counts e's owner's structures of e's type that are nearer
// the controller than e (ties by ID).
func nearerSameKind(room *Room, e, ctrl *Entity) int {
	dist := ChebyshevDist(e.X, e.Y, ctrl.X, ctrl.Y)
	n := 0
	for _, o := range room.Entities {
		if o == e || o.Type != e.Type || o.User != e.User {
			continue
		}
		od := ChebyshevDist(o.X, o.Y, ctrl.X, ctrl.Y)
		if od < dist || (od == dist && o.ID < e.ID) {
			n++
		}
	}
	return n
}

// StructureActive is Structure.isActive for the object with this ID.
func (w *World) StructureActive(id string) bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	e := w.getEntityLocked(id)
	if e == nil {
		return false
	}
	if _, limited := ControllerStructures[e.Type]; !limited || e.User == "" {
		return true
	}
	room := w.Rooms[e.Room]
	return room != nil && structureActive(room, e)
}

// updateOffFlags follows _calc_spawns.js: when a room holds more spawns (or
// extensions) than its controller's level allows, those beyond the allowance,
// counting from the controller, are off. Every user's are counted.
func updateOffFlags(room *Room) {
	ctrl := room.FindController()
	var spawns, exts []*Entity
	for _, e := range room.Entities {
		switch e.Type {
		case StructureSpawn:
			spawns = append(spawns, e)
		case StructureExtension:
			exts = append(exts, e)
		}
	}
	setOff(spawns, ctrl, StructureSpawn)
	setOff(exts, ctrl, StructureExtension)
}

func setOff(list []*Entity, ctrl *Entity, typ string) {
	level := 0
	if ctrl != nil {
		level = ctrl.Level
	}
	allowed := ControllerStructures[typ][level]
	if ctrl == nil || len(list) <= allowed {
		for _, e := range list {
			e.Off = false
		}
		return
	}
	sort.Slice(list, func(i, j int) bool {
		di := ChebyshevDist(list[i].X, list[i].Y, ctrl.X, ctrl.Y)
		dj := ChebyshevDist(list[j].X, list[j].Y, ctrl.X, ctrl.Y)
		if di != dj {
			return di < dj
		}
		return list[i].ID < list[j].ID
	})
	for i, e := range list {
		e.Off = i >= allowed
	}
}

// roadTerrainRatio is the multiplier a road's construction cost, hits and
// decay take from its tile: CONSTRUCTION_COST_ROAD_SWAMP_RATIO on swamp,
// CONSTRUCTION_COST_ROAD_WALL_RATIO on a wall (a tunnel).
func roadTerrainRatio(room *Room, x, y int) int {
	switch room.TerrainAt(x, y) {
	case TerrainMaskSwamp:
		return ConstructionCostRoadSwampRatio
	case TerrainMaskWall:
		return ConstructionCostRoadWallRatio
	}
	return 1
}
