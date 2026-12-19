package lua

import (
	"errors"
	"fmt"
	"strings"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// world is sim.world{room=, seed=}: the generated sector W10N10 to W0N0, which must
// hold room, from seed (42 by
// default), with its terrain, sources, minerals, keeper rooms and highways, as a new local
// world makes it. It must come before any other room.
func (h *scenarioHost) generate(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	spec, err := c.TableArg(0)
	if err != nil {
		return nil, err
	}
	room, _ := tblGet(spec, "room").TryString()
	if room == "" {
		return nil, errors.New("want {room=, seed=}")
	}
	seed := int64(42)
	if s, ok := fieldInt(spec, "seed"); ok {
		seed = int64(s)
	}
	b := engine.OriginBounds(1, 1)
	if wx, wy, ok := engine.ParseRoomCoords(room); !ok || !b.Contains(wx, wy) {
		return nil, fmt.Errorf("room %q is outside the world (%s)", room, b)
	}
	if len(h.world.RoomNames()) > 0 {
		return nil, errors.New("sim.world comes before any other room")
	}
	h.world.HighwayRooms = true
	h.world.GenerateBounds(seed, b)
	return c.Next(), nil
}

// develop is sim.develop{rcl=, gcl=, energy=, mineral=, hub=}: every attached bot's first room
// developed by the bots' own planners to rcl (7 by default), as the Industry preset develops
// its colonies (Develop), its storage then holding energy (200,000) and the room's own
// mineral (20,000). From RCL 4 each colony also gets its hub creep beside the storage, unless
// hub is false. The bots keep the Memory they made.
func (h *scenarioHost) develop(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	d, hub, err := developSpec(argAt(c, 0))
	if err != nil {
		return nil, err
	}
	colonies := h.colonies()
	if len(colonies) == 0 {
		return nil, errors.New("sim.develop needs a bot: sim.bot first")
	}
	if err := Develop(h.runner, colonies, d); err != nil {
		return nil, err
	}
	if hub && d.RCL >= 4 {
		for _, col := range colonies {
			if err := h.placeHub(col); err != nil {
				return nil, err
			}
		}
	}
	return c.Next(), nil
}

// developSpec reads sim.develop's table: the development, and whether to place hubs.
func developSpec(arg rt.Value) (Development, bool, error) {
	d := Development{RCL: 7, GCL: 5, StorageEnergy: 200000, StorageMineral: 20000, MaxTicks: 1000, Settle: 60}
	hub := true
	if spec, ok := arg.TryTable(); ok {
		for key, to := range map[string]*int{"rcl": &d.RCL, "gcl": &d.GCL, "energy": &d.StorageEnergy, "mineral": &d.StorageMineral} {
			if v, ok := fieldInt(spec, key); ok {
				*to = v
			}
		}
		if v := tblGet(spec, "hub"); !v.IsNil() {
			hub = rt.Truth(v)
		}
	}
	if d.RCL < 1 || d.RCL > 8 {
		return d, false, fmt.Errorf("rcl %d is not 1 to 8", d.RCL)
	}
	return d, hub, nil
}

// colonies are the attached bots' first rooms, one per bot.
func (h *scenarioHost) colonies() []Colony {
	var out []Colony
	seen := map[string]bool{}
	for _, b := range h.attached {
		if !seen[b.User] {
			seen[b.User] = true
			out = append(out, Colony{Name: b.User, Room: b.Room})
		}
	}
	return out
}

// hubBody is a full hub's body, as bots/shared/hub.lua builds it at RCL 4 and up: 16 CARRY and a
// MOVE for every two.
var hubBody = func() []string {
	var out []string
	for range 8 {
		out = append(out, engine.PartCarry, engine.PartCarry, engine.PartMove)
	}
	return out
}()

// placeHub gives a developed colony the hub creep that loads its storage, terminal, labs and
// factory, on a free tile beside its storage, so a scene's industry starts without waiting for
// the colony to spawn one: the planner spawns its hub last, a thousand ticks in.
func (h *scenarioHost) placeHub(col Colony) error {
	x, y, ok := h.freeTileBesideStorage(col.Room)
	if !ok {
		return nil // no storage, or none free beside it: the colony spawns its own hub
	}
	name := "hub_" + strings.ToLower(strings.ReplaceAll(col.Name, " ", "_"))
	if _, err := h.world.PlaceCreep(col.Name, col.Room, name, x, y, hubBody); err != nil {
		return err
	}
	vm := h.botVM(col.Name)
	if vm == nil {
		return fmt.Errorf("%s has no bot", col.Name)
	}
	mem := rt.NewTable()
	mem.Set(rt.StringValue("role"), rt.StringValue("hub"))
	mem.Set(rt.StringValue("room"), rt.StringValue(col.Room))
	return setCreepMemory(vm, name, mem)
}

// freeTileBesideStorage is a tile next to room's storage with no wall, creep or structure a
// creep cannot stand on.
func (h *scenarioHost) freeTileBesideStorage(room string) (int, int, bool) {
	h.world.RLock()
	defer h.world.RUnlock()
	r := h.world.Rooms[room]
	if r == nil {
		return 0, 0, false
	}
	var storage *engine.Entity
	taken := map[[2]int]bool{}
	for _, e := range r.Entities {
		switch e.Type {
		case engine.StructureStorage:
			storage = e
		case engine.StructureRoad, engine.StructureContainer, engine.StructureRampart:
		default:
			taken[[2]int{e.X, e.Y}] = true
		}
	}
	if storage == nil {
		return 0, 0, false
	}
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			x, y := storage.X+dx, storage.Y+dy
			if x > 0 && y > 0 && x < engine.RoomSize-1 && y < engine.RoomSize-1 && !taken[[2]int{x, y}] &&
				r.Terrain[y*engine.RoomSize+x]&engine.TerrainMaskWall == 0 {
				return x, y, true
			}
		}
	}
	return 0, 0, false
}

// stock is sim.stock(room, {res = amount, ...}): each resource added to the room owner's storage,
// or its terminal when it has no storage (World.SandboxStock).
func (h *scenarioHost) stock(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	room, err := c.StringArg(0)
	if err != nil {
		return nil, err
	}
	store, err := c.TableArg(1)
	if err != nil {
		return nil, err
	}
	for k, v, ok := store.Next(rt.NilValue); ok && !k.IsNil(); k, v, ok = store.Next(k) {
		res, _ := k.TryString()
		amount, ok := rt.ToFloat(v)
		if res == "" || !ok {
			return nil, errors.New("want {resource = amount, ...}")
		}
		if _, err := h.world.SandboxStock(strings.ToUpper(room), res, int(amount)); err != nil {
			return nil, err
		}
	}
	return c.Next(), nil
}

// raid is sim.raid{room=, x=, y=, kinds={...}, boosted=}: invaders of kinds ("smallMelee",
// "smallRanged", "smallHealer", "bigMelee", ...) sent in on room's open edge nearest (x, y), as
// the tile menu's Send test raid sends them (World.SandboxRaid); returns how many entered.
func (h *scenarioHost) raid(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	spec, err := c.TableArg(0)
	if err != nil {
		return nil, err
	}
	room, _ := tblGet(spec, "room").TryString()
	x, okx := fieldInt(spec, "x")
	y, oky := fieldInt(spec, "y")
	var kinds []string
	if list, ok := tblGet(spec, "kinds").TryTable(); ok {
		for i := 1; ; i++ {
			k, ok := tblGetInt(list, i).TryString()
			if !ok {
				break
			}
			kinds = append(kinds, k)
		}
	}
	if room == "" || !okx || !oky || len(kinds) == 0 {
		return nil, errors.New("want {room=, x=, y=, kinds={...}}")
	}
	boosted := rt.Truth(tblGet(spec, "boosted"))
	n, err := h.world.SandboxRaid(strings.ToUpper(room), x, y, kinds, boosted)
	if err != nil {
		return nil, err
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(n))), nil
}

// openTileNear is the plain or swamp tile of room nearest (x, y), searching outward ring by
// ring, or false when the room is all wall.
func (h *scenarioHost) openTileNear(room string, x, y int) (int, int, bool) {
	h.world.RLock()
	defer h.world.RUnlock()
	r := h.world.Rooms[strings.ToUpper(room)]
	if r == nil {
		return 0, 0, false
	}
	for d := 0; d < engine.RoomSize; d++ {
		for ty := y - d; ty <= y+d; ty++ {
			for tx := x - d; tx <= x+d; tx++ {
				edge := ty == y-d || ty == y+d || tx == x-d || tx == x+d
				if edge && tx > 0 && ty > 0 && tx < engine.RoomSize-1 && ty < engine.RoomSize-1 &&
					r.Terrain[ty*engine.RoomSize+tx]&engine.TerrainMaskWall == 0 {
					return tx, ty, true
				}
			}
		}
	}
	return 0, 0, false
}

// mineral is sim.mineral{room=, amount=}: room's mineral set to hold amount, 0 for mined out.
func (h *scenarioHost) mineral(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	spec, err := c.TableArg(0)
	if err != nil {
		return nil, err
	}
	room, _ := tblGet(spec, "room").TryString()
	amount, ok := fieldInt(spec, "amount")
	if room == "" || !ok || amount < 0 {
		return nil, errors.New("want {room=, amount=}")
	}
	h.world.Lock()
	defer h.world.Unlock()
	r := h.world.Rooms[strings.ToUpper(room)]
	if r == nil {
		return nil, fmt.Errorf("no room %s", room)
	}
	for _, e := range r.Entities {
		if e.Type == engine.TypeMineral {
			e.MineralAmount = amount
			return c.Next(), nil
		}
	}
	return nil, fmt.Errorf("%s has no mineral", room)
}
