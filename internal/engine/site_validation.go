package engine

// siteRoomClaimedByOther follows rooms.js createConstructionSite and the processor's
// create-construction-site.js: no sites in a room whose controller another player owns or
// holds an active reservation on.
func siteRoomClaimedByOther(w *World, room *Room, userID string) bool {
	ctrl := room.FindController()
	if ctrl == nil {
		return false
	}
	if ctrl.User != "" && ctrl.User != userID {
		return true
	}
	return ctrl.ReservationUser != "" && ctrl.ReservationUser != userID && ctrl.ReservationEndTime > w.GameTime
}

// controllerAllowsAnother follows utils.js checkControllerAvailability: every structure and
// site of the type in the room counts, whoever owns it, against CONTROLLER_STRUCTURES at the
// level of an owned controller (0 for none). Sites queued this tick are not counted; the
// processor refuses the ones past the limit.
func controllerAllowsAnother(room *Room, structureType string) bool {
	rcl := 0
	if ctrl := room.FindController(); ctrl != nil && ctrl.User != "" {
		rcl = ctrl.Level
	}
	limits, ok := ControllerStructures[structureType]
	if !ok {
		return false
	}
	n := 0
	for _, e := range room.Entities {
		if e.Type == structureType || e.Type == TypeConstructionSite && e.StructureType == structureType {
			n++
		}
	}
	return n < limits[rcl]
}

// userSiteCountLocked is the number of construction sites userID has in all rooms.
func (w *World) userSiteCountLocked(userID string) int {
	n := 0
	for _, room := range w.Rooms {
		for _, e := range room.Entities {
			if e.Type == TypeConstructionSite && e.User == userID {
				n++
			}
		}
	}
	return n
}

// pendingSitesLocked is userID's queued construction sites. Queue-time checks see only the
// user's own: another player's site queued this tick is invisible to the API, as in the
// reference, where the processor settles a tile two players both build on. pendingMu is held.
func (w *World) pendingSitesLocked(userID string) []authorized[CreateConstructionSiteRequest] {
	if p := w.pending[userID]; p != nil {
		return p.sites
	}
	return nil
}

// siteTileValid follows utils.js checkConstructionSite, against both the room's objects and
// its terrain.
func siteTileValid(room *Room, structureType string, x, y int) bool {
	if x <= 0 || y <= 0 || x >= RoomSize-1 || y >= RoomSize-1 {
		return false
	}
	if !exitBorderClear(room, structureType, x, y) {
		return false
	}
	switch structureType {
	case StructureExtractor:
		// An extractor sits on a mineral, whatever the terrain.
		return extractorTileValid(room, x, y)
	case StructureRoad:
		// Roads may tunnel through walls.
	default:
		if room.TerrainAt(x, y) == TerrainMaskWall {
			return false
		}
	}
	return siteObjectsAllow(room, structureType, x, y)
}

// siteObjectsAllow is the object half of checkConstructionSite: no site or structure of the
// type on the tile, and any site but a road or rampart needs the tile free of buildable
// structures other than roads and ramparts.
func siteObjectsAllow(room *Room, structureType string, x, y int) bool {
	freeTile := structureType != StructureRampart && structureType != StructureRoad
	for _, e := range room.Entities {
		if e.X != x || e.Y != y {
			continue
		}
		if e.Type == structureType || e.Type == TypeConstructionSite {
			return false
		}
		if _, buildable := ConstructionCost[e.Type]; freeTile && buildable && e.Type != StructureRampart && e.Type != StructureRoad {
			return false
		}
	}
	return true
}

// extractorTileValid: an extractor site needs a mineral and no extractor or site on the tile.
func extractorTileValid(room *Room, x, y int) bool {
	mineral := false
	for _, e := range room.Entities {
		if e.X != x || e.Y != y {
			continue
		}
		switch e.Type {
		case StructureExtractor, TypeConstructionSite:
			return false
		case TypeMineral:
			mineral = true
		}
	}
	return mineral
}

// exitBorderClear follows the border check in checkConstructionSite: on the tile row or column
// next to the room edge, only roads and containers may stand beside an open exit tile. As in
// the reference, a tile in a corner checks only the y-side border.
func exitBorderClear(room *Room, structureType string, x, y int) bool {
	if structureType == StructureRoad || structureType == StructureContainer {
		return true
	}
	var border [3][2]int
	found := false
	if x == 1 {
		border, found = [3][2]int{{0, y - 1}, {0, y}, {0, y + 1}}, true
	}
	if x == RoomSize-2 {
		border, found = [3][2]int{{RoomSize - 1, y - 1}, {RoomSize - 1, y}, {RoomSize - 1, y + 1}}, true
	}
	if y == 1 {
		border, found = [3][2]int{{x - 1, 0}, {x, 0}, {x + 1, 0}}, true
	}
	if y == RoomSize-2 {
		border, found = [3][2]int{{x - 1, RoomSize - 1}, {x, RoomSize - 1}, {x + 1, RoomSize - 1}}, true
	}
	if !found {
		return true
	}
	for _, t := range border {
		if room.TerrainAt(t[0], t[1]) != TerrainMaskWall {
			return false
		}
	}
	return true
}
