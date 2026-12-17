package engine

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// WorldState is a JSON-serializable snapshot of the complete simulation World.
type WorldState struct {
	GameTime   int64             `json:"gameTime"`
	Users      map[string]string `json:"users"`
	UserByName map[string]string `json:"userByName"`
	UserGCL    map[string]int    `json:"userGcl,omitempty"`
	UserPower  map[string]int    `json:"userPower,omitempty"`
	// PowerCreeps is every player's power creeps, in the world or not.
	PowerCreeps map[string]*PowerCreep `json:"powerCreeps,omitempty"`
	NextID      uint64                 `json:"nextId"`
	Status      string                 `json:"status,omitempty"`
	Rooms       []RoomState            `json:"rooms"`
	// Flags are each user's flags, sorted by name.
	Flags map[string][]Flag `json:"flags,omitempty"`
	// Transactions are the terminal sends and deals that landed, oldest first.
	Transactions []Transaction `json:"transactions,omitempty"`
	// Credits are each user's credits, in millicredits.
	Credits map[string]int64 `json:"credits,omitempty"`
	// Orders are the market's orders, by ID.
	Orders []Order `json:"orders,omitempty"`
	// MarketDays are the player sales the market history averages.
	MarketDays []MarketDay `json:"marketDays,omitempty"`
	// Events are the event feed's last maxWorldEvents events, oldest first.
	Events []WorldEvent `json:"events,omitempty"`
	// Segments are each user's RawMemory segments.
	Segments map[string]SegmentState `json:"segments,omitempty"`
	// Invaders turns on invader raids.
	Invaders bool `json:"invaders,omitempty"`
	// Strongholds turns on stronghold generation.
	Strongholds bool `json:"strongholds,omitempty"`
	// KeeperRooms lays out newly generated sector-centre rooms with source keepers.
	KeeperRooms bool `json:"keeperRooms,omitempty"`
	// HighwayRooms lays out newly generated highway rooms empty.
	HighwayRooms bool `json:"highwayRooms,omitempty"`
	// MapSeed lays out the minerals of newly generated rooms.
	MapSeed int64 `json:"mapSeed,omitempty"`
	// Bounds is the rectangle of rooms the world holds; absent in saves from before them.
	Bounds *Bounds `json:"bounds,omitempty"`
}

// RoomState is a JSON-serializable snapshot of a single Room.
type RoomState struct {
	Name     string        `json:"name"`
	Terrain  string        `json:"terrain"`
	Entities []EntityState `json:"entities"`

	InvaderGoal int `json:"invaderGoal,omitempty"`
	// PowerBankTime is when the room gets its next power bank.
	PowerBankTime int64 `json:"powerBankTime,omitempty"`
}

// EntityState is a JSON-serializable snapshot of a single Entity.
type EntityState struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Room string `json:"room"`
	X    int    `json:"x"`
	Y    int    `json:"y"`
	User string `json:"user,omitempty"`
	Name string `json:"name,omitempty"`

	Hits    int `json:"hits,omitempty"`
	HitsMax int `json:"hitsMax,omitempty"`
	// HalfHit is the half hit a power bank's hit-back left owing (powerbanks.go).
	HalfHit bool `json:"halfHit,omitempty"`
	// ObserveRoom is the room an observer's owner sees this turn.
	ObserveRoom string `json:"observeRoom,omitempty"`
	// LastObserved is the room an observer last observed, at LastObservedTime.
	LastObserved     string `json:"lastObserved,omitempty"`
	LastObservedTime int64  `json:"lastObservedTime,omitempty"`

	Store                 map[string]int `json:"store,omitempty"`
	StoreCapacity         int            `json:"storeCapacity,omitempty"`
	StoreCapacityResource map[string]int `json:"storeCapacityResource,omitempty"`

	// Creep fields
	Body     []BodyPart `json:"body,omitempty"`
	Fatigue  int        `json:"fatigue,omitempty"`
	AgeTime  int64      `json:"ageTime,omitempty"`
	Spawning bool       `json:"spawning,omitempty"`
	SayText  string     `json:"sayText,omitempty"`

	// Spawn fields
	SpawningInfo *SpawningInfo `json:"spawningInfo,omitempty"`

	// Source fields
	Energy               int   `json:"energy,omitempty"`
	EnergyCapacity       int   `json:"energyCapacity,omitempty"`
	NextRegenerationTime int64 `json:"nextRegenerationTime,omitempty"`

	// Mineral fields
	MineralType   string `json:"mineralType,omitempty"`
	MineralAmount int    `json:"mineralAmount,omitempty"`
	Density       int    `json:"density,omitempty"`

	DepositType string `json:"depositType,omitempty"`
	Harvested   int    `json:"harvested,omitempty"`

	InvaderHarvested int   `json:"invaderHarvested,omitempty"`
	NextSpawnTime    int64 `json:"nextSpawnTime,omitempty"`

	// Controller / ConstructionSite fields
	Level              int    `json:"level,omitempty"`
	Progress           int    `json:"progress,omitempty"`
	ProgressTotal      int    `json:"progressTotal,omitempty"`
	DowngradeTime      int64  `json:"downgradeTime,omitempty"`
	SafeMode           int64  `json:"safeMode,omitempty"`
	SafeModeAvailable  int    `json:"safeModeAvailable,omitempty"`
	SafeModeCooldown   int64  `json:"safeModeCooldown,omitempty"`
	IsPowerEnabled     bool   `json:"isPowerEnabled,omitempty"`
	ReservationUser    string `json:"reservationUser,omitempty"`
	ReservationEndTime int64  `json:"reservationEndTime,omitempty"`
	UpgradeBlocked     int64  `json:"upgradeBlocked,omitempty"`
	StructureType      string `json:"structureType,omitempty"`

	// Dropped resource fields
	ResourceType string `json:"resourceType,omitempty"`
	Amount       int    `json:"amount,omitempty"`

	// Tombstone fields
	CreepID   string `json:"creepId,omitempty"`
	CreepName string `json:"creepName,omitempty"`
	// PowerCreepTomb marks a power creep's tombstone.
	PowerCreepTomb bool  `json:"powerCreepTomb,omitempty"`
	DeathTime      int64 `json:"deathTime,omitempty"`
	DecayTime      int64 `json:"decayTime,omitempty"`

	Ruin        *RuinInfo `json:"ruin,omitempty"`
	DestroyTime int64     `json:"destroyTime,omitempty"`
	Effects     []Effect  `json:"effects,omitempty"`
	Core        *CoreInfo `json:"core,omitempty"`

	StrongholdID string `json:"strongholdId,omitempty"`
	IsPublic     bool   `json:"isPublic,omitempty"`
	HitsTarget   int    `json:"hitsTarget,omitempty"`

	// Decay / Cooldown
	NextDecayTime int64          `json:"nextDecayTime,omitempty"`
	Cooldown      int            `json:"cooldown,omitempty"`
	CooldownTime  int64          `json:"cooldownTime,omitempty"`
	LabProduct    string         `json:"labProduct,omitempty"`
	Made          map[string]int `json:"made,omitempty"`
	Used          map[string]int `json:"used,omitempty"`
	HarvestedBy   map[string]int `json:"harvestedBy,omitempty"`

	// Per-tick action log
	ActionLog map[string]ActionTarget `json:"actionLog,omitempty"`

	NPC *NPCMemory `json:"npc,omitempty"`
}

func cloneBounds(b *Bounds) *Bounds {
	if b == nil {
		return nil
	}
	c := *b
	return &c
}

func cloneStringMap(src map[string]string) map[string]string {
	dst := make(map[string]string, len(src))
	maps.Copy(dst, src)
	return dst
}

func cloneIntMap(src map[string]int) map[string]int {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]int, len(src))
	maps.Copy(dst, src)
	return dst
}

func cloneActionLog(src map[string]ActionTarget) map[string]ActionTarget {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]ActionTarget, len(src))
	maps.Copy(dst, src)
	return dst
}

func cloneBody(src []BodyPart) []BodyPart {
	if len(src) == 0 {
		return nil
	}
	dst := make([]BodyPart, len(src))
	copy(dst, src)
	return dst
}

func cloneSpawningInfo(src *SpawningInfo) *SpawningInfo {
	if src == nil {
		return nil
	}
	cp := *src
	if len(src.Directions) > 0 {
		cp.Directions = make([]int, len(src.Directions))
		copy(cp.Directions, src.Directions)
	}
	return &cp
}

func entityToState(e *Entity) EntityState {
	return EntityState{
		ID:                    e.ID,
		Type:                  e.Type,
		Room:                  e.Room,
		X:                     e.X,
		Y:                     e.Y,
		User:                  e.User,
		Name:                  e.Name,
		Hits:                  e.Hits,
		HitsMax:               e.HitsMax,
		HalfHit:               e.HalfHit,
		ObserveRoom:           e.ObserveRoom,
		LastObserved:          e.LastObserved,
		LastObservedTime:      e.LastObservedTime,
		Store:                 cloneIntMap(e.Store),
		StoreCapacity:         e.StoreCapacity,
		StoreCapacityResource: cloneIntMap(e.StoreCapacityResource),
		Body:                  cloneBody(e.Body),
		Fatigue:               e.Fatigue,
		AgeTime:               e.AgeTime,
		Spawning:              e.Spawning,
		SayText:               e.SayText,
		SpawningInfo:          cloneSpawningInfo(e.SpawningInfo),
		Energy:                e.Energy,
		EnergyCapacity:        e.EnergyCapacity,
		NextRegenerationTime:  e.NextRegenerationTime,
		MineralType:           e.MineralType,
		MineralAmount:         e.MineralAmount,
		Density:               e.Density,
		DepositType:           e.DepositType,
		Harvested:             e.Harvested,
		InvaderHarvested:      e.InvaderHarvested,
		NextSpawnTime:         e.NextSpawnTime,
		Level:                 e.Level,
		Progress:              e.Progress,
		ProgressTotal:         e.ProgressTotal,
		DowngradeTime:         e.DowngradeTime,
		SafeMode:              e.SafeMode,
		SafeModeAvailable:     e.SafeModeAvailable,
		SafeModeCooldown:      e.SafeModeCooldown,
		IsPowerEnabled:        e.IsPowerEnabled,
		ReservationUser:       e.ReservationUser,
		ReservationEndTime:    e.ReservationEndTime,
		UpgradeBlocked:        e.UpgradeBlocked,
		StructureType:         e.StructureType,
		ResourceType:          e.ResourceType,
		Amount:                e.Amount,
		CreepID:               e.CreepID,
		CreepName:             e.CreepName,
		PowerCreepTomb:        e.PowerCreepTomb,
		DeathTime:             e.DeathTime,
		DecayTime:             e.DecayTime,
		Ruin:                  cloneRuinInfo(e.Ruin),
		DestroyTime:           e.DestroyTime,
		Effects:               cloneEffects(e.Effects),
		Core:                  cloneCoreInfo(e.Core),
		StrongholdID:          e.StrongholdID,
		IsPublic:              e.IsPublic,
		HitsTarget:            e.HitsTarget,
		NextDecayTime:         e.NextDecayTime,
		CooldownTime:          e.CooldownTime,
		LabProduct:            e.LabProduct,
		Made:                  maps.Clone(e.Made),
		Used:                  maps.Clone(e.Used),
		HarvestedBy:           maps.Clone(e.HarvestedBy),
		Cooldown:              e.Cooldown,
		ActionLog:             cloneActionLog(e.ActionLog),
		NPC:                   cloneNPCMemory(e.NPC),
	}
}

func stateToEntity(es EntityState) *Entity {
	if es.Type == TypeMineral {
		es.Density = densityOrDefault(es.Density)
	}
	return &Entity{
		ID:                    es.ID,
		Type:                  es.Type,
		Room:                  es.Room,
		X:                     es.X,
		Y:                     es.Y,
		User:                  es.User,
		Name:                  es.Name,
		Hits:                  es.Hits,
		HitsMax:               es.HitsMax,
		HalfHit:               es.HalfHit,
		ObserveRoom:           es.ObserveRoom,
		LastObserved:          es.LastObserved,
		LastObservedTime:      es.LastObservedTime,
		Store:                 cloneIntMap(es.Store),
		StoreCapacity:         es.StoreCapacity,
		StoreCapacityResource: cloneIntMap(es.StoreCapacityResource),
		Body:                  cloneBody(es.Body),
		Fatigue:               es.Fatigue,
		AgeTime:               es.AgeTime,
		Spawning:              es.Spawning,
		SayText:               es.SayText,
		SpawningInfo:          cloneSpawningInfo(es.SpawningInfo),
		Energy:                es.Energy,
		EnergyCapacity:        es.EnergyCapacity,
		NextRegenerationTime:  es.NextRegenerationTime,
		MineralType:           es.MineralType,
		MineralAmount:         es.MineralAmount,
		Density:               es.Density,
		DepositType:           es.DepositType,
		Harvested:             es.Harvested,
		InvaderHarvested:      es.InvaderHarvested,
		NextSpawnTime:         es.NextSpawnTime,
		Level:                 es.Level,
		Progress:              es.Progress,
		ProgressTotal:         es.ProgressTotal,
		DowngradeTime:         es.DowngradeTime,
		SafeMode:              es.SafeMode,
		SafeModeAvailable:     es.SafeModeAvailable,
		SafeModeCooldown:      es.SafeModeCooldown,
		IsPowerEnabled:        es.IsPowerEnabled,
		ReservationUser:       es.ReservationUser,
		ReservationEndTime:    es.ReservationEndTime,
		UpgradeBlocked:        es.UpgradeBlocked,
		StructureType:         es.StructureType,
		ResourceType:          es.ResourceType,
		Amount:                es.Amount,
		CreepID:               es.CreepID,
		CreepName:             es.CreepName,
		PowerCreepTomb:        es.PowerCreepTomb,
		DeathTime:             es.DeathTime,
		DecayTime:             es.DecayTime,
		Ruin:                  cloneRuinInfo(es.Ruin),
		DestroyTime:           es.DestroyTime,
		Effects:               cloneEffects(es.Effects),
		Core:                  cloneCoreInfo(es.Core),
		StrongholdID:          es.StrongholdID,
		IsPublic:              es.IsPublic,
		HitsTarget:            es.HitsTarget,
		NextDecayTime:         es.NextDecayTime,
		CooldownTime:          es.CooldownTime,
		LabProduct:            es.LabProduct,
		Made:                  maps.Clone(es.Made),
		Used:                  maps.Clone(es.Used),
		HarvestedBy:           maps.Clone(es.HarvestedBy),
		Cooldown:              es.Cooldown,
		ActionLog:             cloneActionLog(es.ActionLog),
		NPC:                   cloneNPCMemory(es.NPC),
	}
}

// ExportState returns a deep-copied, JSON-serializable snapshot of the entire World.
func (w *World) ExportState() WorldState {
	w.mu.RLock()
	defer w.mu.RUnlock()

	roomNames := make([]string, 0, len(w.Rooms))
	for name := range w.Rooms {
		roomNames = append(roomNames, name)
	}
	sort.Strings(roomNames)

	rooms := make([]RoomState, 0, len(roomNames))
	for _, name := range roomNames {
		r := w.Rooms[name]
		if r == nil {
			continue
		}
		ids := make([]string, 0, len(r.Entities))
		for id := range r.Entities {
			ids = append(ids, id)
		}
		sort.Strings(ids)

		entities := make([]EntityState, 0, len(ids))
		for _, id := range ids {
			if e := r.Entities[id]; e != nil {
				entities = append(entities, entityToState(e))
			}
		}

		rooms = append(rooms, RoomState{
			Name:          r.Name,
			Terrain:       r.TerrainString(),
			Entities:      entities,
			InvaderGoal:   r.InvaderGoal,
			PowerBankTime: r.PowerBankTime,
		})
	}

	return WorldState{
		GameTime:     w.GameTime,
		Users:        cloneStringMap(w.Users),
		UserByName:   cloneStringMap(w.UserByName),
		UserGCL:      cloneIntMap(w.UserGCL),
		UserPower:    cloneIntMap(w.UserPower),
		PowerCreeps:  clonePowerCreeps(w.PowerCreeps),
		NextID:       w.nextID,
		Status:       w.Status,
		Rooms:        rooms,
		Flags:        w.flagsState(),
		Transactions: slices.Clone(w.Transactions),
		Credits:      creditsState(w.credits),
		Orders:       w.ordersState(),
		MarketDays:   slices.Clone(w.marketDays),
		Events:       slices.Clone(w.events),
		Segments:     w.segmentsState(),
		Invaders:     w.Invaders,
		Strongholds:  w.Strongholds,
		KeeperRooms:  w.KeeperRooms,
		HighwayRooms: w.HighwayRooms,
		MapSeed:      w.MapSeed,
		Bounds:       cloneBounds(w.Bounds),
	}
}

func (w *World) flagsState() map[string][]Flag {
	if len(w.flags) == 0 {
		return nil
	}
	out := make(map[string][]Flag, len(w.flags))
	for user := range w.flags {
		if fl := w.userFlagsLocked(user); len(fl) > 0 {
			out[user] = fl
		}
	}
	return out
}

func flagsFromState(st map[string][]Flag) map[string]map[string]Flag {
	out := make(map[string]map[string]Flag, len(st))
	for user, list := range st {
		m := make(map[string]Flag, len(list))
		for _, f := range list {
			m[f.Name] = f
		}
		out[user] = m
	}
	return out
}

func parseIDNumericSuffix(id string) uint64 {
	if id == "" {
		return 0
	}
	// Check after the last '_' (e.g. "creep_000042") or after leading 'u' (e.g. "u5").
	suffix := ""
	if idx := strings.LastIndexByte(id, '_'); idx >= 0 && idx+1 < len(id) {
		suffix = id[idx+1:]
	} else if len(id) > 1 && id[0] == 'u' {
		suffix = id[1:]
	} else {
		return 0
	}
	v, err := strconv.ParseUint(suffix, 10, 64)
	if err != nil {
		return 0
	}
	return v
}

// ImportState replaces the World's simulation state with st.
func (w *World) ImportState(st WorldState) error {
	var maxID uint64
	newRooms := make(map[string]*Room, len(st.Rooms))
	maxID, err := restoreRooms(st, maxID, newRooms)
	if err != nil {
		return err
	}

	users := cloneStringMap(st.Users)
	userByName := cloneStringMap(st.UserByName)
	for id, name := range users {
		if _, ok := userByName[name]; !ok {
			userByName[name] = id
		}
	}
	for name, id := range userByName {
		if _, ok := users[id]; !ok {
			users[id] = name
		}
	}
	for id := range users {
		if n := parseIDNumericSuffix(id); n > maxID {
			maxID = n
		}
	}

	nextID := max(maxID, st.NextID)

	w.mu.Lock()
	defer w.mu.Unlock()

	w.GameTime = st.GameTime
	w.Users = users
	w.UserByName = userByName
	w.UserGCL = cloneIntMap(st.UserGCL)
	w.UserPower = cloneIntMap(st.UserPower)
	w.PowerCreeps = clonePowerCreeps(st.PowerCreeps)
	if w.UserGCL == nil {
		w.UserGCL = make(map[string]int)
	}
	w.nextID = nextID
	if st.Status != "" {
		w.Status = st.Status
	}
	w.Rooms = newRooms
	w.roomOrder, w.npcMarket = nil, nil
	w.flags = flagsFromState(st.Flags)
	w.Transactions = slices.Clone(st.Transactions)
	w.credits = maps.Clone(st.Credits)
	w.orders = make(map[string]*Order, len(st.Orders))
	for _, o := range st.Orders {
		w.orders[o.ID] = &o
	}
	w.marketDays = slices.Clone(st.MarketDays)
	w.Invaders = st.Invaders
	w.Strongholds = st.Strongholds
	w.KeeperRooms = st.KeeperRooms
	w.HighwayRooms = st.HighwayRooms
	w.MapSeed = st.MapSeed
	w.Bounds = cloneBounds(st.Bounds)
	w.segMu.Lock()
	w.segments = segmentsFromState(st.Segments)
	w.segMu.Unlock()
	w.pending = nil
	w.restoreEvents(st.Events)

	return nil
}

func restoreRooms(st WorldState, maxID uint64, newRooms map[string]*Room) (uint64, error) {
	for _, rs := range st.Rooms {
		roomName := strings.ToUpper(strings.TrimSpace(rs.Name))
		if roomName == "" {
			return 0, fmt.Errorf("import state: room with empty name")
		}
		if len(rs.Terrain) != 0 && len(rs.Terrain) != RoomSize*RoomSize {
			return 0, fmt.Errorf("import state: room %q terrain length %d, want %d", roomName, len(rs.Terrain), RoomSize*RoomSize)
		}

		room := &Room{
			Name:          roomName,
			Entities:      make(map[string]*Entity, len(rs.Entities)),
			InvaderGoal:   rs.InvaderGoal,
			PowerBankTime: rs.PowerBankTime,
		}
		for i := 0; i < len(rs.Terrain) && i < RoomSize*RoomSize; i++ {
			switch rs.Terrain[i] {
			case '1', '3':
				room.Terrain[i] = TerrainMaskWall
			case '2':
				room.Terrain[i] = TerrainMaskSwamp
			default:
				room.Terrain[i] = TerrainMaskPlain
			}
		}
		for _, es := range rs.Entities {
			if es.ID == "" {
				continue
			}
			if !InBounds(es.X, es.Y) {
				return 0, fmt.Errorf("import state: entity %q in room %q has out-of-bounds coords (%d,%d)", es.ID, roomName, es.X, es.Y)
			}
			e := stateToEntity(es)
			e.Room = roomName
			room.Entities[e.ID] = e
			if n := parseIDNumericSuffix(e.ID); n > maxID {
				maxID = n
			}
		}
		newRooms[roomName] = room
	}
	return maxID, nil
}

// ordersState is the market's orders by ID, for WorldState.
func (w *World) ordersState() []Order {
	if len(w.orders) == 0 {
		return nil
	}
	out := make([]Order, 0, len(w.orders))
	for _, o := range w.orders {
		out = append(out, *o)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// creditsState is credits for WorldState: nil when empty, as a load leaves it.
func creditsState(c map[string]int64) map[string]int64 {
	if len(c) == 0 {
		return nil
	}
	return maps.Clone(c)
}

// restoreEvents takes a save's events, the newest maxWorldEvents of them, and numbers the next
// event after the newest; a save without events starts the feed empty and numbering afresh.
func (w *World) restoreEvents(events []WorldEvent) {
	if len(events) > maxWorldEvents {
		events = events[len(events)-maxWorldEvents:]
	}
	w.restores++
	w.events = slices.Clone(events)
	w.eventSeq = 0
	for _, ev := range w.events {
		w.eventSeq = max(w.eventSeq, ev.ID)
	}
}

// Restores is how many saves have been restored into the world.
func (w *World) Restores() uint64 {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.restores
}
