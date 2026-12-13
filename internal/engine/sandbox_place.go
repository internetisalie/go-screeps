package engine

import (
	"fmt"
	"math"
	"slices"
	"sort"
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

// SandboxTerminalEnergy is the energy a terminal the sandbox places holds: enough for deals
// and sends, not the 300,000 its store takes.
const SandboxTerminalEnergy = 20000

// SandboxStructure places a finished container, storage, lab or factory, full of energy, or a terminal
// with SandboxTerminalEnergy, at (x, y) in room, for userID, skipping the construction rules. It
// refuses a wall tile and one that already holds a structure other than a road or a rampart.
func (w *World) SandboxStructure(userID, room string, x, y int, st string) error {
	if st != StructureContainer && st != StructureStorage && st != StructureTerminal && st != StructureLab && st != StructureFactory {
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
	if st == StructureTerminal {
		e.Store[ResourceEnergy] = SandboxTerminalEnergy
	}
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

// SandboxDeposit places a fresh deposit of the highway room's type on (x, y), as the world's
// own would appear, and returns its id.
func (w *World) SandboxDeposit(room string, x, y int) (string, error) {
	return w.AddFixtureDeposit(room, x, y, 0)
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

// SandboxCompleteSites builds every construction site in room at once, as if its builders had
// finished, and returns the types it built, by site ID.
func (w *World) SandboxCompleteSites(room string) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	r := w.Rooms[room]
	if r == nil {
		return nil
	}
	var ids []string
	for id, e := range r.Entities {
		if e.Type == TypeConstructionSite {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	built := make([]string, len(ids))
	for i, id := range ids {
		built[i] = r.Entities[id].StructureType
		completeConstructionSite(w, r, r.Entities[id])
	}
	return built
}

// SandboxGCL sets userID's GCL to the start of level.
func (w *World) SandboxGCL(userID string, level int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.UserGCL == nil {
		w.UserGCL = make(map[string]int)
	}
	w.UserGCL[userID] = int(math.Ceil(math.Pow(float64(max(level, 1)-1), GCLPow) * GCLMultiply))
}

// SandboxStockColony fills room's spawns, extensions and towers with energy, and adds energy
// and mineral of the room's own mineral to its storage, up to its capacity.
func (w *World) SandboxStockColony(room string, energy, mineral int) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	r := w.Rooms[room]
	if r == nil {
		return fmt.Errorf("no room %s", room)
	}
	var storage *Entity
	mineralType := ""
	ids := make([]string, 0, len(r.Entities))
	for id := range r.Entities {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		e := r.Entities[id]
		switch {
		case e.Type == StructureStorage && storage == nil:
			storage = e
		case e.Type == TypeMineral:
			mineralType = e.MineralType
		case e.Type == StructureSpawn || e.Type == StructureExtension || e.Type == StructureTower:
			if e.User != "" {
				e.AddStore(ResourceEnergy, max(0, e.StoreCapacityResource[ResourceEnergy]-e.Store[ResourceEnergy]))
			}
		}
	}
	if storage == nil {
		return fmt.Errorf("%s has no storage", room)
	}
	free := func() int { return max(0, storage.StoreCapacity-storage.UsedCapacity("")) }
	storage.AddStore(ResourceEnergy, min(energy, free()))
	if mineralType != "" {
		storage.AddStore(mineralType, min(mineral, free()))
	}
	return nil
}

// SandboxLab loads lab id with LAB_MINERAL_CAPACITY of res, a base mineral or a compound, in
// place of what it held, or with res "" empties it of its mineral; its energy stays. It refuses
// what is not a lab and a resource a lab cannot hold.
func (w *World) SandboxLab(id, res string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	lab := w.getEntityLocked(id)
	if lab == nil || lab.Type != StructureLab {
		return fmt.Errorf("%s is not a lab", id)
	}
	if res != "" && !labResource(res) {
		return fmt.Errorf("a lab cannot hold %s", res)
	}
	for k := range lab.Store {
		if k != ResourceEnergy {
			delete(lab.Store, k)
		}
	}
	if res != "" {
		if lab.Store == nil {
			lab.Store = map[string]int{}
		}
		lab.Store[res] = LabMineralCapacity
	}
	lab.syncLabStore()
	return nil
}

// labResource reports whether res is a base mineral or a compound, what a lab's mineral can be.
func labResource(res string) bool {
	_, compound := ReactionTime[res]
	return compound || slices.Contains(BaseMinerals, res)
}

// SandboxLabEnergy fills lab id with LAB_ENERGY_CAPACITY of energy, or empties it of energy
// when full is false.
func (w *World) SandboxLabEnergy(id string, full bool) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	lab := w.getEntityLocked(id)
	if lab == nil || lab.Type != StructureLab {
		return fmt.Errorf("%s is not a lab", id)
	}
	if lab.Store == nil {
		lab.Store = map[string]int{}
	}
	delete(lab.Store, ResourceEnergy)
	if full {
		lab.Store[ResourceEnergy] = LabEnergyCapacity
	}
	lab.syncLabStore()
	return nil
}
