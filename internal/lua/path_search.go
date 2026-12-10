package lua

import (
	"strconv"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// roomTiles is the number of tiles in a room.
const roomTiles = engine.RoomSize * engine.RoomSize

// keepSearchTicks is how long a creep's last path search is kept: a creep's lifetime, so a
// creep that has not searched since it spawned still shows its last one.
const keepSearchTicks = 1500

// PathSearch is the last search moveTo made for a creep: where from and to, what it found, and
// the per-tile costs it searched the creep's room with.
type PathSearch struct {
	Tick int64
	// Room and X, Y are where the creep stood.
	Room string
	X, Y int
	// DestRoom, DestX, DestY and Range are the goal.
	DestRoom            string
	DestX, DestY, Range int
	// Steps is the length of the path found in Room; Ops the tiles the search opened; Cost
	// what the whole path costs.
	Steps, Ops, Cost int
	// Incomplete is a search that ran out of ops or found no path to the goal.
	Incomplete bool
	// ThroughCreeps is a search that found no way round creeps and went through them.
	ThroughCreeps             bool
	IgnoreCreeps, IgnoreRoads bool
	// PlainCost and SwampCost are what the search paid for plain and swamp tiles.
	PlainCost, SwampCost uint8
	// Callback is where the costCallback the search ran is defined, as "file:line", or "".
	Callback string
	// Terrain is what the terrain of Room alone costs, at the search's plain and swamp costs;
	// Costs what the search paid per tile: terrain, then roads, obstacles and creeps, then the
	// callback's matrix. Base is Costs before the callback, when there is one.
	Terrain, Costs [roomTiles]uint8
	Base           *[roomTiles]uint8
}

// beginSearch starts recording a moveTo search for creep id from (x, y) in room toward dest.
// Caller holds the world read lock or needs no world state.
func (vm *BotVM) beginSearch(id, room string, x, y int, dest routeDest, rng int) *PathSearch {
	if vm.searches == nil {
		vm.searches = make(map[string]*PathSearch)
	}
	s := vm.searches[id]
	if s == nil {
		s = &PathSearch{}
		vm.searches[id] = s
	}
	*s = PathSearch{
		Tick: vm.world.GameTime, Room: room, X: x, Y: y,
		DestRoom: dest.room, DestX: dest.x, DestY: dest.y, Range: rng,
	}
	return s
}

// keepCosts records the costs a search used in the search's room, with the terrain's under
// them. Caller holds the world read lock.
func (s *PathSearch) keepCosts(room *engine.Room, opts engine.PathOpts, costs *[roomTiles]uint8) {
	terrainOpts := opts
	terrainOpts.CostMatrix = nil
	s.Terrain = engine.TerrainCosts(room, terrainOpts)
	s.Costs = *costs
	s.IgnoreCreeps, s.IgnoreRoads = opts.IgnoreCreeps, opts.IgnoreRoads
	s.PlainCost, s.SwampCost = engine.StepCosts(opts)
}

// callbackSource is where a Lua function is defined, as "file:line", or "" for a Go one.
func callbackSource(fn rt.Value) string {
	c, ok := fn.TryClosure()
	if !ok || c.Code == nil {
		return ""
	}
	return c.Source() + ":" + strconv.Itoa(int(c.LineDefined))
}

func (vm *BotVM) expireSearches(now int64) {
	for id, s := range vm.searches {
		if s.Tick+keepSearchTicks < now || s.Tick > now {
			delete(vm.searches, id)
		}
	}
}

// CreepSearch returns the last path search a bot's moveTo made for its creep id, and false
// when it has made none the bot still keeps.
func (r *LocalRunner) CreepSearch(username, id string) (PathSearch, bool) {
	if r.lockStep() != nil {
		return PathSearch{}, false
	}
	defer r.stepMu.Unlock()
	vm := r.botLocked(username)
	if vm == nil {
		return PathSearch{}, false
	}
	s := vm.searches[id]
	if s == nil {
		return PathSearch{}, false
	}
	out := *s
	if s.Base != nil {
		base := *s.Base
		out.Base = &base
	}
	return out, true
}
