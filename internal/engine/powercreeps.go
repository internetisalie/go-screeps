package engine

import (
	"math"
	"sort"
)

// Power creeps (game/power-creeps.js, processor/global-intents/power, processor/intents/
// power-creeps, cronjobs.js deletePowerCreeps). A power creep belongs to its owner whether or
// not it is in the world: the record (PowerCreep) holds its class, level and powers; once
// spawned at a power spawn it is also a room object (TypePowerCreep) with the record's ID,
// which lives POWER_CREEP_LIFE_TIME ticks unless renewed.

const TypePowerCreep = "powerCreep"

const (
	PowerCreepLifeTime      = 5000
	PowerCreepMaxLevel      = 25
	PowerCreepHitsPerLevel  = 1000 // hitsMax at level 0, and added by each level
	PowerCreepCarryPerLevel = 100  // store capacity at level 0, and added by each level
	// The reference's cooldowns are wall-clock: 8 hours to respawn and 24 hours to delete. At the
	// market's 1,500 ticks a day (market.go) they are 500 and 1,500 ticks.
	PowerCreepSpawnCooldown  = 500
	PowerCreepDeleteCooldown = 1500
	TombstoneDecayPowerCreep = 500
	RoadWearoutPowerCreep    = 100
	PowerClassOperator       = "operator"
	// powerIntentLimit is the 50 intents of each kind a player's turn may queue (pushByName).
	powerIntentLimit   = 50
	powerCreepNameMax  = 100 // the API refuses longer names
	powerCreepNameKeep = 50  // the processor keeps this much of a name
)

// The PWR_* constants.
const (
	PwrGenerateOps = iota + 1
	PwrOperateSpawn
	PwrOperateTower
	PwrOperateStorage
	PwrOperateLab
	PwrOperateExtension
	PwrOperateObserver
	PwrOperateTerminal
	PwrDisruptSpawn
	PwrDisruptTower
	PwrDisruptSource
	PwrShield
	PwrRegenSource
	PwrRegenMineral
	PwrDisruptTerminal
	PwrOperatePower
	PwrFortify
	PwrOperateController
	PwrOperateFactory
)

// PowerInfo is one power's POWER_INFO entry. Ops and Duration hold one value for every level or
// five, one a level, as the reference's do; Effect, when set, is one a level.
type PowerInfo struct {
	Name      string
	ClassName string
	Level     [5]int // the creep level each of the power's five levels needs
	Cooldown  int
	Duration  []int
	Range     int
	Ops       []int
	Effect    []float64
	Period    int
	Energy    int
}

// perLevel is a POWER_INFO value at a power level (1 to 5): the one value, or that level's.
func perLevel(xs []int, level int) int {
	switch len(xs) {
	case 0:
		return 0
	case 1:
		return xs[0]
	}
	return xs[level-1]
}

var (
	powerLevelsCommon = [5]int{0, 2, 7, 14, 22}
	powerLevelsTen    = [5]int{10, 11, 12, 14, 22}
	powerLevelsTwenty = [5]int{20, 21, 22, 23, 24}
)

func one(n int) []int { return []int{n} }

// PowerInfoTable is POWER_INFO by PWR_* number.
var PowerInfoTable = map[int]PowerInfo{
	PwrGenerateOps: {
		Name: "GENERATE_OPS", ClassName: PowerClassOperator, Level: powerLevelsCommon, Cooldown: 50,
		Effect: []float64{1, 2, 4, 6, 8},
	},
	PwrOperateSpawn: {
		Name: "OPERATE_SPAWN", ClassName: PowerClassOperator, Level: powerLevelsCommon, Cooldown: 300,
		Duration: one(1000), Range: 3, Ops: one(100), Effect: []float64{0.9, 0.7, 0.5, 0.35, 0.2},
	},
	PwrOperateTower: {
		Name: "OPERATE_TOWER", ClassName: PowerClassOperator, Level: powerLevelsCommon, Cooldown: 10,
		Duration: one(100), Range: 3, Ops: one(10), Effect: []float64{1.1, 1.2, 1.3, 1.4, 1.5},
	},
	PwrOperateStorage: {
		Name: "OPERATE_STORAGE", ClassName: PowerClassOperator, Level: powerLevelsCommon, Cooldown: 800,
		Duration: one(1000), Range: 3, Ops: one(100), Effect: []float64{500000, 1000000, 2000000, 4000000, 7000000},
	},
	PwrOperateLab: {
		Name: "OPERATE_LAB", ClassName: PowerClassOperator, Level: powerLevelsCommon, Cooldown: 50,
		Duration: one(1000), Range: 3, Ops: one(10), Effect: []float64{2, 4, 6, 8, 10},
	},
	PwrOperateExtension: {
		Name: "OPERATE_EXTENSION", ClassName: PowerClassOperator, Level: powerLevelsCommon, Cooldown: 50,
		Range: 3, Ops: one(2), Effect: []float64{0.2, 0.4, 0.6, 0.8, 1.0},
	},
	PwrOperateObserver: {
		Name: "OPERATE_OBSERVER", ClassName: PowerClassOperator, Level: powerLevelsCommon, Cooldown: 400,
		Duration: []int{200, 400, 600, 800, 1000}, Range: 3, Ops: one(10),
	},
	PwrOperateTerminal: {
		Name: "OPERATE_TERMINAL", ClassName: PowerClassOperator, Level: powerLevelsCommon, Cooldown: 500,
		Duration: one(1000), Range: 3, Ops: one(100), Effect: []float64{0.9, 0.8, 0.7, 0.6, 0.5},
	},
	PwrDisruptSpawn: {
		Name: "DISRUPT_SPAWN", ClassName: PowerClassOperator, Level: powerLevelsCommon, Cooldown: 5,
		Range: 20, Ops: one(10), Duration: []int{1, 2, 3, 4, 5},
	},
	PwrDisruptTower: {
		Name: "DISRUPT_TOWER", ClassName: PowerClassOperator, Level: powerLevelsCommon, Cooldown: 0,
		Duration: one(5), Range: 50, Ops: one(10), Effect: []float64{0.9, 0.8, 0.7, 0.6, 0.5},
	},
	PwrDisruptSource: {
		Name: "DISRUPT_SOURCE", ClassName: PowerClassOperator, Level: powerLevelsCommon, Cooldown: 100,
		Range: 3, Ops: one(100), Duration: []int{100, 200, 300, 400, 500},
	},
	PwrShield: {
		Name: "SHIELD", ClassName: PowerClassOperator, Level: powerLevelsCommon, Cooldown: 20,
		Effect: []float64{5000, 10000, 15000, 20000, 25000}, Duration: one(50), Energy: 100,
	},
	PwrRegenSource: {
		Name: "REGEN_SOURCE", ClassName: PowerClassOperator, Level: powerLevelsTen, Cooldown: 100,
		Duration: one(300), Range: 3, Effect: []float64{50, 100, 150, 200, 250}, Period: 15,
	},
	PwrRegenMineral: {
		Name: "REGEN_MINERAL", ClassName: PowerClassOperator, Level: powerLevelsTen, Cooldown: 100,
		Duration: one(100), Range: 3, Effect: []float64{2, 4, 6, 8, 10}, Period: 10,
	},
	PwrDisruptTerminal: {
		Name: "DISRUPT_TERMINAL", ClassName: PowerClassOperator, Level: powerLevelsTwenty, Cooldown: 8,
		Duration: one(10), Range: 50, Ops: []int{50, 40, 30, 20, 10},
	},
	PwrOperatePower: {
		Name: "OPERATE_POWER", ClassName: PowerClassOperator, Level: powerLevelsTen, Cooldown: 800,
		Range: 3, Duration: one(1000), Ops: one(200), Effect: []float64{1, 2, 3, 4, 5},
	},
	PwrFortify: {
		Name: "FORTIFY", ClassName: PowerClassOperator, Level: powerLevelsCommon, Cooldown: 5,
		Range: 3, Ops: one(5), Duration: []int{1, 2, 3, 4, 5},
	},
	PwrOperateController: {
		Name: "OPERATE_CONTROLLER", ClassName: PowerClassOperator, Level: powerLevelsTwenty, Cooldown: 800,
		Range: 3, Duration: one(1000), Ops: one(200), Effect: []float64{10, 20, 30, 40, 50},
	},
	PwrOperateFactory: {
		Name: "OPERATE_FACTORY", ClassName: PowerClassOperator, Level: powerLevelsCommon, Cooldown: 800,
		Range: 3, Duration: one(1000), Ops: one(100),
	},
}

// PowerCreepPower is one power a power creep has learnt.
type PowerCreepPower struct {
	Level        int   `json:"level"`
	CooldownTime int64 `json:"cooldownTime,omitempty"`
}

// PowerCreep is a player's power creep, in the world or not (users.power_creeps).
type PowerCreep struct {
	ID            string                   `json:"id"`
	User          string                   `json:"user"`
	Name          string                   `json:"name"`
	ClassName     string                   `json:"className"`
	Level         int                      `json:"level"`
	HitsMax       int                      `json:"hitsMax"`
	StoreCapacity int                      `json:"storeCapacity"`
	Powers        map[int]*PowerCreepPower `json:"powers,omitempty"`
	// Spawned is the reference's spawnCooldownTime null: the creep is in the world.
	Spawned bool `json:"spawned,omitempty"`
	// SpawnCooldownTime is the tick before which it cannot spawn again.
	SpawnCooldownTime int64 `json:"spawnCooldownTime,omitempty"`
	// DeleteTime is the tick its deletion takes effect, 0 when none is pending.
	DeleteTime int64 `json:"deleteTime,omitempty"`
}

func (pc *PowerCreep) clone() *PowerCreep {
	c := *pc
	c.Powers = make(map[int]*PowerCreepPower, len(pc.Powers))
	for k, v := range pc.Powers {
		p := *v
		c.Powers[k] = &p
	}
	return &c
}

func clonePowerCreeps(m map[string]*PowerCreep) map[string]*PowerCreep {
	out := make(map[string]*PowerCreep, len(m))
	for id, pc := range m {
		out[id] = pc.clone()
	}
	return out
}

// PowerCreepsOfLocked is userID's power creeps, by name.
func (w *World) PowerCreepsOfLocked(userID string) []*PowerCreep {
	var out []*PowerCreep
	for _, pc := range w.PowerCreeps {
		if pc.User == userID {
			out = append(out, pc)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// PowerCreepLocked is the power creep with this ID, or nil.
func (w *World) PowerCreepLocked(id string) *PowerCreep { return w.PowerCreeps[id] }

// FreePowerLevelsLocked is calcFreePowerLevels: the user's GPL less one for each power creep
// and one for each level they have.
func (w *World) FreePowerLevelsLocked(userID string) int {
	level, _, _ := GPLInfo(w.UserPower[userID])
	for _, pc := range w.PowerCreeps {
		if pc.User == userID {
			level -= 1 + pc.Level
		}
	}
	return level
}

func (w *World) powerCreepNamedLocked(userID, name string) *PowerCreep {
	for _, pc := range w.PowerCreeps {
		if pc.User == userID && pc.Name == name {
			return pc
		}
	}
	return nil
}

// Power creep intents, in the order global-intents/power.js runs them for each player.
const (
	pcSpawn = iota
	pcSuicide
	pcDelete
	pcUpgrade
	pcCreate
	pcRename
	numPowerCreepIntents
)

// PowerCreepIntent is one of a player's global power creep intents.
type PowerCreepIntent struct {
	kind      int
	ID        string // the power creep (spawn: the power spawn)
	CreepID   string // spawn: the power creep
	Name      string // create and rename
	ClassName string
	Power     int
	Cancel    bool
}

// queuePowerCreep validates a power creep intent as game/power-creeps.js does and queues it. Past
// 50 of a kind in a turn the intent is dropped and the call still returns OK, as pushByName's
// refusal goes unchecked.
func (w *World) queuePowerCreep(user string, in PowerCreepIntent, validate func() int) int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	w.pendingMu.Lock()
	defer w.pendingMu.Unlock()
	if code := validate(); code != OK {
		return code
	}
	p := w.pendingForLocked(user)
	n := 0
	for _, q := range p.powerCreeps {
		if q.request.kind == in.kind {
			n++
		}
	}
	if n < powerIntentLimit {
		p.powerCreeps = append(p.powerCreeps, authorized[PowerCreepIntent]{user, in})
	}
	return OK
}

// QueueCreatePowerCreep is PowerCreep.create(name, className).
func (w *World) QueueCreatePowerCreep(user, name, className string) int {
	return w.queuePowerCreep(user, PowerCreepIntent{kind: pcCreate, Name: name, ClassName: className}, func() int {
		if name == "" || len(name) > powerCreepNameMax {
			return ErrInvalidArgs
		}
		if w.FreePowerLevelsLocked(user) <= 0 {
			return ErrNotEnoughResources
		}
		if w.powerCreepNamedLocked(user, name) != nil {
			return ErrNameExists
		}
		if className != PowerClassOperator {
			return ErrInvalidArgs
		}
		return OK
	})
}

// ownPowerCreep is the user's power creep id: ErrInvalidTarget when there is none, ErrNotOwner
// when it is someone else's.
func (w *World) ownPowerCreep(user, id string) (*PowerCreep, int) {
	pc := w.PowerCreeps[id]
	if pc == nil {
		return nil, ErrInvalidTarget
	}
	if pc.User != user {
		return pc, ErrNotOwner
	}
	return pc, OK
}

// QueueSpawnPowerCreep is PowerCreep.spawn(powerSpawn).
func (w *World) QueueSpawnPowerCreep(user, id, spawnID string) int {
	return w.queuePowerCreep(user, PowerCreepIntent{kind: pcSpawn, ID: spawnID, CreepID: id}, func() int {
		pc := w.PowerCreeps[id]
		if pc == nil {
			return ErrInvalidTarget
		}
		if pc.Spawned {
			return ErrBusy
		}
		s := w.getEntityLocked(spawnID)
		if s == nil || s.Type != StructurePowerSpawn {
			return ErrInvalidTarget
		}
		if pc.User != user || s.User != user {
			return ErrNotOwner
		}
		if !structureActive(w.Rooms[s.Room], s) {
			return ErrRCLNotEnough
		}
		if pc.SpawnCooldownTime > w.GameTime {
			return ErrTired
		}
		return OK
	})
}

// QueueSuicidePowerCreep is PowerCreep.suicide().
func (w *World) QueueSuicidePowerCreep(user, id string) int {
	return w.queuePowerCreep(user, PowerCreepIntent{kind: pcSuicide, ID: id}, func() int {
		pc := w.PowerCreeps[id]
		if pc == nil {
			return ErrInvalidTarget
		}
		if !pc.Spawned {
			return ErrBusy
		}
		if pc.User != user {
			return ErrNotOwner
		}
		return OK
	})
}

// QueueDeletePowerCreep is PowerCreep.delete(cancel).
func (w *World) QueueDeletePowerCreep(user, id string, cancel bool) int {
	return w.queuePowerCreep(user, PowerCreepIntent{kind: pcDelete, ID: id, Cancel: cancel}, func() int {
		pc := w.PowerCreeps[id]
		if pc == nil {
			return ErrInvalidTarget
		}
		if pc.Spawned {
			return ErrBusy
		}
		if pc.User != user {
			return ErrNotOwner
		}
		return OK
	})
}

// QueueRenamePowerCreep is PowerCreep.rename(name).
func (w *World) QueueRenamePowerCreep(user, id, name string) int {
	return w.queuePowerCreep(user, PowerCreepIntent{kind: pcRename, ID: id, Name: name}, func() int {
		pc := w.PowerCreeps[id]
		if pc == nil {
			return ErrInvalidTarget
		}
		if pc.Spawned {
			return ErrBusy
		}
		if pc.User != user {
			return ErrNotOwner
		}
		if name == "" || len(name) > powerCreepNameMax {
			return ErrInvalidArgs
		}
		if w.powerCreepNamedLocked(user, name) != nil {
			return ErrNameExists
		}
		return OK
	})
}

// QueueUpgradePowerCreep is PowerCreep.upgrade(power).
func (w *World) QueueUpgradePowerCreep(user, id string, power int) int {
	return w.queuePowerCreep(user, PowerCreepIntent{kind: pcUpgrade, ID: id, Power: power}, func() int {
		pc, code := w.ownPowerCreep(user, id)
		if code != OK {
			return code
		}
		if w.FreePowerLevelsLocked(user) <= 0 {
			return ErrNotEnoughResources
		}
		return upgradeCode(pc, power)
	})
}

// upgradeCode is the part of upgrade's checks the API and the processor share.
func upgradeCode(pc *PowerCreep, power int) int {
	if pc.Level >= PowerCreepMaxLevel {
		return ErrFull
	}
	info, ok := PowerInfoTable[power]
	if !ok || info.ClassName != pc.ClassName {
		return ErrInvalidArgs
	}
	have := 0
	if p := pc.Powers[power]; p != nil {
		have = p.Level
	}
	if have == 5 || pc.Level < info.Level[have] {
		return ErrFull
	}
	return OK
}

// processPowerCreepIntents is global-intents/power.js: each player's intents by kind, then the
// deaths of power creeps out of time or hits, then cronjobs.js's deletions that are due. now is
// the reference's game time.
func processPowerCreepIntents(w *World, intents []authorized[PowerCreepIntent]) {
	now := w.GameTime - 1
	var users []string
	byUser := make(map[string][]PowerCreepIntent)
	for _, in := range intents {
		if _, ok := byUser[in.userID]; !ok {
			users = append(users, in.userID)
		}
		byUser[in.userID] = append(byUser[in.userID], in.request)
	}
	for _, user := range users {
		for kind := range numPowerCreepIntents {
			for _, in := range byUser[user] {
				if in.kind == kind {
					w.applyPowerCreepIntent(user, in, now)
				}
			}
		}
	}
	for _, e := range w.powerCreepEntitiesLocked() {
		if now >= e.AgeTime-1 || e.Hits <= 0 {
			w.killPowerCreep(e, now)
		}
	}
	w.deleteDuePowerCreeps(now)
}

func (w *World) applyPowerCreepIntent(user string, in PowerCreepIntent, now int64) {
	switch in.kind {
	case pcSpawn:
		w.spawnPowerCreep(user, in, now)
	case pcSuicide:
		if e := w.getEntityLocked(in.ID); e != nil && e.Type == TypePowerCreep && e.User == user {
			w.killPowerCreep(e, now)
		}
	case pcDelete:
		w.deletePowerCreep(user, in, now)
	case pcUpgrade:
		w.upgradePowerCreep(user, in)
	case pcCreate:
		w.createPowerCreep(user, in)
	case pcRename:
		w.renamePowerCreep(user, in)
	}
}

// deletePowerCreep is deletePowerCreep.js: the deletion is set for a day ahead, or cancelled.
func (w *World) deletePowerCreep(user string, in PowerCreepIntent, now int64) {
	pc := w.PowerCreeps[in.ID]
	if pc == nil || pc.User != user || pc.Spawned {
		return
	}
	if in.Cancel {
		pc.DeleteTime = 0
	} else if pc.DeleteTime == 0 {
		pc.DeleteTime = now + PowerCreepDeleteCooldown
	}
}

// renamePowerCreep is renamePowerCreep.js.
func (w *World) renamePowerCreep(user string, in PowerCreepIntent) {
	pc := w.PowerCreeps[in.ID]
	name := truncateName(in.Name)
	if pc == nil || pc.User != user || pc.Spawned || w.powerCreepNamedLocked(user, name) != nil {
		return
	}
	pc.Name = name
}

func truncateName(name string) string {
	if len(name) > powerCreepNameKeep {
		return name[:powerCreepNameKeep]
	}
	return name
}

// createPowerCreep is createPowerCreep.js. A name is checked against every power creep the
// player has, those made earlier this tick included.
func (w *World) createPowerCreep(user string, in PowerCreepIntent) {
	name := truncateName(in.Name)
	if w.FreePowerLevelsLocked(user) <= 0 || in.ClassName != PowerClassOperator || w.powerCreepNamedLocked(user, name) != nil {
		return
	}
	id := w.nextEntityID("pc")
	if w.PowerCreeps == nil {
		w.PowerCreeps = make(map[string]*PowerCreep)
	}
	w.PowerCreeps[id] = &PowerCreep{
		ID: id, User: user, Name: name, ClassName: in.ClassName,
		HitsMax: PowerCreepHitsPerLevel, StoreCapacity: PowerCreepCarryPerLevel,
		Powers: map[int]*PowerCreepPower{},
	}
}

// upgradePowerCreep is upgradePowerCreep.js: a level, 1,000 hits and 100 capacity, and a level
// of the power. A creep in the world gains them at once.
func (w *World) upgradePowerCreep(user string, in PowerCreepIntent) {
	pc := w.PowerCreeps[in.ID]
	if pc == nil || pc.User != user || w.FreePowerLevelsLocked(user) <= 0 || upgradeCode(pc, in.Power) != OK {
		return
	}
	if pc.Powers == nil {
		pc.Powers = map[int]*PowerCreepPower{}
	}
	if pc.Powers[in.Power] == nil {
		pc.Powers[in.Power] = &PowerCreepPower{}
	}
	pc.Powers[in.Power].Level++
	pc.Level++
	pc.HitsMax += PowerCreepHitsPerLevel
	pc.StoreCapacity += PowerCreepCarryPerLevel
	if e := w.getEntityLocked(pc.ID); e != nil && e.Type == TypePowerCreep {
		e.HitsMax, e.StoreCapacity = pc.HitsMax, pc.StoreCapacity
	}
}

// spawnPowerCreep is spawnPowerCreep.js: the creep appears on the power spawn's tile with full
// hits, unless a power creep already stands there. The reference also marks the spawn
// _justSpawned, as the creep it inserts is not among the objects it checks the tile against;
// here the creep is in the room at once, so the tile check covers it.
func (w *World) spawnPowerCreep(user string, in PowerCreepIntent, now int64) {
	s := w.getEntityLocked(in.ID)
	if s == nil || s.Type != StructurePowerSpawn || s.User != user {
		return
	}
	pc := w.PowerCreeps[in.CreepID]
	if pc == nil || pc.User != user || pc.Spawned || pc.SpawnCooldownTime > now {
		return
	}
	room := w.Rooms[s.Room]
	for _, e := range room.Entities {
		if e.Type == TypePowerCreep && e.X == s.X && e.Y == s.Y {
			return
		}
	}
	pc.Spawned, pc.DeleteTime = true, 0
	room.Entities[pc.ID] = &Entity{
		ID: pc.ID, Type: TypePowerCreep, Room: room.Name, X: s.X, Y: s.Y, User: user, Name: pc.Name,
		Hits: pc.HitsMax, HitsMax: pc.HitsMax, Store: map[string]int{}, StoreCapacity: pc.StoreCapacity,
		AgeTime: now + PowerCreepLifeTime,
	}
	if w.actorRooms != nil {
		w.actorRooms[pc.ID] = room.Name
	}
}

// killPowerCreep is _diePowerCreep.js: a tombstone for 500 ticks holding what the creep carried,
// a container on its tile taking what it can first; the creep leaves the world and may spawn
// again after the cooldown.
func (w *World) killPowerCreep(e *Entity, now int64) {
	room := w.Rooms[e.Room]
	if room == nil || room.Entities[e.ID] != e {
		return
	}
	var container *Entity
	for _, c := range room.Entities {
		if c.Type == StructureContainer && c.X == e.X && c.Y == e.Y {
			container = c
			break
		}
	}
	store := make(map[string]int, len(e.Store))
	for _, res := range sortedStoreKeys(e.Store) {
		amount := e.Store[res]
		if amount <= 0 {
			continue
		}
		if container != nil && container.Hits > 0 {
			amount -= container.AddStore(res, amount)
		}
		if amount > 0 {
			store[res] += amount
		}
	}
	id := w.nextEntityID("tomb")
	room.Entities[id] = &Entity{
		ID: id, Type: TypeTombstone, Room: room.Name, X: e.X, Y: e.Y, User: e.User,
		CreepID: e.ID, CreepName: e.Name, PowerCreepTomb: true,
		DeathTime: now, DecayTime: now + TombstoneDecayPowerCreep, Store: store,
	}
	delete(room.Entities, e.ID)
	if pc := w.PowerCreeps[e.ID]; pc != nil {
		pc.Spawned = false
		pc.SpawnCooldownTime = now + PowerCreepSpawnCooldown
	}
}

// deleteDuePowerCreeps is cronjobs.js deletePowerCreeps: a power creep whose deletion is due
// goes, and its owner's power total drops by what the formula there takes.
func (w *World) deleteDuePowerCreeps(now int64) {
	var due []string
	for id, pc := range w.PowerCreeps {
		if pc.DeleteTime > 0 && pc.DeleteTime < now {
			due = append(due, id)
		}
	}
	sort.Strings(due)
	for _, id := range due {
		user := w.PowerCreeps[id].User
		w.UserPower[user] -= powerDeleteChange(w.UserPower[user])
		delete(w.PowerCreeps, id)
	}
}

// powerDeleteChange is the power a deletion takes from a total of power.
func powerDeleteChange(power int) int {
	level, _, _ := GPLInfo(power)
	base := func(l int) float64 { return math.Pow(float64(l), PowerLevelPow) * PowerLevelMultiply }
	prev, cur, next := base(level-1), base(level), base(level+1)
	p := float64(power)
	return int(math.Round(p - prev - (p-cur)*(cur-prev)/(next-cur)))
}

// powerCreepEntitiesLocked is every power creep in the world, by ID.
func (w *World) powerCreepEntitiesLocked() []*Entity {
	var out []*Entity
	for _, r := range w.Rooms {
		for _, e := range r.Entities {
			if e.Type == TypePowerCreep {
				out = append(out, e)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// RenewRequest is PowerCreep.renew(target): a power bank or an active power spawn next to it
// gives the creep its full life again (power-creeps/renew.js).
type RenewRequest struct{ ActorID, TargetID string }

func (r RenewRequest) key() creepActionKey { return creepActionKey{r.ActorID, kindRenew} }

func (r RenewRequest) validate(v actorContext) int {
	target := v.room.Entities[r.TargetID]
	if target == nil || target.Type != StructurePowerBank && target.Type != StructurePowerSpawn {
		return ErrInvalidTarget
	}
	if target.Type == StructurePowerSpawn && !structureActive(v.room, target) {
		return ErrRCLNotEnough
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
		return ErrNotInRange
	}
	return OK
}

func (r RenewRequest) apply(a creepContext) {
	target := a.room.Entities[r.TargetID]
	if target == nil || target.Type != StructurePowerBank && target.Type != StructurePowerSpawn ||
		ChebyshevDist(a.actor.X, a.actor.Y, target.X, target.Y) > 1 ||
		target.Type == StructurePowerSpawn && !structureActive(a.room, target) {
		return
	}
	a.actor.AgeTime = a.w.GameTime - 1 + PowerCreepLifeTime
	a.actor.SetAction("healed", a.actor.X, a.actor.Y)
}

// powerCreepKinds is power-creeps/intents.js's creepActions, in its order, less move (movement).
var powerCreepKinds = []actionKind{kindUsePower, kindWithdraw, kindTransfer, kindSay, kindDrop, kindPickup, kindEnableRoom, kindRenew}

// applyPowerCreep runs a power creep's actions in power-creeps/intents.js's order; nothing
// blocks another.
func (o *objectIntents) applyPowerCreep(ctx creepContext) {
	for _, kind := range powerCreepKinds {
		if in := o.byKind[kind]; in != nil {
			in.apply(ctx)
		}
	}
}

// IsCreepLike reports whether e is a creep or a power creep: what moves, blocks as a creep and
// is healed.
func (e *Entity) IsCreepLike() bool { return e.Type == TypeCreep || e.Type == TypePowerCreep }

// PowerCreepStatus is one of a player's power creeps as the viewer lists it: its name and level,
// and, when it is in the world, its room, ticks to live and ops.
type PowerCreepStatus struct {
	Name, Room string
	Level      int
	Spawned    bool
	TTL, Ops   int
}

// UserPowerCreepsLocked is userID's power creeps by name. The caller holds the world's lock.
func (w *World) UserPowerCreepsLocked(userID string) []PowerCreepStatus {
	var out []PowerCreepStatus
	for _, pc := range w.PowerCreeps {
		if pc.User != userID {
			continue
		}
		st := PowerCreepStatus{Name: pc.Name, Level: pc.Level}
		if e := w.getEntityLocked(pc.ID); pc.Spawned && e != nil {
			st.Spawned, st.Room = true, e.Room
			st.TTL = max(int(e.AgeTime-w.GameTime), 0)
			st.Ops = e.Store[ResourceOps]
		}
		out = append(out, st)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
