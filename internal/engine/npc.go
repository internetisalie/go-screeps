package engine

import (
	"maps"
	"slices"
	"sort"
)

// NPC users. The reference engine runs invaders and source keepers inside the processor
// (processor.js collects them per room and calls creeps/invaders/pretick.js and
// creeps/keepers/pretick.js before any intent is applied), as users '2' and '3'. Here an
// NPCController stands in for each pretick: it sees one room through an NPCView and queues
// intents for its own creeps, which then run like any player's.
const (
	InvaderUserID   = "2"
	InvaderUsername = "Invader"
	KeeperUserID    = "3"
	KeeperUsername  = "Source Keeper"
)

// IsNPC reports whether user is one of the engine-run NPC users.
func IsNPC(user string) bool { return user == InvaderUserID || user == KeeperUserID }

// NPCUsername is the name the reference gives an NPC user, or "" for any other.
func NPCUsername(user string) string {
	switch user {
	case InvaderUserID:
		return InvaderUsername
	case KeeperUserID:
		return KeeperUsername
	}
	return ""
}

// NPCController decides the intents of one NPC user's creeps. Tick runs once a tick for
// each room that holds the user's creeps, rooms in name order, at the start of Step and
// before any intent is applied, against the room as the bots saw it.
type NPCController interface {
	User() string
	Tick(v *NPCView)
}

// NPCMemory is what an NPC creep remembers between ticks: the reference keeps these as
// memory_* fields on the creep object.
type NPCMemory struct {
	SourceID string         `json:"sourceId,omitempty"` // memory_sourceId (keepers)
	Move     *NPCMoveMemory `json:"move,omitempty"`     // memory_move (fake-runtime moveTo)
	// Data is anything else a scripted controller keeps, as strings.
	Data map[string]string `json:"data,omitempty"`
}

// NPCMoveMemory is a cached path for NPCView.MoveTo. Dest and Path are tile indexes, y*50+x.
type NPCMoveMemory struct {
	Dest     int   `json:"dest"`
	Path     []int `json:"path,omitempty"`
	Time     int64 `json:"time,omitempty"`
	LastMove int64 `json:"lastMove,omitempty"`
}

func cloneNPCMemory(m *NPCMemory) *NPCMemory {
	if m == nil {
		return nil
	}
	c := *m
	c.Data = maps.Clone(m.Data)
	if m.Move != nil {
		mv := *m.Move
		mv.Path = slices.Clone(m.Move.Path)
		c.Move = &mv
	}
	return &c
}

// SetNPCController installs c to drive its user's creeps, naming the user as the reference
// does. A nil controller for user removes it.
func (w *World) SetNPCController(user string, c NPCController) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if c == nil {
		delete(w.npcs, user)
		return
	}
	if w.npcs == nil {
		w.npcs = map[string]NPCController{}
	}
	w.npcs[user] = c
	if name := NPCUsername(user); name != "" {
		w.Users[user] = name
		if w.UserByName == nil {
			w.UserByName = map[string]string{}
		}
		w.UserByName[name] = user
	}
}

// runNPCsLocked runs every NPC controller over the rooms holding its creeps and queues their
// intents for this tick. w.mu is held for writing; roomNames is sorted.
func (w *World) runNPCsLocked(roomNames []string) {
	if len(w.npcs) == 0 {
		return
	}
	users := make([]string, 0, len(w.npcs))
	for u := range w.npcs {
		users = append(users, u)
	}
	sort.Strings(users)
	for _, name := range roomNames {
		room := w.Rooms[name]
		for _, user := range users {
			if !roomHasActiveCreep(room, user) {
				continue
			}
			w.npcs[user].Tick(&NPCView{w: w, room: room, user: user})
		}
	}
}

func roomHasActiveCreep(room *Room, user string) bool {
	for _, e := range room.Entities {
		if e.Type == TypeCreep && e.User == user && !e.Spawning && e.StrongholdID == "" {
			return true
		}
	}
	return false
}

// NPCView is one room as an NPC controller sees it during its Tick, the reference pretick's
// scope: the room's objects, read-only (copies, whose Body and Store must not be changed), the
// fake-runtime helpers (processor/common/fake-runtime.js), and intents for the controller's
// own creeps. It is valid only during Tick.
type NPCView struct {
	w       *World
	room    *Room
	user    string
	objects []Entity
}

// Room is the room's name.
func (v *NPCView) Room() string { return v.room.Name }

// GameTime is the tick being processed.
func (v *NPCView) GameTime() int64 { return v.w.GameTime }

// User is the controller's user.
func (v *NPCView) User() string { return v.user }

// Terrain is the terrain mask at (x, y).
func (v *NPCView) Terrain(x, y int) uint8 { return v.room.TerrainAt(x, y) }

// Objects is every object in the room, by ID.
func (v *NPCView) Objects() []Entity {
	if v.objects == nil {
		ids := make([]string, 0, len(v.room.Entities))
		for id := range v.room.Entities {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		v.objects = make([]Entity, 0, len(ids))
		for _, id := range ids {
			v.objects = append(v.objects, *v.room.Entities[id])
		}
	}
	return v.objects
}

// Object is the room object with this ID.
func (v *NPCView) Object(id string) (Entity, bool) {
	e := v.room.Entities[id]
	if e == nil {
		return Entity{}, false
	}
	return *e, true
}

// Creeps is the controller's own creeps in the room that have finished spawning, by ID. A
// stronghold's creeps are left out: the stronghold drives them (processor.js runs the
// invaders' pretick only for creeps without a strongholdId).
func (v *NPCView) Creeps() []Entity {
	var out []Entity
	for _, e := range v.Objects() {
		if e.Type == TypeCreep && e.User == v.user && !e.Spawning && e.StrongholdID == "" {
			out = append(out, e)
		}
	}
	return out
}

// Memory is the NPC creep's memory, made on first use. It belongs to the controller, which
// may change it; changes persist with the creep.
func (v *NPCView) Memory(creepID string) *NPCMemory {
	e := v.own(creepID)
	if e == nil {
		return nil
	}
	if e.NPC == nil {
		e.NPC = &NPCMemory{}
	}
	return e.NPC
}

func (v *NPCView) own(id string) *Entity {
	if e := v.room.Entities[id]; e != nil && e.Type == TypeCreep && e.User == v.user {
		return e
	}
	return nil
}

// Do queues a creep action for one of the controller's creeps this tick, with the checks a
// player's intent gets.
func (v *NPCView) Do(action CreepAction) int {
	return v.w.queueActorLocked(v.user, action.key().actorID, true, action.validate, func(p *pendingRequests) {
		p.creeps = append(p.creeps, action)
	})
}

// Move queues a move one step in direction (TOP..TOP_LEFT).
func (v *NPCView) Move(creepID string, direction int) int {
	r := MoveRequest{ActorID: creepID, Direction: direction}
	return v.w.queueActorLocked(v.user, creepID, true, r.validate, func(p *pendingRequests) { p.moves = append(p.moves, r) })
}

// HasActiveBodyparts is fake-runtime hasActiveBodyparts: a part of this type with hits left.
func HasActiveBodyparts(e Entity, part string) bool {
	for _, p := range e.Body {
		if p.Hits > 0 && p.Type == part {
			return true
		}
	}
	return false
}

// NPCPathOpts are the fake-runtime findPath options the NPCs use.
type NPCPathOpts struct {
	IgnoreRoads                  bool
	IgnoreCreeps                 bool
	IgnoreDestructibleStructures bool
	Flee                         bool
	MaxOps                       int
	// CostCallback may change the room's cost matrix, as the reference's costCallback: 0 is
	// the terrain's cost and 255 blocks.
	CostCallback func(cm *CostMatrix)
}

// npcObstacles are OBSTACLE_OBJECT_TYPES with the portal, as fake-runtime defaultCostMatrix
// has them, for the types this engine has; destructible says which ignoreDestructibleStructures
// lets through.
var npcObstacles = map[string]struct{ destructible bool }{
	TypeCreep: {}, TypeSource: {}, TypeMineral: {}, StructureController: {}, StructureInvaderCore: {},
	StructureSpawn: {true}, StructureWall: {true}, StructureExtension: {true}, StructureLink: {true},
	StructureStorage: {true}, StructureTower: {true}, StructureTerminal: {true}, StructureLab: {true}, StructureFactory: {true},
	TypeDeposit: {}, StructurePowerBank: {true}, StructurePowerSpawn: {true}, StructureObserver: {true}, TypePowerCreep: {},
}

// npcCostMatrix is fake-runtime defaultCostMatrix for a creep of user: obstacles, another
// user's rampart and the user's own obstacle construction sites block, and roads cost 1.
func npcCostMatrix(room *Room, user string, opts NPCPathOpts) *CostMatrix {
	cm := NewCostMatrix()
	for _, e := range room.Entities {
		if InBounds(e.X, e.Y) && npcBlocks(e, user, opts) {
			cm.Set(e.X, e.Y, 255)
		}
	}
	if !opts.IgnoreRoads {
		for _, e := range room.Entities {
			if e.Type == StructureRoad && InBounds(e.X, e.Y) && cm.Get(e.X, e.Y) < 255 {
				cm.Set(e.X, e.Y, 1)
			}
		}
	}
	return cm
}

// npcBlocks is whether e is impassable in npcCostMatrix.
func npcBlocks(e *Entity, user string, opts NPCPathOpts) bool {
	if ob, ok := npcObstacles[e.Type]; ok {
		return (!opts.IgnoreDestructibleStructures || !ob.destructible) && (!opts.IgnoreCreeps || !e.IsCreepLike())
	}
	switch {
	case opts.IgnoreDestructibleStructures:
		return false
	case e.Type == StructureRampart:
		return !e.IsPublic && e.User != user
	case e.Type == TypeConstructionSite && e.User == user:
		_, ob := npcObstacles[e.StructureType]
		return ob && e.StructureType != TypeCreep
	}
	return false
}

// FindPath is fake-runtime findPath: a search within this room from (x, y) for a creep of
// the controller's user over npcCostMatrix. Plains cost 2 and swamps 10, or 1 and 5 with
// IgnoreRoads.
func (v *NPCView) FindPath(x, y int, goals []Goal, opts NPCPathOpts) PathResult {
	plain, swamp := uint8(2), uint8(10)
	if opts.IgnoreRoads {
		plain, swamp = 1, 5
	}
	cm := npcCostMatrix(v.room, v.user, opts)
	if opts.CostCallback != nil {
		opts.CostCallback(cm)
	}
	// Every tile gets its cost in the matrix, so nothing of SearchPath's own overlay remains.
	for i := range RoomSize * RoomSize {
		if cm.Bits[i] != 0 {
			continue
		}
		switch v.room.Terrain[i] {
		case TerrainMaskWall:
			cm.Bits[i] = 255
		case TerrainMaskSwamp:
			cm.Bits[i] = swamp
		default:
			cm.Bits[i] = plain
		}
	}
	return SearchPath(v.room, x, y, goals, PathOpts{
		PlainCost: plain, SwampCost: swamp, IgnoreRoads: opts.IgnoreRoads, Flee: opts.Flee,
		MaxOps: opts.MaxOps, CostMatrix: cm,
	})
}

// Flee is fake-runtime flee: the first step of a path out of range of every hostile, or 0.
func (v *NPCView) Flee(creep Entity, hostiles []Entity, rng int) int {
	goals := make([]Goal, len(hostiles))
	for i, h := range hostiles {
		goals[i] = Goal{X: h.X, Y: h.Y, Range: rng}
	}
	res := v.FindPath(creep.X, creep.Y, goals, NPCPathOpts{Flee: true})
	if len(res.Path) == 0 {
		return 0
	}
	return DirectionTo(creep.X, creep.Y, res.Path[0].X, res.Path[0].Y)
}

// FindClosestByPath is fake-runtime findClosestByPath: an object on the tile itself, else the
// last of objects next to where a path toward all of them (range 1) ends.
func (v *NPCView) FindClosestByPath(x, y int, objects []Entity, opts NPCPathOpts) (Entity, bool) {
	if len(objects) == 0 {
		return Entity{}, false
	}
	for _, o := range objects {
		if o.X == x && o.Y == y {
			return o, true
		}
	}
	goals := make([]Goal, len(objects))
	for i, o := range objects {
		goals[i] = Goal{X: o.X, Y: o.Y, Range: 1}
	}
	res := v.FindPath(x, y, goals, opts)
	lx, ly := x, y
	if n := len(res.Path); n > 0 {
		lx, ly = res.Path[n-1].X, res.Path[n-1].Y
	}
	var found Entity
	ok := false
	for _, o := range objects {
		if ChebyshevDist(lx, ly, o.X, o.Y) <= 1 {
			found, ok = o, true
		}
	}
	return found, ok
}

// NPCMoveOpts are fake-runtime moveTo's options. ReusePath 0 means the default, 5; a
// negative value finds a new path every tick.
type NPCMoveOpts struct {
	NPCPathOpts
	ReusePath int
	Range     int
}

// MoveTo is fake-runtime moveTo: the direction of the creep's next step toward (x, y), or 0
// when it is within range or off its path. The path is kept in the creep's memory and found
// again when the destination changes or it is more than ReusePath ticks old. It queues no
// intent; pass the direction to Move.
func (v *NPCView) MoveTo(creepID string, x, y int, opts NPCMoveOpts) int {
	e := v.own(creepID)
	if e == nil || ChebyshevDist(e.X, e.Y, x, y) <= opts.Range {
		return 0
	}
	reuse := int64(opts.ReusePath)
	if reuse == 0 {
		reuse = 5
	}
	mem := v.Memory(creepID)
	dest := y*RoomSize + x
	now := v.w.GameTime
	if mv := mem.Move; mv == nil || mv.Time == 0 || mv.Dest != dest || now > mv.Time+reuse {
		res := v.FindPath(e.X, e.Y, []Goal{{X: x, Y: y, Range: opts.Range}}, opts.NPCPathOpts)
		path := make([]int, len(res.Path))
		for i, s := range res.Path {
			path[i] = s.Y*RoomSize + s.X
		}
		lastMove := int64(0)
		if mv != nil {
			lastMove = mv.LastMove
		}
		mem.Move = &NPCMoveMemory{Dest: dest, Path: path, Time: now, LastMove: lastMove}
	}
	dir := nextDirectionByPath(e, mem.Move.Path)
	if dir != 0 {
		mem.Move.LastMove = now
	}
	return dir
}

// nextDirectionByPath is fake-runtime nextDirectionByPath: the step after the creep's tile on
// path, or onto the path's first tile from beside it.
func nextDirectionByPath(e *Entity, path []int) int {
	if len(path) == 0 {
		return 0
	}
	i := slices.Index(path, e.Y*RoomSize+e.X)
	var next int
	switch {
	case i == len(path)-1:
		return 0
	case i < 0:
		if ChebyshevDist(e.X, e.Y, path[0]%RoomSize, path[0]/RoomSize) > 1 {
			return 0
		}
		next = path[0]
	default:
		next = path[i+1]
	}
	return DirectionTo(e.X, e.Y, next%RoomSize, next/RoomSize)
}
