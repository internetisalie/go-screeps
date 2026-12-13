package engine

import "sort"

// A room at rest is one whose tick changes nothing: it holds only sources full at the capacity
// its controller gives them, minerals not mined out, an unowned and unreserved controller, and
// constructed walls, none under an effect. Most of a generated world is at rest until a bot
// reaches it, so World.Step runs its per-room phases over the rooms that are not
// (activeRooms), and the tick costs what the rooms in play cost.

// roomAtRest reports whether room's tick would change nothing.
func roomAtRest(room *Room) bool {
	var ctrl *Entity
	var sources []*Entity
	for _, e := range room.Entities {
		if !entityAtRest(e) {
			return false
		}
		switch e.Type {
		case StructureController:
			ctrl = e
		case TypeSource:
			sources = append(sources, e)
		}
	}
	// tickSource sets a source's capacity from the room's controller every tick.
	capacity := SourceEnergyKeeperCapacity
	if ctrl != nil {
		capacity = SourceEnergyNeutralCapacity
	}
	for _, s := range sources {
		if s.EnergyCapacity != capacity {
			return false
		}
	}
	return true
}

// entityAtRest reports whether e is of a kind a room at rest may hold, in a state its tick leaves
// alone; a source's capacity is roomAtRest's to check.
func entityAtRest(e *Entity) bool {
	if len(e.Effects) > 0 {
		return false
	}
	switch e.Type {
	case StructureController:
		return e.User == "" && e.ReservationUser == "" && e.upgraded == 0 && e.upgradeBlockedNext == 0
	case TypeSource:
		return e.Energy == e.EnergyCapacity && e.NextRegenerationTime == 0
	case TypeMineral:
		return e.MineralAmount > 0
	case StructureWall:
		return e.Hits > 0
	}
	return false
}

// sortedRoomNamesLocked is every room's name in order, kept until the world gains a room or
// loads a save. Callers must not change it.
func (w *World) sortedRoomNamesLocked() []string {
	if len(w.roomOrder) != len(w.Rooms) {
		w.roomOrder = w.roomOrder[:0]
		for name := range w.Rooms {
			w.roomOrder = append(w.roomOrder, name)
		}
		sort.Strings(w.roomOrder)
		w.npcMarket = nil
	}
	return w.roomOrder
}

// activeRooms is the rooms of names, in order, that are not at rest; at says which were at rest,
// aligned with names.
func activeRooms(names []string, at []bool) []string {
	out := make([]string, 0, len(names))
	for i, name := range names {
		if !at[i] {
			out = append(out, name)
		}
	}
	return out
}

// wokenRooms is active with the rooms of names that were at rest at the start of the tick and no
// longer are (a creep walked in, a site or a nuke landed), in the order of names.
func wokenRooms(w *World, names, active []string, at []bool) []string {
	woke := false
	for i, name := range names {
		if at[i] && !roomAtRest(w.Rooms[name]) {
			at[i], woke = false, true
		}
	}
	if !woke {
		return active
	}
	return activeRooms(names, at)
}
