package engine

import (
	"fmt"
	"maps"
	"slices"
)

// RemoveUser takes a player out of the world, as leaving the game would: their creeps die and
// leave tombstones, their structures become ruins, their construction sites, flags and
// reservations go, and their controllers return to neutral. The user entry stays, so ruins and
// logs still name them, and the name can be placed again. It reports how many rooms they owned.
func (w *World) RemoveUser(username string) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	userID := w.UserByName[username]
	if userID == "" {
		for id, name := range w.Users {
			if name == username {
				userID = id
			}
		}
	}
	if userID == "" {
		return 0, fmt.Errorf("no player %q", username)
	}
	rooms := 0
	for _, name := range slices.Sorted(maps.Keys(w.Rooms)) {
		room := w.Rooms[name]
		owned := false
		for _, id := range slices.Sorted(maps.Keys(room.Entities)) {
			e := room.Entities[id]
			if e == nil {
				continue
			}
			if removeUserEntity(w, room, id, e, userID) {
				owned = true
			}
		}
		if owned {
			rooms++
			w.recordEventLocked(name, "danger", fmt.Sprintf("%s left the game", username), nil)
		}
	}
	delete(w.flags, userID)
	for id, pc := range w.PowerCreeps {
		if pc.User == userID {
			delete(w.PowerCreeps, id)
		}
	}
	return rooms, nil
}

// removeUserEntity takes away one of userID's holds on room: e's reservation or ownership if it
// is a controller, otherwise e itself if it is theirs. It reports whether e was a controller
// they owned.
func removeUserEntity(w *World, room *Room, id string, e *Entity, userID string) bool {
	switch {
	case e.Type == StructureController:
		if e.ReservationUser == userID {
			e.ReservationUser, e.ReservationEndTime = "", 0
		}
		if e.User == userID {
			resetCoreController(e)
			return true
		}
	case e.User != userID, e.Type == TypeTombstone, e.Type == TypeRuin, e.Type == TypeResource:
	case e.Type == TypeCreep:
		if !e.Spawning {
			spawnTombstone(w, room, e, CreepCorpseRate)
		}
		delete(room.Entities, id)
	case e.Type == TypeConstructionSite, e.Type == TypePowerCreep:
		delete(room.Entities, id)
	default: // an owned structure
		leaveRuin(w, room, e)
		if e.Type == StructureSpawn && e.SpawningInfo != nil {
			delete(room.Entities, e.SpawningInfo.CreepID)
			e.SpawningInfo = nil
		}
		delete(room.Entities, id)
	}
	return false
}
