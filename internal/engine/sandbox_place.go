package engine

import (
	"fmt"
	"math"
)

// SandboxSiteCode is what placing a construction site of st for userID at
// (x, y) in room would return, OK or an ERR_* code, by the game's own rules.
func (w *World) SandboxSiteCode(userID, room string, x, y int, st string) int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	_, _, code := w.validateConstructionSiteLocked(userID, CreateConstructionSiteRequest{Room: room, X: x, Y: y, StructureType: st}, false)
	return code
}

// SandboxSite places a construction site of st for userID at (x, y) in room,
// by the game's rules, and returns OK or the ERR_* code that refused it.
func (w *World) SandboxSite(userID, room string, x, y int, st string) int {
	_, code := w.CreateConstructionSite(userID, room, x, y, st)
	return code
}

// SandboxStructure places a finished container or storage, full of energy, at
// (x, y) in room, for userID, skipping the construction rules. It refuses a
// wall tile and one that already holds a structure other than a road or a
// rampart.
func (w *World) SandboxStructure(userID, room string, x, y int, st string) error {
	if st != StructureContainer && st != StructureStorage {
		return fmt.Errorf("the sandbox places no built %s", st)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	r, err := w.sandboxTileLocked(room, x, y)
	if err != nil {
		return err
	}
	if taken := structureOn(r, x, y); taken != "" {
		return fmt.Errorf("%s (%d, %d) already holds a %s", room, x, y, taken)
	}
	e := newBuiltStructure(w, r, userID, st, x, y)
	if e.Store == nil {
		e.Store = map[string]int{}
	}
	e.Store[ResourceEnergy] = e.Capacity(ResourceEnergy)
	r.Entities[e.ID] = e
	return nil
}

// SandboxStructureFits reports whether SandboxStructure can place a structure
// at (x, y) in room: the tile is open and holds no structure but a road or a
// rampart, and no construction site.
func (w *World) SandboxStructureFits(room string, x, y int) bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	r, err := w.sandboxTileLocked(room, x, y)
	return err == nil && structureOn(r, x, y) == ""
}

// structureOn is the type of a structure on (x, y) other than a road or a
// rampart, or of a construction site there, or "".
func structureOn(r *Room, x, y int) string {
	for _, e := range r.Entities {
		if e.X == x && e.Y == y && (e.IsStructure() && e.Type != StructureRoad && e.Type != StructureRampart || e.Type == TypeConstructionSite) {
			return e.Type
		}
	}
	return ""
}

// SandboxEnergyPile drops amount energy on (x, y) in room, onto any pile
// there.
func (w *World) SandboxEnergyPile(room string, x, y, amount int) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	r, err := w.sandboxTileLocked(room, x, y)
	if err != nil {
		return err
	}
	dropResource(w, r, x, y, ResourceEnergy, amount)
	return nil
}

func (w *World) sandboxTileLocked(room string, x, y int) (*Room, error) {
	r := w.Rooms[room]
	if r == nil {
		return nil, fmt.Errorf("no room %s", room)
	}
	if !InBounds(x, y) || r.TerrainAt(x, y) == TerrainMaskWall {
		return nil, fmt.Errorf("%s (%d, %d) is a wall or off the map", room, x, y)
	}
	return r, nil
}

// SandboxRCL sets the level of room's owned controller, with no progress
// toward the next and a full downgrade timer, as if it had just reached it;
// extensions take the new level's capacity, and the event feed records it.
func (w *World) SandboxRCL(room string, level int) error {
	if level < 1 || level > 8 {
		return fmt.Errorf("RCL %d is not 1 to 8", level)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	r := w.Rooms[room]
	if r == nil {
		return fmt.Errorf("no room %s", room)
	}
	ctrl := r.FindController()
	if ctrl == nil || ctrl.User == "" {
		return fmt.Errorf("%s has no owned controller", room)
	}
	ctrl.Level, ctrl.Progress, ctrl.ProgressTotal = level, 0, ControllerLevels[level]
	ctrl.DowngradeTime = w.GameTime + int64(ControllerDowngrade[level])
	updateExtensionCapacities(r, ctrl.User, level)
	w.recordEventLocked(room, "rcl", fmt.Sprintf("%s set to RCL %d in the sandbox", w.userNameLocked(ctrl.User), level), ctrl)
	return nil
}

// SandboxGCLUp raises userID's GCL by one level, to the start of the next.
func (w *World) SandboxGCLUp(userID string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	level, _, _ := w.UserGCLInfoLocked(userID)
	if w.UserGCL == nil {
		w.UserGCL = make(map[string]int)
	}
	w.UserGCL[userID] = int(math.Ceil(math.Pow(float64(level), GCLPow) * GCLMultiply))
}
