package engine

func (w *World) spawnConflict(userID, actorID, creepName string) int {
	// Check duplicate creep name across world.
	for _, r := range w.Rooms {
		for _, e := range r.Entities {
			if e.Type == TypeCreep && e.User == userID && e.Name == creepName {
				return ErrNameExists
			}
		}
	}
	// Also check pending spawn intents this tick.
	for _, pending := range w.intents {
		if pending.Type == IntentSpawnCreep && pending.UserID == userID {
			if pending.ActorID == actorID {
				return ErrBusy
			}
			if pending.CreepName == creepName {
				return ErrNameExists
			}
		}
	}
	return OK
}

func structureAllowance(room *Room, userID, structureType string) int {
	rcl := 0
	if ctrl := room.FindController(); ctrl != nil && ctrl.User == userID {
		rcl = ctrl.Level
	}
	maxAllowed := 0
	if limits, ok := ControllerStructures[structureType]; ok {
		maxAllowed = limits[rcl]
	}
	return maxAllowed
}

type siteCounts struct{ structures, sites int }

func existingSites(room *Room, userID, structureType string) siteCounts {
	existingCount := 0
	totalSites := 0
	for _, e := range room.Entities {
		switch e.Type {
		case TypeConstructionSite:
			totalSites++
			if e.User == userID && e.StructureType == structureType {
				existingCount++
			}
		case structureType:
			if e.User == userID || structureType == StructureRoad || structureType == StructureContainer {
				existingCount++
			}
		}
	}
	return siteCounts{existingCount, totalSites}
}

func (c *siteCounts) includePending(intents []Intent, userID, roomName, structureType string, x, y int) int {
	for _, pending := range intents {
		if pending.Type != IntentCreateConstructionSite || pending.TargetRoom != roomName {
			continue
		}
		c.sites++
		if pending.UserID == userID && pending.StructureType == structureType {
			c.structures++
		}
		if pending.TargetX == x && pending.TargetY == y {
			return ErrInvalidTarget
		}
	}
	return OK
}

func siteOccupantAllowed(e *Entity, user, structure string) bool {
	if e.Type == TypeConstructionSite || e.Type == structure {
		return false
	}
	if structure == StructureRampart {
		switch e.Type {
		case StructureWall, TypeSource, TypeMineral, StructureController:
			return false
		}
		return !e.IsStructure() || e.User == "" || e.User == user
	}
	if structure == StructureExtractor && e.Type == TypeMineral {
		return true
	}
	switch e.Type {
	case TypeCreep, StructureRampart, TypeResource, TypeTombstone:
		return true
	}
	return false
}

func validSiteOccupants(room *Room, user, structure string, x, y int) bool {
	mineral := false
	for _, e := range room.Entities {
		if e.X != x || e.Y != y {
			continue
		}
		if e.Type == TypeMineral {
			mineral = true
		}
		if !siteOccupantAllowed(e, user, structure) {
			return false
		}
	}
	return structure != StructureExtractor || mineral
}
