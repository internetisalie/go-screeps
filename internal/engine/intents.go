package engine

import (
	"slices"
	"strings"

	"go-screeps/internal/screeps"
)

// ValidateSpawnCreep validates a spawnCreep call without queuing an intent (used for dryRun).
func (w *World) ValidateSpawnCreep(userID string, r SpawnCreepRequest) int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	w.pendingMu.Lock()
	defer w.pendingMu.Unlock()
	return w.spawnCreepCodeLocked(userID, r)
}

// listedEnergyAvailableLocked sums the energy held by the distinct spawns and extensions
// named in an energyStructures list, whoever owns them.
func (w *World) listedEnergyAvailableLocked(ids []string) int {
	// game/structures.js calcEnergyAvailable: any listed spawn or extension counts here.
	energy := 0
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		e := w.getEntityLocked(id)
		if e != nil && !seen[id] && !e.Off && (e.Type == StructureSpawn || e.Type == StructureExtension) {
			seen[id] = true
			energy += e.UsedCapacity(ResourceEnergy)
		}
	}
	return energy
}

// spawnCreepCodeLocked makes StructureSpawn.spawnCreep's checks in the order
// game/structures.js makes them: name, NAME_EXISTS, directions, owner, BUSY, RCL, body and
// energy. Caller holds the world read lock and pendingMu.
func (w *World) spawnCreepCodeLocked(userID string, r SpawnCreepRequest) int {
	if code := w.spawnArgsCodeLocked(userID, r); code != OK {
		return code
	}
	actor := w.getEntityLocked(r.ActorID)
	if actor == nil || actor.Type != StructureSpawn {
		return ErrInvalidTarget
	}
	room := w.Rooms[actor.Room]
	if room == nil {
		return ErrInvalidTarget
	}
	if actor.User != userID {
		return ErrNotOwner
	}
	if actor.SpawningInfo != nil {
		return ErrBusy
	}
	if actor.Off {
		return ErrRCLNotEnough
	}
	cost := BodyCost(r.Body)
	if cost <= 0 {
		return ErrInvalidArgs
	}
	energy := room.EnergyAvailable(userID)
	if r.EnergyStructures != nil {
		energy = w.listedEnergyAvailableLocked(r.EnergyStructures)
	}
	if energy < cost {
		return ErrNotEnoughEnergy
	}
	return OK
}

// spawnArgsCodeLocked makes spawnCreep's checks of its arguments, which come before any of
// the spawn: the name, NAME_EXISTS and directions.
func (w *World) spawnArgsCodeLocked(userID string, r SpawnCreepRequest) int {
	if r.CreepName == "" || len(r.CreepName) > MaxCreepNameLength {
		return ErrInvalidArgs
	}
	if w.creepNameTakenLocked(userID, r.CreepName) {
		return ErrNameExists
	}
	if r.InvalidDirections || slices.ContainsFunc(r.Directions, func(d int) bool { return d < Top || d > TopLeft }) {
		return ErrInvalidArgs
	}
	return OK
}

// creepNameTakenLocked reports whether user has a creep called name, spawning ones included,
// or has asked any spawn for one this tick (structures.js createdCreepNames, which keeps a
// name even when a later call on the same spawn replaces its intent). Caller holds the world
// read lock and pendingMu.
func (w *World) creepNameTakenLocked(user, name string) bool {
	for _, r := range w.Rooms {
		for _, e := range r.Entities {
			if e.Type == TypeCreep && e.User == user && e.Name == name {
				return true
			}
		}
	}
	if p := w.pending[user]; p != nil {
		for _, in := range p.spawns {
			if r, ok := in.request.(SpawnCreepRequest); ok && r.CreepName == name {
				return true
			}
		}
	}
	return false
}

// QueueCreateConstructionSite validates and queues a construction site to be materialized on Step().
func (w *World) QueueCreateConstructionSite(userID string, r CreateConstructionSiteRequest) int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	w.pendingMu.Lock()
	defer w.pendingMu.Unlock()

	r.Room = strings.ToUpper(strings.TrimSpace(r.Room))
	if _, _, code := w.validateConstructionSiteLocked(userID, r, true); code != OK {
		return code
	}
	if r.StructureType == StructureSpawn && r.Name == "" {
		r.Name = w.nextSpawnNameLocked(userID)
	}
	p := w.pendingForLocked(userID)
	p.sites = append(p.sites, authorized[CreateConstructionSiteRequest]{userID, r})
	return OK
}

// CreateConstructionSite validates and immediately places a new construction site in roomName.
// Returns (siteID, OK) or ("", ERR_*).
func (w *World) CreateConstructionSite(userID, roomName string, x, y int, structureType string) (string, int) {
	w.mu.Lock()
	defer w.mu.Unlock()

	r := CreateConstructionSiteRequest{Room: strings.ToUpper(strings.TrimSpace(roomName)), X: x, Y: y, StructureType: structureType}
	if structureType == StructureSpawn {
		r.Name = w.nextSpawnNameLocked(userID)
	}
	return w.createConstructionSiteLocked(userID, r)
}

// createConstructionSiteLocked follows room/create-construction-site.js, which places the
// site with the name the API gave a spawn and does not check the name again.
func (w *World) createConstructionSiteLocked(userID string, r CreateConstructionSiteRequest) (string, int) {
	room, cost, code := w.validateConstructionSiteLocked(userID, r, false)
	if code != OK {
		return "", code
	}
	id := w.nextEntityID("site")
	site := &Entity{
		ID:            id,
		Type:          TypeConstructionSite,
		Room:          r.Room,
		X:             r.X,
		Y:             r.Y,
		User:          userID,
		StructureType: r.StructureType,
		Progress:      0,
		ProgressTotal: cost,
	}
	if r.StructureType == StructureSpawn {
		site.Name = r.Name
	}
	room.Entities[id] = site
	return id, OK
}

// validateConstructionSiteLocked follows Room.createConstructionSite (game/rooms.js) and, with
// checkPending false, the processor's room/create-construction-site.js: ERR_INVALID_ARGS for a
// position off the map or an unknown type, ERR_NOT_OWNER in a room another player owns or
// reserves, ERR_RCL_NOT_ENOUGH, ERR_INVALID_TARGET for a tile checkConstructionSite refuses,
// then ERR_FULL at MAX_CONSTRUCTION_SITES of the user's sites across all rooms. With
// checkPending, a spawn's name is checked after the type, as the API does: ERR_INVALID_ARGS
// for one over 100 characters or already used by the user's spawns, spawn sites or spawn
// sites queued this tick.
func (w *World) validateConstructionSiteLocked(userID string, r CreateConstructionSiteRequest, checkPending bool) (*Room, int, int) {
	roomName, x, y, structureType := r.Room, r.X, r.Y, r.StructureType
	room, ok := w.Rooms[roomName]
	if !ok {
		return nil, 0, ErrInvalidArgs
	}
	if !InBounds(x, y) {
		return nil, 0, ErrInvalidArgs
	}
	cost, validType := ConstructionCost[structureType]
	if !validType {
		return nil, 0, ErrInvalidArgs
	}
	if checkPending && !w.spawnSiteNameValidLocked(userID, r) {
		return nil, 0, ErrInvalidArgs
	}
	if siteRoomClaimedByOther(w, room, userID) {
		return nil, 0, ErrNotOwner
	}
	if !controllerAllowsAnother(room, structureType) {
		return nil, 0, ErrRCLNotEnough
	}
	if !siteTileValid(room, structureType, x, y) {
		return nil, 0, ErrInvalidTarget
	}
	if code := w.siteCountCodeLocked(userID, r, checkPending); code != OK {
		return nil, 0, code
	}
	if structureType == StructureRoad { // create-construction-site.js: ×5 on swamp, ×150 on wall
		cost *= roadTerrainRatio(room, x, y)
	}
	return room, cost, OK
}

// siteCountCodeLocked is the tail of the site checks: with checkPending, a site queued this
// tick on the tile is ERR_INVALID_TARGET; then ERR_FULL at MAX_CONSTRUCTION_SITES, counting
// the queued ones too.
func (w *World) siteCountCodeLocked(userID string, r CreateConstructionSiteRequest, checkPending bool) int {
	sites := w.userSiteCountLocked(userID)
	if checkPending {
		pending := w.pendingSitesLocked(userID)
		for _, p := range pending {
			if p.request.Room == r.Room && p.request.X == r.X && p.request.Y == r.Y {
				return ErrInvalidTarget
			}
		}
		sites += len(pending)
	}
	if sites >= ConstructionSiteMaxNum {
		return ErrFull
	}
	return OK
}

// AddVisual appends a RoomVisual command to be exposed on the room's next Snapshot().
func (w *World) AddVisual(roomName string, op screeps.VisualOp) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	w.pendingMu.Lock()
	defer w.pendingMu.Unlock()

	roomName = strings.ToUpper(strings.TrimSpace(roomName))
	room, ok := w.Rooms[roomName]
	if !ok {
		return
	}
	room.pendingVisuals = append(room.pendingVisuals, op)
}
