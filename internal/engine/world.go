package engine

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"sort"
	"strings"
	"sync"

	"go-screeps/internal/screeps"
)

// ActionTarget records the target tile of an action performed during the tick.
type ActionTarget struct {
	X int
	Y int
	// Pair is set for an action on two tiles, as a lab's reaction with its
	// two reagent labs: X2, Y2 is the second, as actionLog's x2, y2 in Screeps.
	Pair   bool `json:",omitempty"`
	X2, Y2 int  `json:",omitempty"`
}

// Entity represents any live game object inside a room.
type Entity struct {
	ID   string
	Type string
	Room string
	X    int
	Y    int
	User string
	Name string

	Hits    int
	HitsMax int
	// HalfHit is half a hit of damage owed: a power bank strikes back with half the damage it
	// takes, which the reference keeps as a fractional hits value (powerbanks.go).
	HalfHit bool

	Store                 map[string]int
	StoreCapacity         int
	StoreCapacityResource map[string]int

	// Creep fields
	Body     []BodyPart
	Fatigue  int
	AgeTime  int64
	Spawning bool
	SayText  string
	// ObserveRoom is the room an observer's owner sees this turn (observer.go).
	ObserveRoom string
	// LastObserved is the room an observer last observed, at LastObservedTime, for the viewer.
	LastObserved     string
	LastObservedTime int64

	// Spawn fields
	SpawningInfo *SpawningInfo

	// Source fields
	Energy               int
	EnergyCapacity       int
	NextRegenerationTime int64

	// Mineral fields
	MineralType   string
	MineralAmount int
	Density       int // DENSITY_*

	// InvaderHarvested is the energy harvested from a source since the room's last raid.
	InvaderHarvested int

	// Deposit fields (deposits.go): its resource and how much it has given; its cooldown ends at
	// CooldownTime and it goes at DecayTime. depositCooldown is a harvest's cooldown, started in
	// the passive tick (the reference's _cooldown).
	DepositType     string
	Harvested       int
	depositCooldown int

	// NextSpawnTime is when a keeper lair replaces its keeper, 0 while none is due.
	NextSpawnTime int64

	extracted bool // an extractor harvested through this tick (minerals.go)

	// Controller / ConstructionSite fields
	Level             int
	Progress          int
	ProgressTotal     int
	DowngradeTime     int64
	SafeMode          int64
	SafeModeAvailable int
	SafeModeCooldown  int64
	// IsPowerEnabled is a controller a power creep has enabled for powers (enableRoom).
	IsPowerEnabled     bool
	ReservationUser    string
	ReservationEndTime int64
	UpgradeBlocked     int64
	StructureType      string // for constructionSite

	// Dropped resource fields
	ResourceType string
	Amount       int

	// Tombstone fields
	CreepID   string
	CreepName string
	// PowerCreepTomb marks a power creep's tombstone.
	PowerCreepTomb bool
	DeathTime      int64
	DecayTime      int64 // tombstones and ruins

	// Ruin fields (ruins.go)
	Ruin        *RuinInfo
	DestroyTime int64

	// Effects (effects.go)
	Effects []Effect

	// Invader core fields (invader_core.go)
	Core *CoreInfo

	// StrongholdID ties a stronghold's core, structures and creeps together (strongholds.go).
	StrongholdID string
	// IsPublic lets every creep through a rampart, as a stronghold's are before it deploys.
	IsPublic bool
	// HitsTarget is the hit-point target stronghold ramparts are fortified up to (fortifier AI).
	HitsTarget int

	// Decay / Cooldown
	NextDecayTime int64
	Cooldown      int
	// CooldownTime is the tick a terminal's cooldown ends (cooldownTime).
	CooldownTime int64

	// Off marks a spawn or extension beyond its controller's allowance
	// (_calc_spawns.js), recomputed at the start of each tick: it holds energy
	// but neither counts toward the room's energy nor is drawn from.
	Off bool

	// Lab or factory: the product it last made, so a new one is an event (EventLab,
	// EventFactory).
	LabProduct string
	// Factory or lab: the units it has made of each product, and used of each input, since it
	// was built (manufacturing.go).
	Made, Used map[string]int
	// Deposit: the units each user's creeps have harvested from it, by user ID.
	HarvestedBy map[string]int

	// Per-tick action log for renderer beams
	ActionLog map[string]ActionTarget
	// The last tick's actions it logged and that tick, for a viewer that samples the world less
	// often than it ticks; not saved.
	recentActions map[string]ActionTarget
	recentTick    int64
	recentX       int
	recentY       int

	// NPC creep memory (npc.go)
	NPC *NPCMemory

	// Controller: energy upgraded into it this tick (the reference's _upgraded), read and
	// cleared by tickController.
	upgraded int
	// Controller: the upgradeBlocked an attackController set this tick (the reference's
	// _upgradeBlocked), stored by tickController so every attacker in the tick counts.
	upgradeBlockedNext int64

	// Creep: where its energy came from, for the viewer's energy flows; not saved.
	energyFrom  FlowEnd
	mineralFrom FlowEnd // where it got the last resource other than energy it holds
	// Terminal: the send terminal/send.js kept this tick for the global phase; not saved.
	send *TerminalSendRequest
}

// SetAction logs an action target for the current tick (used by viewer action beams).
func (e *Entity) SetAction(action string, x, y int) {
	if e.ActionLog == nil {
		e.ActionLog = make(map[string]ActionTarget)
	}
	e.ActionLog[action] = ActionTarget{X: x, Y: y}
}

// SetActionPair logs an action on two tiles for the current tick, as a lab
// logs its reaction with both reagent labs.
func (e *Entity) SetActionPair(action string, x1, y1, x2, y2 int) {
	e.SetAction(action, x1, y1)
	e.ActionLog[action] = ActionTarget{X: x1, Y: y1, Pair: true, X2: x2, Y2: y2}
}

// Room holds the 50x50 terrain grid, entities, and visuals for a single Screeps room.
type Room struct {
	passiveIDs     []string // sorted, refreshed under the world write lock
	Name           string
	Terrain        [RoomSize * RoomSize]uint8 // 0=plain, 1=wall, 2=swamp
	Entities       map[string]*Entity
	Visuals        []screeps.VisualOp
	pendingVisuals []screeps.VisualOp
	events         []RoomEvent // the last tick's event log; see events.go
	// InvaderGoal is the energy harvested that brings the next raid; 0 is InvadersEnergyGoal.
	InvaderGoal int
	// PowerBankTime is when genPowerBanks next puts a bank here, 0 until it first sees the room.
	PowerBankTime int64
}

// World holds the complete simulation state across all rooms.
type World struct {
	// Hints rebuilt while resetting per-tick action logs. Validate on lookup:
	// movement, imports and tests may replace room contents between steps.
	actorRooms map[string]string
	mu         sync.RWMutex
	GameTime   int64
	Rooms      map[string]*Room
	Users      map[string]string // userID -> username
	UserByName map[string]string // username -> userID
	UserGCL    map[string]int    // userID -> total upgrade energy contributed to GCL
	UserPower  map[string]int    // userID -> power processed, which sets GPL
	// PowerCreeps is every player's power creeps, in the world or not, by ID (powercreeps.go).
	PowerCreeps map[string]*PowerCreep
	Status      string

	nextID uint64
	// roomOrder is the rooms' names in order, and npcMarket the NPC market's rooms, both kept
	// while the room count holds (rest.go); a load clears them.
	roomOrder []string
	npcMarket []string
	output    map[string]*ColonyOutput
	energy    map[string]*EnergyLedger
	npcs      map[string]NPCController // NPC user -> controller (npc.go); not persisted
	// flows are this tick's energy flows, for the viewer.
	flows []EnergyFlow
	// corePretick, if set, replaces the stronghold AI's pretick for every core (tests).
	corePretick func(v *NPCView, core *Entity)

	// Invaders turns on invader raids (invaders.go).
	Invaders bool
	// Strongholds turns on stronghold generation (strongholds.go).
	Strongholds bool
	// KeeperRooms makes GenerateRoom lay out sector-centre rooms with source keepers
	// (keepers.go). New worlds have it; saves from before it don't.
	KeeperRooms bool
	// HighwayRooms makes GenerateRoom lay out rooms on a highway with no controller, sources or
	// mineral (room_generation.go). New worlds have it; saves from before it don't.
	HighwayRooms bool
	// MapSeed lays out which mineral each generated room has (RoomMineral).
	MapSeed int64
	// Bounds is the rectangle of rooms the world holds (bounds.go); nil holds every room.
	Bounds *Bounds
	// Bots queue intents concurrently while holding only the read lock, so
	// pending (and every room's pendingVisuals) is guarded by pendingMu. Step
	// and restore drain or reset them under the write lock, which already
	// excludes every queuer.
	pendingMu sync.Mutex
	pending   map[string]*pendingRequests // by userID
	events    []WorldEvent
	eventSeq  uint64
	// restores counts the saves restored into the world (ImportState), for viewers
	// that must tell a restored feed's events from new ones.
	restores uint64
	// flags are each user's flags by name (flags.go).
	flags map[string]map[string]Flag
	// Transactions are the terminal sends and deals that landed, oldest first (terminal.go).
	Transactions []Transaction
	// credits are each user's credits in millicredits; orders the market's orders by ID;
	// marketDays the player sales getHistory averages (market.go).
	credits map[string]int64
	// priceShock scales a resource's NPC prices, from the sandbox; not saved with the world.
	priceShock map[string]float64
	orders     map[string]*Order
	marketDays []MarketDay
	// segments are each user's RawMemory segments (segments.go), guarded by segMu.
	segMu    sync.Mutex
	segments map[string]*SegmentState
	// pulls holds this tick's Creep.pull links, set by the pull actions and read by movement.
	pulls pullLinks
}

// WorldEvent records a high-signal colony or combat milestone in the simulation.
type WorldEvent struct {
	ID          uint64 `json:"id"`
	Actor       string `json:"actor,omitempty"`
	SubjectType string `json:"subjectType,omitempty"`
	SubjectName string `json:"subjectName,omitempty"`
	X           int    `json:"x,omitempty"`
	Y           int    `json:"y,omitempty"`
	HasTile     bool   `json:"hasTile,omitempty"`
	Tick        int64  `json:"tick"`
	Room        string `json:"room,omitempty"`
	Kind        string `json:"kind"` // "combat", "raid", "build", "rcl", "danger", "spawn", "trade", "extract", "lab"
	Message     string `json:"message"`
}

const maxWorldEvents = 60

// recordEventLocked appends an event to the rolling ring buffer (caller must hold w.mu.Lock).
func (w *World) recordEventLocked(room, kind, msg string, subject *Entity) {
	w.eventSeq++
	ev := WorldEvent{
		ID:      w.eventSeq,
		Tick:    w.GameTime,
		Room:    room,
		Kind:    kind,
		Message: msg,
	}
	if subject != nil {
		ev.Actor, ev.SubjectType = w.userNameLocked(subject.User), subject.Type
		ev.SubjectName = subject.Name
		ev.X, ev.Y, ev.HasTile = subject.X, subject.Y, true
	}
	w.events = append(w.events, ev)
	if len(w.events) > maxWorldEvents {
		w.events = w.events[len(w.events)-maxWorldEvents:]
	}
}

// RecentEvents returns up to limit most recent world events (newest first).
func (w *World) RecentEvents(limit int) []WorldEvent {
	w.mu.RLock()
	defer w.mu.RUnlock()
	n := len(w.events)
	if n == 0 {
		return nil
	}
	if limit <= 0 || limit > n {
		limit = n
	}
	out := make([]WorldEvent, limit)
	for i := 0; i < limit; i++ {
		out[i] = w.events[n-1-i]
	}
	return out
}

func (w *World) userNameLocked(userID string) string {
	if userID == "" {
		return "Neutral"
	}
	if name, ok := w.Users[userID]; ok && name != "" {
		return name
	}
	return userID
}

// NewWorld creates an empty simulation world.
func NewWorld() *World {
	return &World{
		GameTime: 1,
		Rooms:    make(map[string]*Room),
		Users: map[string]string{
			"2": "Invader",
			"3": "Source Keeper",
		},
		UserByName: map[string]string{
			"Invader":       "2",
			"Source Keeper": "3",
		},
		UserGCL:     make(map[string]int),
		UserPower:   make(map[string]int),
		PowerCreeps: make(map[string]*PowerCreep),
		Status:      "Local Simulation",
		npcs:        map[string]NPCController{InvaderUserID: invaderAI{}, KeeperUserID: keeperAI{}},

		KeeperRooms:  true,
		HighwayRooms: true,
	}
}

// RLock acquires the world's read lock.
func (w *World) RLock() { w.mu.RLock() }

// RUnlock releases the world's read lock.
func (w *World) RUnlock() { w.mu.RUnlock() }

// Lock acquires the world's write lock.
func (w *World) Lock() { w.mu.Lock() }

// Unlock releases the world's write lock.
func (w *World) Unlock() { w.mu.Unlock() }

// SetStatus sets the status string reported in Snapshots.
func (w *World) SetStatus(status string) {
	w.mu.Lock()
	w.Status = status
	w.mu.Unlock()
}

// nextEntityID generates a deterministic unique entity ID (caller must hold w.mu.Lock).
func (w *World) nextEntityID(prefix string) string {
	w.nextID++
	return fmt.Sprintf("%s_%06d", prefix, w.nextID)
}

// EnsureUser returns the userID for username, creating a new user entry if not present.
func (w *World) EnsureUser(username string) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.ensureUserLocked(username)
}

func (w *World) ensureUserLocked(username string) string {
	if w.UserByName != nil {
		if id, ok := w.UserByName[username]; ok {
			return id
		}
	}
	for id, name := range w.Users {
		if name == username {
			if w.UserByName == nil {
				w.UserByName = make(map[string]string)
			}
			w.UserByName[username] = id
			return id
		}
	}
	w.nextID++
	id := fmt.Sprintf("u%d", w.nextID)
	w.Users[id] = username
	if w.UserByName == nil {
		w.UserByName = make(map[string]string)
	}
	w.UserByName[username] = id
	return id
}

// GetRoom returns the live internal *Room pointer by name (case-insensitive), or nil.
// Callers inspecting or mutating the returned Room concurrently with Step() must hold w.RLock()
// (or w.Lock() for writes); for a race-free copy, use Snapshot() or ExportState().
func (w *World) GetRoom(name string) *Room {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.Rooms[strings.ToUpper(strings.TrimSpace(name))]
}

// RoomNames returns a sorted list of all loaded room names.
func (w *World) RoomNames() []string {
	w.mu.RLock()
	defer w.mu.RUnlock()
	names := make([]string, 0, len(w.Rooms))
	for k := range w.Rooms {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// GetEntity searches all rooms for an entity by ID and returns the live internal *Entity pointer, or nil.
// Callers inspecting or mutating the returned Entity concurrently with Step() must hold w.RLock()
// (or w.Lock() for writes); for a race-free copy, use Snapshot() or ExportState().
func (w *World) GetEntity(id string) *Entity {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.getEntityLocked(id)
}

func (w *World) getEntityLocked(id string) *Entity {
	if r := w.Rooms[w.actorRooms[id]]; r != nil {
		if e := r.Entities[id]; e != nil {
			return e
		}
	}
	for _, r := range w.Rooms {
		if e, ok := r.Entities[id]; ok {
			return e
		}
	}
	return nil
}

// smoothNoise2D evaluates deterministic 2D bilinear value noise in [0, 1].
func smoothNoise2D(x, y float64, seed uint64) float64 {
	hash := func(ix, iy int) float64 {
		h := uint64(ix)*374761393 + uint64(iy)*668265263 + seed*1442695040888963407
		h = (h ^ (h >> 13)) * 1274126177
		h ^= (h >> 16)
		return float64(h&0xFFFFFF) / float64(0x1000000)
	}
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)
	// Smoothstep interpolation
	ux := fx * fx * (3 - 2*fx)
	uy := fy * fy * (3 - 2*fy)
	n00 := hash(x0, y0)
	n10 := hash(x0+1, y0)
	n01 := hash(x0, y0+1)
	n11 := hash(x0+1, y0+1)
	nx0 := n00 + (n10-n00)*ux
	nx1 := n01 + (n11-n01)*ux
	return nx0 + (nx1-nx0)*uy
}

// fbm2D evaluates 2-octave fractal value noise in [0, 1].
func fbm2D(x, y float64, seed uint64) float64 {
	return 0.65*smoothNoise2D(x, y, seed) + 0.35*smoothNoise2D(x*2.1+17.3, y*2.1-9.7, seed^0x9e3779b97f4a7c15)
}

// LoadFromDBJSON imports rooms, terrain, and static sources/minerals/controllers from a Screeps LokiJS db.json file.
func (w *World) LoadFromDBJSON(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	db := new(lokiDB)

	if err := json.Unmarshal(raw, db); err != nil {
		return fmt.Errorf("parse db.json: %w", err)
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	// First pass: terrain.
	w.importDBTerrain(db)

	// Second pass: static room objects (sources, minerals, controllers).
	w.importStaticObjects(db)

	return nil
}

// ImportFullDBJSON imports the full live game state (gameTime, users, terrain, and all live room objects)
// from a Screeps LokiJS db.json file.
func (w *World) ImportFullDBJSON(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	db := new(lokiDB)

	if err := json.Unmarshal(raw, db); err != nil {
		return fmt.Errorf("parse db.json: %w", err)
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	if w.Users == nil {
		w.Users = make(map[string]string)
	}
	if w.UserByName == nil {
		w.UserByName = make(map[string]string)
	}

	// Pass 1: env (gameTime) and users.
	w.importUsersAndTime(db)

	// Pass 2: terrain.
	w.importDBTerrain(db)

	// Pass 3: all live room objects.
	w.importLiveObjects(db)

	// Link active spawn.SpawningInfo.CreepID to any matching spawning creep in the same room.
	w.linkImportedSpawns()

	return nil
}

// RoomOwner returns the userID and username of the room's owner by inspecting
// the room's controller first, then falling back to the first owned spawn.
func (w *World) RoomOwner(roomName string) (userID, username string) {
	w.mu.RLock()
	defer w.mu.RUnlock()

	r, ok := w.Rooms[strings.ToUpper(strings.TrimSpace(roomName))]
	if !ok || r == nil {
		return "", ""
	}

	if ctrl := r.FindController(); ctrl != nil && ctrl.User != "" {
		return ctrl.User, w.Users[ctrl.User]
	}

	var spawnIDs []string
	for id, e := range r.Entities {
		if e.Type == StructureSpawn && e.User != "" {
			spawnIDs = append(spawnIDs, id)
		}
	}
	sort.Strings(spawnIDs)
	if len(spawnIDs) > 0 {
		uid := r.Entities[spawnIDs[0]].User
		return uid, w.Users[uid]
	}

	return "", ""
}

// SpawnBot claims the room's controller at RCL 1 for username and places Spawn1 on a clear walkable tile with 300 energy.
// The room starts in safe mode for SafeModeDuration ticks, as a player's first room does in Screeps.
func (w *World) SpawnBot(username, roomName string) (*Entity, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	roomName = strings.ToUpper(strings.TrimSpace(roomName))
	room, ok := w.Rooms[roomName]
	if !ok {
		return nil, fmt.Errorf("room %q not found", roomName)
	}

	// Find a clear walkable tile near the center with at least 4 walkable neighbors, before
	// changing anything, so a room with none is left as it was.
	sx, sy, found := findSpawnTile(room)
	if !found {
		return nil, fmt.Errorf("no clear spawn tile found in room %q", roomName)
	}

	userID := w.ensureUserLocked(username)

	// Claim controller at RCL 1.
	ctrl := room.FindController()
	if ctrl != nil {
		ctrl.User = userID
		ctrl.Level = 1
		ctrl.Progress = 0
		ctrl.ProgressTotal = ControllerLevels[1]
		ctrl.DowngradeTime = w.GameTime + int64(ControllerDowngrade[1])
		ctrl.SafeMode = w.GameTime + SafeModeDuration
	}

	// Ensure sources in owned room have full 3000 capacity.
	for _, e := range room.Entities {
		if e.Type == TypeSource {
			e.EnergyCapacity = SourceEnergyCapacity
			if e.Energy < SourceEnergyCapacity {
				e.Energy = SourceEnergyCapacity
			}
		}
	}

	spawnID := w.nextEntityID("spawn")
	spawn := &Entity{
		ID:      spawnID,
		Type:    StructureSpawn,
		Room:    roomName,
		X:       sx,
		Y:       sy,
		User:    userID,
		Name:    "Spawn1",
		Hits:    StructureHits[StructureSpawn],
		HitsMax: StructureHitsMax[StructureSpawn],
		Energy:  SpawnEnergyStart,
		Store: map[string]int{
			ResourceEnergy: SpawnEnergyStart,
		},
		StoreCapacityResource: map[string]int{
			ResourceEnergy: SpawnEnergyCapacity,
		},
	}
	room.Entities[spawnID] = spawn
	return spawn, nil
}

// findSpawnTile searches outward from (25, 25) for a plain tile with walkable neighbors.
func findSpawnTile(room *Room) (int, int, bool) {
	bestX, bestY := -1, -1
	bestOpen := -1
	for r := 0; r <= 20; r++ {
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				if r > 0 && abs(dx) != r && abs(dy) != r {
					continue
				}
				x, y := 25+dx, 25+dy
				if !validSpawnPosition(room, x, y) {
					continue
				}

				open := 0
				for d := Top; d <= TopLeft; d++ {
					if room.IsWalkable(x+DirDX[d], y+DirDY[d], false) {
						open++
					}
				}
				if open >= 6 {
					return x, y, true
				}
				if open > bestOpen {
					bestOpen = open
					bestX, bestY = x, y
				}
			}
		}
	}
	if bestX >= 0 {
		return bestX, bestY, true
	}
	return 0, 0, false
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// Snapshot returns a thread-safe immutable screeps.RoomSnapshot for rendering and inspection.
func (w *World) Snapshot(roomName string) screeps.RoomSnapshot {
	w.mu.RLock()
	defer w.mu.RUnlock()

	roomName = strings.ToUpper(strings.TrimSpace(roomName))
	users := make(map[string]string, len(w.Users))
	maps.Copy(users, w.Users)

	room, ok := w.Rooms[roomName]
	if !ok {
		return screeps.RoomSnapshot{
			Room:     roomName,
			GameTime: w.GameTime,
			Users:    users,
			Status:   w.Status,
		}
	}

	ids := make([]string, 0, len(room.Entities))
	for id := range room.Entities {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	objs := make([]screeps.RoomObject, 0, len(ids))
	for _, id := range ids {
		e := room.Entities[id]
		obj := entityToRoomObject(e, w.GameTime)
		if pc := w.PowerCreeps[e.ID]; pc != nil && e.Type == TypePowerCreep {
			snapshotPowerCreep(pc, obj.Raw, w.GameTime)
		}
		if e.Type == StructurePowerSpawn {
			obj.Raw["processed"] = float64(e.Made[ResourcePower])
			obj.Raw["ownerPower"] = float64(w.UserPower[e.User])
		}
		objs = append(objs, obj)
	}

	visuals := make([]screeps.VisualOp, len(room.Visuals))
	copy(visuals, room.Visuals)

	return screeps.RoomSnapshot{
		Room:     room.Name,
		Terrain:  room.TerrainString(),
		GameTime: w.GameTime,
		Objects:  objs,
		Visuals:  visuals,
		Users:    users,
		Status:   w.Status,
	}
}

func entityToRoomObject(e *Entity, now int64) screeps.RoomObject {
	raw := make(map[string]any, 16)
	raw["_id"] = e.ID
	raw["type"] = e.Type
	raw["room"] = e.Room
	raw["x"] = float64(e.X)
	raw["y"] = float64(e.Y)
	if e.User != "" {
		raw["user"] = e.User
	}
	if e.Name != "" {
		raw["name"] = e.Name
	}
	if e.HasHits() {
		raw["hits"] = float64(e.Hits)
		raw["hitsMax"] = float64(e.HitsMax)
	}

	obj := screeps.RoomObject{
		ID:      e.ID,
		Type:    e.Type,
		Room:    e.Room,
		X:       e.X,
		Y:       e.Y,
		User:    e.User,
		Name:    e.Name,
		Hits:    e.Hits,
		HitsMax: e.HitsMax,
		Level:   e.Level,
		Energy:  e.Energy,
		Raw:     raw,
	}

	// Store
	if len(e.Store) > 0 {
		storeMap := make(map[string]any, len(e.Store))
		for k, v := range e.Store {
			storeMap[k] = float64(v)
		}
		obj.Store = storeMap
		raw["store"] = storeMap
	}
	if len(e.StoreCapacityResource) > 0 {
		capMap := make(map[string]any, len(e.StoreCapacityResource))
		for k, v := range e.StoreCapacityResource {
			capMap[k] = float64(v)
		}
		raw["storeCapacityResource"] = capMap
	}
	if e.StoreCapacity > 0 {
		raw["storeCapacity"] = float64(e.StoreCapacity)
	}

	// ActionLog, else the last actions logged and their tick
	if len(e.ActionLog) > 0 {
		raw["actionLog"] = actionLogRaw(e.ActionLog)
	} else if len(e.recentActions) > 0 {
		raw["recentActions"] = map[string]any{
			"tick": float64(e.recentTick), "x": float64(e.recentX), "y": float64(e.recentY),
			"log": actionLogRaw(e.recentActions),
		}
	}

	// NextDecayTime
	if e.NextDecayTime > 0 {
		raw["nextDecayTime"] = float64(e.NextDecayTime)
	}
	if e.CooldownTime > 0 {
		raw["cooldownTime"] = float64(e.CooldownTime)
	}

	snapshotEntityFields(e, raw, &obj, now)

	return obj
}

// Non-structure entity type constants.
const (
	TypeCreep            = "creep"
	TypeSource           = "source"
	TypeMineral          = "mineral"
	TypeConstructionSite = "constructionSite"
	TypeResource         = "resource"
	TypeTombstone        = "tombstone"
)

type dbObject struct {
	ID                    string         `json:"_id"`
	MemorySourceID        string         `json:"memory_sourceId"`
	InvaderHarvested      int            `json:"invaderHarvested"`
	NextSpawnTime         int64          `json:"nextSpawnTime"`
	Room                  string         `json:"room"`
	Type                  string         `json:"type"`
	X                     int            `json:"x"`
	Y                     int            `json:"y"`
	User                  string         `json:"user"`
	Name                  string         `json:"name"`
	Hits                  int            `json:"hits"`
	HitsMax               int            `json:"hitsMax"`
	Store                 map[string]int `json:"store"`
	StoreCapacity         int            `json:"storeCapacity"`
	StoreCapacityResource map[string]int `json:"storeCapacityResource"`
	Energy                int            `json:"energy"`
	EnergyCapacity        int            `json:"energyCapacity"`
	NextRegenerationTime  int64          `json:"nextRegenerationTime"`
	MineralType           string         `json:"mineralType"`
	MineralAmount         int            `json:"mineralAmount"`
	Density               int            `json:"density"`
	Level                 int            `json:"level"`
	Progress              int            `json:"progress"`
	ProgressTotal         int            `json:"progressTotal"`
	DowngradeTime         int64          `json:"downgradeTime"`
	SafeMode              int64          `json:"safeMode"`
	SafeModeAvailable     int            `json:"safeModeAvailable"`
	SafeModeCooldown      int64          `json:"safeModeCooldown"`
	IsPowerEnabled        bool           `json:"isPowerEnabled"`
	StructureType         string         `json:"structureType"`
	Body                  []struct {
		Type  string `json:"type"`
		Hits  int    `json:"hits"`
		Boost string `json:"boost"`
	} `json:"body"`
	Spawning      json.RawMessage `json:"spawning"`
	Fatigue       int             `json:"fatigue"`
	AgeTime       int64           `json:"ageTime"`
	ResourceType  string          `json:"resourceType"`
	Amount        int             `json:"amount"`
	CreepID       string          `json:"creepId"`
	CreepName     string          `json:"creepName"`
	DeathTime     int64           `json:"deathTime"`
	DecayTime     int64           `json:"decayTime"`
	NextDecayTime int64           `json:"nextDecayTime"`
	Cooldown      int             `json:"cooldown"`
	CooldownTime  int64           `json:"cooldownTime"`

	Effects        []Effect  `json:"effects"`
	DestroyTime    int64     `json:"destroyTime"`
	Structure      *RuinInfo `json:"structure"`
	DeployTime     int64     `json:"deployTime"`
	StrongholdID   string    `json:"strongholdId"`
	TemplateName   string    `json:"templateName"`
	DepositType    string    `json:"depositType"`
	Harvested      int       `json:"harvested"`
	NextExpandTime int64     `json:"nextExpandTime"`
	Behavior       string    `json:"strongholdBehavior"`
	IsPublic       bool      `json:"isPublic"`
}

type lokiDB struct {
	Collections []struct {
		Name string            `json:"name"`
		Data []json.RawMessage `json:"data"`
	} `json:"collections"`
}

func (w *World) ensureDBRoom(roomName string) *Room {
	roomName = strings.ToUpper(strings.TrimSpace(roomName))
	if roomName == "" {
		return nil
	}
	if r, ok := w.Rooms[roomName]; ok {
		return r
	}
	r := &Room{
		Name:     roomName,
		Entities: make(map[string]*Entity),
	}
	w.Rooms[roomName] = r
	return r
}

func copyIntMap(src map[string]int) map[string]int {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]int, len(src))
	maps.Copy(dst, src)
	return dst
}

func validSpawnPosition(room *Room, x, y int) bool {
	return x >= 3 && x <= RoomSize-4 && y >= 3 && y <= RoomSize-4 && room.TerrainAt(x, y) == TerrainMaskPlain && room.IsWalkable(x, y, false)
}

func snapshotCreep(e *Entity, raw map[string]any) {
	if len(e.Body) > 0 {
		body := make([]any, len(e.Body))
		for i, bp := range e.Body {
			m := map[string]any{
				"type": bp.Type,
				"hits": float64(bp.Hits),
			}
			if bp.Boost != "" {
				m["boost"] = bp.Boost
			}
			body[i] = m
		}
		raw["body"] = body
	}
	raw["fatigue"] = float64(e.Fatigue)
	if e.AgeTime > 0 {
		raw["ageTime"] = float64(e.AgeTime)
	}
	if e.Spawning {
		raw["spawning"] = true
	}
	if e.SayText != "" {
		raw["say"] = e.SayText
	}
}

// snapshotPowerCreep puts a power creep's record in raw: its class, level, and each power's
// level, cooldown left at now, full cooldown and effect at its level, by the power's name.
func snapshotPowerCreep(pc *PowerCreep, raw map[string]any, now int64) {
	raw["className"] = pc.ClassName
	raw["level"] = float64(pc.Level)
	powers := make(map[string]any, len(pc.Powers))
	for id, p := range pc.Powers {
		info, ok := PowerInfoTable[id]
		if !ok {
			continue
		}
		m := map[string]any{
			"level": float64(p.Level), "cooldown": float64(max(p.CooldownTime-now, 0)),
			"cooldownMax": float64(info.Cooldown),
		}
		if p.Level >= 1 && p.Level <= len(info.Effect) {
			m["effect"] = info.Effect[p.Level-1]
		}
		powers[info.Name] = m
	}
	raw["powers"] = powers
}

func snapshotSpawn(e *Entity, raw map[string]any, obj *screeps.RoomObject) {
	obj.Energy = e.UsedCapacity(ResourceEnergy)
	raw["energy"] = float64(obj.Energy)
	raw["energyCapacity"] = float64(e.Capacity(ResourceEnergy))
	if e.SpawningInfo != nil {
		sp := map[string]any{
			"name":      e.SpawningInfo.Name,
			"needTime":  float64(e.SpawningInfo.NeedTime),
			"spawnTime": float64(e.SpawningInfo.SpawnTime),
		}
		obj.Spawning = sp
		raw["spawning"] = sp
	}
}

func snapshotExtension(e *Entity, raw map[string]any, obj *screeps.RoomObject) {
	obj.Energy = e.UsedCapacity(ResourceEnergy)
	raw["energy"] = float64(obj.Energy)
	raw["energyCapacity"] = float64(e.Capacity(ResourceEnergy))
	if e.Cooldown > 0 {
		raw["cooldown"] = float64(e.Cooldown)
	}
}

func snapshotSource(e *Entity, raw map[string]any, obj *screeps.RoomObject) {
	obj.Energy = e.Energy
	raw["energy"] = float64(e.Energy)
	raw["energyCapacity"] = float64(e.EnergyCapacity)
	if e.NextRegenerationTime > 0 {
		raw["nextRegenerationTime"] = float64(e.NextRegenerationTime)
	}
}

func snapshotMineral(e *Entity, raw map[string]any) {
	raw["mineralType"] = e.MineralType
	raw["mineralAmount"] = float64(e.MineralAmount)
	raw["density"] = float64(e.Density)
	if e.NextRegenerationTime > 0 {
		raw["nextRegenerationTime"] = float64(e.NextRegenerationTime)
	}
}

func snapshotController(e *Entity, raw map[string]any) {
	raw["level"] = float64(e.Level)
	raw["progress"] = float64(e.Progress)
	raw["progressTotal"] = float64(e.ProgressTotal)
	if e.DowngradeTime > 0 {
		raw["downgradeTime"] = float64(e.DowngradeTime)
	}
	if e.SafeMode > 0 {
		raw["safeMode"] = float64(e.SafeMode)
	}
	raw["safeModeAvailable"] = float64(e.SafeModeAvailable)
	if e.SafeModeCooldown > 0 {
		raw["safeModeCooldown"] = float64(e.SafeModeCooldown)
	}
	if e.IsPowerEnabled {
		raw["isPowerEnabled"] = true
	}
	if e.ReservationUser != "" && e.ReservationEndTime > 0 {
		raw["reservationUser"] = e.ReservationUser
		raw["reservationEndTime"] = float64(e.ReservationEndTime)
	}
	if e.UpgradeBlocked > 0 {
		raw["upgradeBlocked"] = float64(e.UpgradeBlocked)
	}
}

func snapshotConstructionSite(e *Entity, raw map[string]any) {
	raw["structureType"] = e.StructureType
	raw["progress"] = float64(e.Progress)
	raw["progressTotal"] = float64(e.ProgressTotal)
}

func snapshotResource(e *Entity, raw map[string]any, obj *screeps.RoomObject) {
	raw["resourceType"] = e.ResourceType
	raw["amount"] = float64(e.Amount)
	obj.Energy = e.Amount
}

func snapshotTombstone(e *Entity, raw map[string]any) {
	raw["creepId"] = e.CreepID
	raw["creepName"] = e.CreepName
	raw["deathTime"] = float64(e.DeathTime)
	raw["decayTime"] = float64(e.DecayTime)
	raw["nextDecayTime"] = float64(e.DecayTime)
}

func snapshotRuin(e *Entity, raw map[string]any) {
	raw["destroyTime"] = float64(e.DestroyTime)
	raw["decayTime"] = float64(e.DecayTime)
	if r := e.Ruin; r != nil {
		st := map[string]any{"id": r.ID, "type": r.Type, "hits": float64(0), "hitsMax": float64(r.HitsMax)}
		if r.User != "" {
			st["user"] = r.User
		}
		raw["structure"] = st
	}
}

func snapshotCore(e *Entity, raw map[string]any) {
	raw["level"] = float64(e.Level)
	if c := e.Core; c != nil {
		if c.DeployTime > 0 {
			raw["deployTime"] = float64(c.DeployTime)
		}
		if c.NextExpandTime > 0 {
			raw["nextExpandTime"] = float64(c.NextExpandTime)
		}
		if c.TemplateName != "" {
			raw["templateName"] = c.TemplateName
		}
		if c.DepositType != "" {
			raw["depositType"] = c.DepositType
		}
		if c.Behavior != "" {
			raw["strongholdBehavior"] = c.Behavior
		}
	}
}

func snapshotEffects(e *Entity, raw map[string]any) {
	if len(e.Effects) == 0 {
		return
	}
	list := make([]any, 0, len(e.Effects))
	for _, f := range e.Effects {
		list = append(list, map[string]any{"effect": float64(f.Effect), "endTime": float64(f.EndTime), "duration": float64(f.Duration)})
	}
	raw["effects"] = list
}

func snapshotEntityFields(e *Entity, raw map[string]any, obj *screeps.RoomObject, now int64) {
	snapshotEffects(e, raw)
	if e.StrongholdID != "" {
		raw["strongholdId"] = e.StrongholdID
	}
	switch e.Type {
	case TypeCreep:
		snapshotCreep(e, raw)
	case StructureSpawn:
		snapshotSpawn(e, raw, obj)
	case StructureExtension, StructureTower, StructureLink:
		snapshotExtension(e, raw, obj)
	case StructureExtractor:
		snapshotExtractor(e, raw)
	case StructureRampart:
		raw["isPublic"] = e.IsPublic
	case TypeSource:
		snapshotSource(e, raw, obj)
	case TypeMineral:
		snapshotMineral(e, raw)
	case StructureController:
		snapshotController(e, raw)
	case TypeConstructionSite:
		snapshotConstructionSite(e, raw)
	case TypeResource:
		snapshotResource(e, raw, obj)
	case TypeTombstone:
		snapshotTombstone(e, raw)
	case TypeRuin:
		snapshotRuin(e, raw)
	case StructureInvaderCore:
		snapshotCore(e, raw)
	}
	snapshotIndustryFields(e, raw, now)
}

// snapshotIndustryFields puts a deposit's, power bank's, factory's, power creep's or observer's
// fields in raw, with the cooldown left at now for the viewer's press and arc.
func snapshotIndustryFields(e *Entity, raw map[string]any, now int64) {
	switch e.Type {
	case TypePowerCreep:
		if e.AgeTime > 0 {
			raw["ageTime"] = float64(e.AgeTime)
		}
	case StructureObserver:
		if e.ObserveRoom != "" {
			raw["observeRoom"] = e.ObserveRoom
		}
		if e.LastObserved != "" {
			raw["lastObserved"] = e.LastObserved
			raw["lastObservedAgo"] = float64(max(now-e.LastObservedTime, 0))
		}
	case TypeDeposit:
		raw["cooldown"] = float64(max(e.CooldownTime-now, 0))
		raw["depositType"] = e.DepositType
		raw["harvested"] = float64(e.Harvested)
		raw["lastCooldown"] = float64(DepositCooldown(e.Harvested))
		raw["decayTime"] = float64(e.DecayTime)
	case StructurePowerBank:
		raw["decayTime"] = float64(e.DecayTime)
		raw["ticksToDecay"] = float64(max(e.DecayTime-now, 0))
	case StructureFactory:
		raw["cooldown"] = float64(max(e.CooldownTime-now, 0))
		raw["level"] = float64(e.Level)
		if e.LabProduct != "" {
			raw["product"] = e.LabProduct
			raw["made"] = float64(e.Made[e.LabProduct])
			raw["productCooldown"] = float64(Commodities[e.LabProduct].Cooldown)
		}
	}
}

func snapshotExtractor(e *Entity, raw map[string]any) {
	if e.Cooldown > 0 {
		raw["cooldown"] = float64(e.Cooldown)
	}
}

func importRoomController(doc *dbObject, r *Room, id string) {
	progTotal := doc.ProgressTotal
	if progTotal == 0 && doc.Level > 0 {
		progTotal = ControllerLevels[doc.Level]
	}
	smAvail := doc.SafeModeAvailable
	if doc.User != "" && doc.Level > 0 && smAvail == 0 && doc.SafeMode == 0 {
		smAvail = 1
	}
	r.Entities[id] = &Entity{
		ID:                id,
		Type:              StructureController,
		Room:              r.Name,
		X:                 doc.X,
		Y:                 doc.Y,
		User:              doc.User,
		Level:             doc.Level,
		Progress:          doc.Progress,
		ProgressTotal:     progTotal,
		DowngradeTime:     doc.DowngradeTime,
		SafeMode:          doc.SafeMode,
		SafeModeAvailable: smAvail,
		SafeModeCooldown:  doc.SafeModeCooldown,
		IsPowerEnabled:    doc.IsPowerEnabled,
	}
}

func importRoomSource(doc *dbObject, r *Room, id string) {
	capVal := doc.EnergyCapacity
	if capVal <= 0 {
		capVal = SourceEnergyCapacity
	}
	r.Entities[id] = &Entity{
		ID:                   id,
		Type:                 TypeSource,
		Room:                 r.Name,
		X:                    doc.X,
		Y:                    doc.Y,
		Energy:               doc.Energy,
		EnergyCapacity:       capVal,
		NextRegenerationTime: doc.NextRegenerationTime,
		InvaderHarvested:     doc.InvaderHarvested,
	}
}

func importRoomMineral(doc *dbObject, r *Room, id string) {
	mt := doc.MineralType
	if mt == "" {
		mt = ResourceHydrogen
	}
	r.Entities[id] = &Entity{
		ID:            id,
		Type:          TypeMineral,
		Room:          r.Name,
		X:             doc.X,
		Y:             doc.Y,
		MineralType:   mt,
		MineralAmount: doc.MineralAmount,
		Density:       densityOrDefault(doc.Density),

		NextRegenerationTime: doc.NextRegenerationTime,
	}
}

func importRoomSpawn(doc *dbObject, r *Room, id string) {
	hits := doc.Hits
	hitsMax := doc.HitsMax
	if hitsMax <= 0 {
		hitsMax = StructureHitsMax[StructureSpawn]
		if hits <= 0 {
			hits = StructureHits[StructureSpawn]
		}
	}
	store := copyIntMap(doc.Store)
	if store == nil {
		store = map[string]int{ResourceEnergy: doc.Energy}
	}
	capRes := copyIntMap(doc.StoreCapacityResource)
	if capRes == nil {
		capVal := doc.EnergyCapacity
		if capVal <= 0 {
			capVal = SpawnEnergyCapacity
		}
		capRes = map[string]int{ResourceEnergy: capVal}
	}
	e := &Entity{
		ID:                    id,
		Type:                  StructureSpawn,
		Room:                  r.Name,
		X:                     doc.X,
		Y:                     doc.Y,
		User:                  doc.User,
		Name:                  doc.Name,
		Hits:                  hits,
		HitsMax:               hitsMax,
		Store:                 store,
		StoreCapacityResource: capRes,
	}
	e.syncEnergyField()
	if len(doc.Spawning) > 0 && string(doc.Spawning) != "null" {
		var sp struct {
			Name       string `json:"name"`
			NeedTime   int    `json:"needTime"`
			SpawnTime  int64  `json:"spawnTime"`
			Directions []int  `json:"directions"`
		}
		if err := json.Unmarshal(doc.Spawning, &sp); err == nil && sp.Name != "" {
			e.SpawningInfo = &SpawningInfo{
				Name:       sp.Name,
				NeedTime:   sp.NeedTime,
				SpawnTime:  sp.SpawnTime,
				Directions: sp.Directions,
			}
		}
	}
	r.Entities[id] = e
}

// defaultStoreCapacity is the capacity a db.json structure that records none
// has: per energy for energy structures, a single limit for bulk stores.
func defaultStoreCapacity(doc *dbObject) (storeCap int, capRes map[string]int) {
	switch doc.Type {
	case StructureExtension:
		capVal := doc.EnergyCapacity
		if capVal <= 0 {
			capVal = 50
		}
		capRes = map[string]int{ResourceEnergy: capVal}
	case StructureTower:
		capRes = map[string]int{ResourceEnergy: TowerCapacity}
	case StructureLink:
		capRes = map[string]int{ResourceEnergy: LinkCapacity}
	case StructureContainer:
		storeCap = ContainerCapacity
	case StructureStorage:
		storeCap = StorageCapacity
	case StructureTerminal:
		storeCap = TerminalCapacity
	case StructureFactory:
		storeCap = FactoryCapacity
	case StructurePowerSpawn:
		capRes = map[string]int{ResourceEnergy: PowerSpawnEnergyCapacity, ResourcePower: PowerSpawnPowerCapacity}
	case StructureLab:
		storeCap, capRes = LabEnergyCapacity+LabMineralCapacity, map[string]int{ResourceEnergy: LabEnergyCapacity}
	}
	return storeCap, capRes
}

// finishImportedStructure sets what an imported structure takes from its own type.
func finishImportedStructure(e *Entity, doc *dbObject) {
	e.syncEnergyField()
	switch e.Type {
	case StructureLab:
		e.syncLabStore()
	case StructureFactory:
		e.Level = doc.Level // set by PWR_OPERATE_FACTORY; 0 until then
	}
}

func importRoomStructure(doc *dbObject, r *Room, id string) {
	hits := doc.Hits
	hitsMax := doc.HitsMax
	if hitsMax <= 0 {
		hitsMax = StructureHitsMax[doc.Type]
		if hits <= 0 {
			hits = StructureHits[doc.Type]
		}
	}
	store := copyIntMap(doc.Store)
	if store == nil && doc.Energy > 0 {
		store = map[string]int{ResourceEnergy: doc.Energy}
	}
	// A lab saved before stores (server 3.x) keeps its mineral as mineralType and mineralAmount.
	if doc.Store == nil && doc.Type == StructureLab && doc.MineralType != "" && doc.MineralAmount > 0 {
		if store == nil {
			store = map[string]int{}
		}
		store[doc.MineralType] = doc.MineralAmount
	}
	capRes := copyIntMap(doc.StoreCapacityResource)
	storeCap := doc.StoreCapacity
	if capRes == nil && storeCap <= 0 {
		storeCap, capRes = defaultStoreCapacity(doc)
	}
	nextDecay := doc.NextDecayTime
	if nextDecay == 0 && doc.DecayTime > 0 {
		nextDecay = doc.DecayTime
	}
	e := &Entity{
		ID:                    id,
		Type:                  doc.Type,
		Room:                  r.Name,
		X:                     doc.X,
		Y:                     doc.Y,
		User:                  doc.User,
		Hits:                  hits,
		HitsMax:               hitsMax,
		Store:                 store,
		StoreCapacity:         storeCap,
		StoreCapacityResource: capRes,
		NextDecayTime:         nextDecay,
		Cooldown:              doc.Cooldown,
		CooldownTime:          doc.CooldownTime,
	}
	finishImportedStructure(e, doc)
	r.Entities[id] = e
}

func importRoomConstructionSite(doc *dbObject, r *Room, id string) {
	progTotal := doc.ProgressTotal
	if progTotal <= 0 {
		progTotal = ConstructionCost[doc.StructureType]
	}
	r.Entities[id] = &Entity{
		ID:            id,
		Type:          TypeConstructionSite,
		Room:          r.Name,
		X:             doc.X,
		Y:             doc.Y,
		User:          doc.User,
		StructureType: doc.StructureType,
		Progress:      doc.Progress,
		ProgressTotal: progTotal,
	}
}

func importRoomCreep(doc *dbObject, r *Room, id string) {
	body := make([]BodyPart, len(doc.Body))
	carryParts := 0
	for i, bp := range doc.Body {
		body[i] = BodyPart{
			Type:  bp.Type,
			Hits:  bp.Hits,
			Boost: bp.Boost,
		}
		if bp.Type == PartCarry {
			carryParts++
		}
	}
	store := copyIntMap(doc.Store)
	if store == nil {
		store = make(map[string]int)
	}
	storeCap := doc.StoreCapacity
	if storeCap <= 0 && carryParts > 0 {
		storeCap = carryParts * CarryCapacity
	}
	var spawning bool
	if len(doc.Spawning) > 0 && string(doc.Spawning) != "null" {
		_ = json.Unmarshal(doc.Spawning, &spawning)
	}
	hitsMax := doc.HitsMax
	if hitsMax <= 0 && len(body) > 0 {
		hitsMax = len(body) * 100
	}
	r.Entities[id] = &Entity{
		ID:            id,
		Type:          TypeCreep,
		Room:          r.Name,
		X:             doc.X,
		Y:             doc.Y,
		User:          doc.User,
		Name:          doc.Name,
		Hits:          doc.Hits,
		HitsMax:       hitsMax,
		Body:          body,
		Store:         store,
		StoreCapacity: storeCap,
		Spawning:      spawning,
		Fatigue:       doc.Fatigue,
		AgeTime:       doc.AgeTime,
	}
	if doc.MemorySourceID != "" {
		r.Entities[id].NPC = &NPCMemory{SourceID: doc.MemorySourceID}
	}
}

func importRoomEnergy(doc *dbObject, r *Room, id string) {
	resType := doc.ResourceType
	if resType == "" {
		resType = ResourceEnergy
	}
	amt := doc.Amount
	if amt <= 0 {
		amt = doc.Energy
	}
	r.Entities[id] = &Entity{
		ID:            id,
		Type:          TypeResource,
		Room:          r.Name,
		X:             doc.X,
		Y:             doc.Y,
		ResourceType:  resType,
		Amount:        amt,
		NextDecayTime: doc.NextDecayTime,
	}
}

func importRoomTombstone(doc *dbObject, r *Room, id string) {
	decayTime := doc.DecayTime
	if decayTime == 0 {
		decayTime = doc.NextDecayTime
	}
	nextDecay := doc.NextDecayTime
	if nextDecay == 0 {
		nextDecay = decayTime
	}
	r.Entities[id] = &Entity{
		ID:            id,
		Type:          TypeTombstone,
		Room:          r.Name,
		X:             doc.X,
		Y:             doc.Y,
		User:          doc.User,
		CreepID:       doc.CreepID,
		CreepName:     doc.CreepName,
		DeathTime:     doc.DeathTime,
		DecayTime:     decayTime,
		NextDecayTime: nextDecay,
		Store:         copyIntMap(doc.Store),
	}
}

// importRoomNatural installs what the world puts in a room rather than a player: sources,
// minerals, deposits, power banks and keeper lairs.
func importRoomNatural(doc *dbObject, r *Room, id string) {
	switch doc.Type {
	case TypeSource:
		importRoomSource(doc, r, id)
	case TypeMineral:
		importRoomMineral(doc, r, id)
	case TypeDeposit:
		r.Entities[id] = &Entity{ID: id, Type: TypeDeposit, Room: r.Name, X: doc.X, Y: doc.Y, DepositType: doc.DepositType, Harvested: doc.Harvested, CooldownTime: doc.CooldownTime, DecayTime: doc.DecayTime}
	case StructurePowerBank:
		r.Entities[id] = &Entity{
			ID: id, Type: StructurePowerBank, Room: r.Name, X: doc.X, Y: doc.Y, Hits: doc.Hits, HitsMax: PowerBankHits,
			DecayTime: doc.DecayTime, Store: copyIntMap(doc.Store),
		}
	case StructureKeeperLair:
		r.Entities[id] = &Entity{ID: id, Type: StructureKeeperLair, Room: r.Name, X: doc.X, Y: doc.Y, NextSpawnTime: doc.NextSpawnTime}
	}
}

func (doc *dbObject) install(r *Room, id string) {
	switch doc.Type {
	case StructureController:
		importRoomController(doc, r, id)
	case TypeSource, TypeMineral, TypeDeposit, StructurePowerBank, StructureKeeperLair:
		importRoomNatural(doc, r, id)
	case StructureSpawn:
		importRoomSpawn(doc, r, id)
	case StructureExtension, StructureTower, StructureStorage, StructureContainer, StructureLink, StructureRoad, StructureRampart, StructureWall, StructureExtractor, StructureTerminal, StructureLab, StructureFactory, StructurePowerSpawn, StructureObserver:
		importRoomStructure(doc, r, id)
	case TypeConstructionSite:
		importRoomConstructionSite(doc, r, id)
	case TypeCreep:
		importRoomCreep(doc, r, id)
	case "energy", TypeResource:
		importRoomEnergy(doc, r, id)
	case TypeTombstone:
		importRoomTombstone(doc, r, id)
	case TypeRuin, StructureInvaderCore:
		importRoomStronghold(doc, r, id)
	}
	// Effects other than power effects (which have no effect id) come along with any object.
	if e := r.Entities[id]; e != nil {
		e.StrongholdID, e.IsPublic = doc.StrongholdID, doc.IsPublic
		for _, f := range doc.Effects {
			if f.Effect != 0 {
				e.Effects = append(e.Effects, f)
			}
		}
	}
}

// importRoomStronghold imports a ruin or an invader core.
func importRoomStronghold(doc *dbObject, r *Room, id string) {
	e := &Entity{ID: id, Type: doc.Type, Room: r.Name, X: doc.X, Y: doc.Y, User: doc.User, Store: copyIntMap(doc.Store)}
	if doc.Type == TypeRuin {
		e.Ruin, e.DestroyTime, e.DecayTime = cloneRuinInfo(doc.Structure), doc.DestroyTime, doc.DecayTime
	} else {
		e.Hits, e.HitsMax, e.Level = doc.Hits, doc.HitsMax, doc.Level
		e.Core = &CoreInfo{
			TemplateName: doc.TemplateName, DepositType: doc.DepositType, Behavior: doc.Behavior,
			DeployTime: doc.DeployTime, NextExpandTime: doc.NextExpandTime,
		}
	}
	r.Entities[id] = e
}

func (w *World) importLiveObjects(db *lokiDB) {
	for _, col := range db.Collections {
		if col.Name != "rooms.objects" {
			continue
		}
		for _, item := range col.Data {
			var doc dbObject

			if err := json.Unmarshal(item, &doc); err != nil {
				continue
			}
			r := w.ensureDBRoom(doc.Room)
			if r == nil || !InBounds(doc.X, doc.Y) {
				continue
			}
			id := doc.ID
			if id == "" {
				id = w.nextEntityID(doc.Type)
			}

			doc.install(r, id)
		}
	}
}

func (w *World) linkImportedSpawns() {
	for _, r := range w.Rooms {
		for _, e := range r.Entities {
			if e.Type == StructureSpawn && e.SpawningInfo != nil && e.SpawningInfo.CreepID == "" {
				for _, c := range r.Entities {
					if c.Type == TypeCreep && c.Spawning && c.User == e.User && c.Name == e.SpawningInfo.Name {
						e.SpawningInfo.CreepID = c.ID
						break
					}
				}
			}
		}
	}
}

func (w *World) importUsersAndTime(db *lokiDB) {
	for _, col := range db.Collections {
		switch col.Name {
		case "env":
			for _, item := range col.Data {
				var doc struct {
					Data struct {
						GameTime int64 `json:"gameTime"`
					} `json:"data"`
				}
				if err := json.Unmarshal(item, &doc); err == nil && doc.Data.GameTime > 0 {
					w.GameTime = doc.Data.GameTime
				}
			}
		case "users":
			for _, item := range col.Data {
				var doc struct {
					ID       string `json:"_id"`
					Username string `json:"username"`
					Power    int    `json:"power"`
				}
				if err := json.Unmarshal(item, &doc); err == nil && doc.ID != "" && doc.Username != "" {
					w.Users[doc.ID] = doc.Username
					w.UserByName[doc.Username] = doc.ID
					if doc.Power > 0 {
						if w.UserPower == nil {
							w.UserPower = make(map[string]int)
						}
						w.UserPower[doc.ID] = doc.Power
					}
				}
			}
		}
	}
}

func (w *World) importDBTerrain(db *lokiDB) {
	for _, col := range db.Collections {
		if col.Name != "rooms.terrain" {
			continue
		}
		for _, item := range col.Data {
			var doc struct {
				Room    string `json:"room"`
				Terrain string `json:"terrain"`
			}
			if err := json.Unmarshal(item, &doc); err != nil || len(doc.Terrain) < RoomSize*RoomSize {
				continue
			}
			r := w.ensureDBRoom(doc.Room)
			if r == nil {
				continue
			}
			for i := range RoomSize * RoomSize {
				switch doc.Terrain[i] {
				case '1', '3':
					r.Terrain[i] = TerrainMaskWall
				case '2':
					r.Terrain[i] = TerrainMaskSwamp
				default:
					r.Terrain[i] = TerrainMaskPlain
				}
			}
		}
	}
}

func (w *World) importStaticObjects(db *lokiDB) {
	for _, col := range db.Collections {
		if col.Name != "rooms.objects" {
			continue
		}
		for _, item := range col.Data {
			var doc struct {
				ID             string `json:"_id"`
				Room           string `json:"room"`
				Type           string `json:"type"`
				X              int    `json:"x"`
				Y              int    `json:"y"`
				Energy         int    `json:"energy"`
				EnergyCapacity int    `json:"energyCapacity"`
				MineralType    string `json:"mineralType"`
				MineralAmount  int    `json:"mineralAmount"`
				Density        int    `json:"density"`
			}
			if err := json.Unmarshal(item, &doc); err != nil {
				continue
			}
			r := w.ensureDBRoom(doc.Room)
			if r == nil || !InBounds(doc.X, doc.Y) {
				continue
			}
			id := doc.ID
			if id == "" {
				id = w.nextEntityID(doc.Type)
			}
			switch doc.Type {
			case TypeSource:
				capVal := doc.EnergyCapacity
				if capVal <= 0 {
					capVal = SourceEnergyCapacity
				}
				energy := doc.Energy
				if energy <= 0 {
					energy = capVal
				}
				r.Entities[id] = &Entity{
					ID:             id,
					Type:           TypeSource,
					Room:           r.Name,
					X:              doc.X,
					Y:              doc.Y,
					Energy:         energy,
					EnergyCapacity: capVal,
				}
			case TypeMineral:
				amt := doc.MineralAmount
				if amt <= 0 {
					amt = MineralDensity[densityOrDefault(doc.Density)]
				}
				mt := doc.MineralType
				if mt == "" {
					mt = ResourceHydrogen
				}
				r.Entities[id] = &Entity{
					ID:            id,
					Type:          TypeMineral,
					Room:          r.Name,
					X:             doc.X,
					Y:             doc.Y,
					MineralType:   mt,
					MineralAmount: amt,
					Density:       densityOrDefault(doc.Density),
				}
			case StructureController:
				r.Entities[id] = &Entity{
					ID:   id,
					Type: StructureController,
					Room: r.Name,
					X:    doc.X,
					Y:    doc.Y,
				}
			}
		}
	}
}

// actionLogRaw is an action log as a room object's actionLog: each action's target tile, and for
// an action on two tiles both, as x1, y1 and x2, y2.
func actionLogRaw(log map[string]ActionTarget) map[string]any {
	al := make(map[string]any, len(log))
	for k, tgt := range log {
		m := map[string]any{
			"x": float64(tgt.X),
			"y": float64(tgt.Y),
		}
		if tgt.Pair {
			m["x1"], m["y1"], m["x2"], m["y2"] = float64(tgt.X), float64(tgt.Y), float64(tgt.X2), float64(tgt.Y2)
		}
		al[k] = m
	}
	return al
}
