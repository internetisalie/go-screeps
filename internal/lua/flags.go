package lua

import (
	"strconv"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// Flags (game/flags.js, rooms.js createFlag): Game.flags, Room.createFlag,
// RoomPosition.createFlag, Flag.remove/setPosition/setColor, FIND_FLAGS and LOOK_FLAGS.
// Changes take effect at the end of the tick; a flag created this tick is in Game.flags at
// once, as in the reference, but not yet in find or look results.

// flagState is the bot's flags for one tick: the world's, plus those created this turn.
type flagState struct {
	tables  map[string]*rt.Table
	list    []engine.Flag // the world's flags at the start of the turn, by name
	created map[string]bool
}

// beginFlags rebuilds Game.flags from the world at the start of a turn.
func (vm *BotVM) beginFlags(world *engine.World) *rt.Table {
	vm.flags = flagState{tables: map[string]*rt.Table{}, list: world.UserFlags(vm.UserID), created: map[string]bool{}}
	tbl := rt.NewTable()
	for _, f := range vm.flags.list {
		ft := vm.flagTable(f)
		vm.flags.tables[f.Name] = ft
		tblSet(tbl, f.Name, rt.TableValue(ft))
	}
	vm.flagsTbl = tbl
	return tbl
}

func (vm *BotVM) flagTable(f engine.Flag) *rt.Table {
	t := rt.NewTableWithCapacity(0, 6)
	tblSet(t, "name", rt.StringValue(f.Name))
	tblSet(t, "color", rt.IntValue(int64(f.Color)))
	tblSet(t, "secondaryColor", rt.IntValue(int64(f.SecondaryColor)))
	tblSet(t, "pos", rt.TableValue(vm.newRoomPosition(f.X, f.Y, f.Room)))
	if vm.visibleRooms[f.Room] {
		if r := vm.wrapRoomByName(f.Room); r != nil {
			tblSet(t, "room", rt.TableValue(r))
		}
	}
	t.SetMetatable(vm.flagMT)
	return t
}

// initFlagMT builds the Flag metatable: its methods, and memory, made on first use as
// Memory.flags[name] (flags.js memory getter).
func (vm *BotVM) initFlagMT() {
	methods := rt.NewTable()
	for name, spec := range vm.flagMethods() {
		tblSet(methods, name, rt.FunctionValue(vm.newGoFunc("Flag."+name, spec.fn, spec.nArgs, false)))
	}
	vm.flagMT = rt.NewTable()
	tblSet(vm.flagMT, "__index", rt.FunctionValue(vm.newGoFunc("Flag.__index", func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		self, err := checkTable(c, 0)
		if err != nil {
			return nil, err
		}
		key, _ := argAt(c, 1).TryString()
		if key == "memory" {
			name, _ := tblGet(self, "name").TryString()
			mem := vm.ensureMemorySubtable("flags")
			fm, ok := tblGet(mem, name).TryTable()
			if !ok {
				fm = rt.NewTable()
				tblSet(mem, name, rt.TableValue(fm))
			}
			return c.PushingNext1(t.Runtime, rt.TableValue(fm)), nil
		}
		return c.PushingNext1(t.Runtime, tblGet(methods, key)), nil
	}, 2, false)))
}

// flagMethods are Flag's methods, by name.
func (vm *BotVM) flagMethods() map[string]methodSpec {
	return map[string]methodSpec{
		"remove":      {vm.flagRemove, 1},
		"setPosition": {vm.flagSetPosition, 3},
		"setColor":    {vm.flagSetColor, 3},
	}
}

type flagFields struct {
	name                  string
	color, secondaryColor int
	room                  string
	x, y                  int
}

func readFlag(self *rt.Table) (flagFields, bool) {
	var f flagFields
	var ok bool
	f.name, ok = tblGet(self, "name").TryString()
	c, _ := asInt(tblGet(self, "color"))
	s, _ := asInt(tblGet(self, "secondaryColor"))
	f.color, f.secondaryColor = c, s
	x, y, room, okPos := extractPos(rt.TableValue(self))
	f.x, f.y, f.room = x, y, room
	return f, ok && okPos
}

// flagRemove is Flag.remove.
func (vm *BotVM) flagRemove(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	f, ok := readFlag(self)
	if ok && vm.world != nil {
		vm.charge(chargeIntent)
		vm.world.QueueFlag(vm.UserID, engine.FlagRequest{Remove: true, Name: f.name, Room: f.room})
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.OK))), nil
}

// flagSetPosition is Flag.setPosition(x, y | pos): remove, then create at the new place.
func (vm *BotVM) flagSetPosition(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	f, ok := readFlag(self)
	x, y, room, _, okPos := posArgs(c, f.room)
	if !ok || !okPos {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}
	vm.moveFlag(f, room, x, y, f.color, f.secondaryColor)
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.OK))), nil
}

// flagSetColor is Flag.setColor(color, secondaryColor = color).
func (vm *BotVM) flagSetColor(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	f, ok := readFlag(self)
	color, _ := asInt(argAt(c, 1))
	secondary, okS := asInt(argAt(c, 2))
	if !okS || secondary == 0 {
		secondary = color
	}
	if !ok || !engine.ValidColor(color) || !engine.ValidColor(secondary) {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidArgs))), nil
	}
	vm.moveFlag(f, f.room, f.x, f.y, color, secondary)
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.OK))), nil
}

func (vm *BotVM) moveFlag(f flagFields, room string, x, y, color, secondary int) {
	if vm.world == nil {
		return
	}
	vm.charge(chargeIntent)
	vm.world.QueueFlag(vm.UserID, engine.FlagRequest{Remove: true, Name: f.name, Room: f.room})
	vm.world.QueueFlag(vm.UserID, engine.FlagRequest{Name: f.name, Room: room, X: x, Y: y, Color: color, SecondaryColor: secondary})
}

// roomCreateFlag is Room.createFlag(x, y | pos, name, color, secondaryColor): the flag's name
// (generated as FlagN when none is given), or ERR_INVALID_ARGS, ERR_FULL or ERR_NAME_EXISTS.
func (vm *BotVM) roomCreateFlag(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	roomName, ok := vm.roomNameOf(self)
	x, y, _, next, okPos := posArgs(c, roomName)
	if !ok || !okPos {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidArgs))), nil
	}
	name, _ := argAt(c, next).TryString()
	color, _ := asInt(argAt(c, next+1))
	secondary, _ := asInt(argAt(c, next+2))
	return vm.pushCreateFlag(t, c, roomName, x, y, name, color, secondary)
}

// posCreateFlag is RoomPosition.createFlag(name, color, secondaryColor).
func (vm *BotVM) posCreateFlag(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	x, y, r, ok := selfPos(c)
	if !ok || !vm.visibleRooms[r] {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidArgs))), nil
	}
	name, _ := argAt(c, 1).TryString()
	color, _ := asInt(argAt(c, 2))
	secondary, _ := asInt(argAt(c, 3))
	return vm.pushCreateFlag(t, c, r, x, y, name, color, secondary)
}

func (vm *BotVM) pushCreateFlag(t *rt.Thread, c *rt.GoCont, room string, x, y int, name string, color, secondary int) (rt.Cont, error) {
	fail := func(code int) (rt.Cont, error) { return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil }
	if !engine.InBounds(x, y) || vm.world == nil {
		return fail(engine.ErrInvalidArgs)
	}
	if len(vm.flags.tables) >= engine.FlagsLimit {
		return fail(engine.ErrFull)
	}
	if color == 0 {
		color = engine.ColorWhite
	}
	if secondary == 0 {
		secondary = color
	}
	if !engine.ValidColor(color) || !engine.ValidColor(secondary) {
		return fail(engine.ErrInvalidArgs)
	}
	taken := func(n string) bool { return vm.flags.tables[n] != nil || vm.flags.created[n] }
	if name == "" {
		for i := 1; ; i++ {
			if name = "Flag" + strconv.Itoa(i); !taken(name) {
				break
			}
		}
	}
	if taken(name) {
		return fail(engine.ErrNameExists)
	}
	if len(name) > engine.MaxFlagNameLength {
		return fail(engine.ErrInvalidArgs)
	}
	vm.flags.created[name] = true
	f := engine.Flag{Name: name, Color: color, SecondaryColor: secondary, Room: room, X: x, Y: y}
	ft := vm.flagTable(f)
	vm.flags.tables[name] = ft
	if vm.flagsTbl != nil {
		tblSet(vm.flagsTbl, name, rt.TableValue(ft))
	}
	vm.charge(chargeIntent)
	vm.world.QueueFlag(vm.UserID, engine.FlagRequest{Name: name, Room: room, X: x, Y: y, Color: color, SecondaryColor: secondary})
	return c.PushingNext1(t.Runtime, rt.StringValue(name)), nil
}

// findFlags is FIND_FLAGS: the bot's flags in the room at the start of the turn, by name.
func (vm *BotVM) findFlags(t *rt.Thread, roomName string, optsVal rt.Value) (*rt.Table, error) {
	list := rt.NewTable()
	for _, f := range vm.flags.list {
		if f.Room == roomName {
			appendList(list, rt.TableValue(vm.flags.tables[f.Name]))
		}
	}
	return vm.objectsFor(t, roomName, rt.TableValue(list), optsVal)
}

// flagsAt is the names of the bot's flags on a tile, by name.
func (vm *BotVM) flagsAt(roomName string, x, y int) []string {
	var names []string
	for _, f := range vm.flags.list {
		if f.Room == roomName && f.X == x && f.Y == y {
			names = append(names, f.Name)
		}
	}
	return names
}
