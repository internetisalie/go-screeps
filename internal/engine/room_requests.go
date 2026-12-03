package engine

import "fmt"

// MaxSpawnNameLength is the longest name createConstructionSite accepts for a spawn.
const MaxSpawnNameLength = 100

// spawnNameTakenLocked reports whether user has a spawn or spawn site called name, or queued
// one this tick (rooms.js createdSpawnNames). Caller holds the world read lock and pendingMu.
func (w *World) spawnNameTakenLocked(user, name string) bool {
	for _, r := range w.Rooms {
		for _, e := range r.Entities {
			if e.User == user && e.Name == name &&
				(e.Type == StructureSpawn || e.Type == TypeConstructionSite && e.StructureType == StructureSpawn) {
				return true
			}
		}
	}
	for _, p := range w.pendingSitesLocked(user) {
		if p.request.StructureType == StructureSpawn && p.request.Name == name {
			return true
		}
	}
	return false
}

// spawnSiteNameValidLocked is the API's name check for a spawn site given a name: at most
// 100 characters and not one the user has used.
func (w *World) spawnSiteNameValidLocked(user string, r CreateConstructionSiteRequest) bool {
	if r.StructureType != StructureSpawn || r.Name == "" {
		return true
	}
	return len(r.Name) <= MaxSpawnNameLength && !w.spawnNameTakenLocked(user, r.Name)
}

// nextSpawnNameLocked is the name rooms.js gives a spawn site created without one: Spawn1,
// Spawn2 and so on, the first the user has not used.
func (w *World) nextSpawnNameLocked(user string) string {
	for n := 1; ; n++ {
		if name := fmt.Sprintf("Spawn%d", n); !w.spawnNameTakenLocked(user, name) {
			return name
		}
	}
}

// RoomRequest is a room intent on one object: removeConstructionSite or destroyStructure.
type RoomRequest struct {
	ID      string
	Destroy bool
}

// QueueRemoveConstructionSite follows ConstructionSite.remove (construction-sites.js):
// ERR_NOT_OWNER unless the site is the user's or stands in a room whose controller the user
// owns.
func (w *World) QueueRemoveConstructionSite(user, id string) int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	site := w.getEntityLocked(id)
	if site == nil || site.Type != TypeConstructionSite {
		return ErrInvalidTarget
	}
	if site.User != user && !w.ownsRoomLocked(user, site.Room) {
		return ErrNotOwner
	}
	w.queueRoomRequest(user, RoomRequest{ID: id})
	return OK
}

// QueueDestroyStructure follows Structure.destroy (structures.js): ERR_NOT_OWNER unless the
// user owns the room's controller, then ERR_BUSY while a hostile creep is in the room. Any
// structure in the room is accepted here; the processor refuses those that cannot be built.
func (w *World) QueueDestroyStructure(user, id string) int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	e := w.getEntityLocked(id)
	if e == nil || !e.IsStructure() || w.Rooms[e.Room] == nil {
		return ErrInvalidTarget
	}
	if !w.ownsRoomLocked(user, e.Room) {
		return ErrNotOwner
	}
	if hostileCreepIn(w.Rooms[e.Room], user) {
		return ErrBusy
	}
	w.queueRoomRequest(user, RoomRequest{ID: id, Destroy: true})
	return OK
}

func (w *World) queueRoomRequest(user string, r RoomRequest) {
	w.pendingMu.Lock()
	defer w.pendingMu.Unlock()
	p := w.pendingForLocked(user)
	p.roomOps = append(p.roomOps, authorized[RoomRequest]{user, r})
}

// ownsRoomLocked reports whether user owns roomName's controller.
func (w *World) ownsRoomLocked(user, roomName string) bool {
	room := w.Rooms[roomName]
	if room == nil {
		return false
	}
	ctrl := room.FindController()
	return ctrl != nil && ctrl.User == user
}

// hostileCreepIn reports whether any creep in room, spawning or not, is not user's.
func hostileCreepIn(room *Room, user string) bool {
	for _, e := range room.Entities {
		if e.Type == TypeCreep && e.User != user {
			return true
		}
	}
	return false
}

// applyRoomRequests follows room/remove-construction-site.js and destroy-structure.js, in the
// order queued, checking each again against the room as it now stands.
func applyRoomRequests(w *World, reqs []authorized[RoomRequest]) {
	for _, in := range reqs {
		e := w.getEntityLocked(in.request.ID)
		if e == nil {
			continue
		}
		room := w.Rooms[e.Room]
		if room == nil {
			continue
		}
		if in.request.Destroy {
			destroyOnRequest(w, room, e, in.userID)
		} else {
			removeSiteOnRequest(w, room, e, in.userID)
		}
	}
}

// removeSiteOnRequest removes a site of the user's, or any site in a room the user owns; a
// site with more than 1 progress leaves half of it as energy.
func removeSiteOnRequest(w *World, room *Room, site *Entity, user string) {
	if site.Type != TypeConstructionSite || site.User != user && !w.ownsRoomLocked(user, room.Name) {
		return
	}
	delete(room.Entities, site.ID)
	if site.Progress > 1 {
		dropResource(w, room, site.X, site.Y, ResourceEnergy, site.Progress/2)
	}
}

// destroyOnRequest removes a buildable structure in a room the user owns, while no other
// player's creep is there, leaving a ruin as structures/_destroy.js does.
func destroyOnRequest(w *World, room *Room, e *Entity, user string) {
	if _, buildable := ConstructionCost[e.Type]; !buildable || !w.ownsRoomLocked(user, room.Name) || hostileCreepIn(room, user) {
		return
	}
	leaveRuin(w, room, e)
	if e.Type == StructureSpawn && e.SpawningInfo != nil {
		delete(room.Entities, e.SpawningInfo.CreepID)
		e.SpawningInfo = nil
	}
	delete(room.Entities, e.ID)
}

// SetPublicRequest is StructureRampart.setPublic.
type SetPublicRequest struct {
	ID       string
	IsPublic bool
}

// QueueSetPublic follows StructureRampart.setPublic: ERR_NOT_OWNER unless the rampart is the
// user's. Calls apply in order, so the last one in a tick wins, as with intents.set.
func (w *World) QueueSetPublic(user string, r SetPublicRequest) int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	e := w.getEntityLocked(r.ID)
	if e == nil || e.Type != StructureRampart {
		return ErrInvalidTarget
	}
	if e.User != user {
		return ErrNotOwner
	}
	w.pendingMu.Lock()
	defer w.pendingMu.Unlock()
	p := w.pendingForLocked(user)
	p.publics = append(p.publics, authorized[SetPublicRequest]{user, r})
	return OK
}

// applySetPublic follows ramparts/set-public.js.
func applySetPublic(w *World, reqs []authorized[SetPublicRequest]) {
	for _, in := range reqs {
		if e := w.getEntityLocked(in.request.ID); e != nil && e.Type == StructureRampart && e.User == in.userID {
			e.IsPublic = in.request.IsPublic
		}
	}
}
