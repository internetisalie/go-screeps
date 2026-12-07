package lua

import (
	"errors"
	"fmt"

	"go-screeps/internal/engine"

	rt "github.com/internetisalie/golua/runtime"
)

// The npc table an NPCScript's tick function gets: the room through engine.NPCView.

func (s *NPCScript) newAPI() *rt.Table {
	api := rt.NewTable()
	tblSet(api, "user", rt.StringValue(s.user))
	set := func(name string, f rt.GoFunctionFunc, nArgs int) {
		tblSet(api, name, rt.FunctionValue(s.fn(name, f, nArgs, false)))
	}
	set("objects", s.luaObjects, 0)
	set("creeps", s.luaCreeps, 0)
	set("object", s.luaObject, 1)
	set("terrain", s.luaTerrain, 2)
	set("getMemory", s.luaGetMemory, 2)
	set("setMemory", s.luaSetMemory, 3)
	set("movePath", s.luaMovePath, 1)
	set("hasActiveBodyparts", s.luaHasActiveBodyparts, 2)
	set("findPath", s.luaFindPath, 4)
	set("findClosestByPath", s.luaFindClosestByPath, 4)
	set("flee", s.luaFlee, 3)
	set("moveTo", s.luaMoveTo, 4)
	set("move", s.luaMove, 2)
	targeted := map[string]func(a, t string) engine.CreepAction{
		"attack": func(a, t string) engine.CreepAction { return engine.AttackRequest{ActorID: a, TargetID: t} },
		"rangedAttack": func(a, t string) engine.CreepAction {
			return engine.RangedAttackRequest{ActorID: a, TargetID: t}
		},
		"heal":       func(a, t string) engine.CreepAction { return engine.HealRequest{ActorID: a, TargetID: t} },
		"rangedHeal": func(a, t string) engine.CreepAction { return engine.RangedHealRequest{ActorID: a, TargetID: t} },
		"dismantle":  func(a, t string) engine.CreepAction { return engine.DismantleRequest{ActorID: a, TargetID: t} },
		"harvest":    func(a, t string) engine.CreepAction { return engine.HarvestRequest{ActorID: a, TargetID: t} },
	}
	for name, mk := range targeted {
		set(name, s.intent(mk, true), 2)
	}
	set("rangedMassAttack", s.intent(func(a, _ string) engine.CreepAction { return engine.RangedMassAttackRequest{ActorID: a} }, false), 1)
	set("suicide", s.intent(func(a, _ string) engine.CreepAction { return engine.SuicideRequest{ActorID: a} }, false), 1)
	return api
}

// objTable is the table for an object, one per object a call.
func (s *NPCScript) objTable(e engine.Entity) *rt.Table {
	if t := s.tables[e.ID]; t != nil {
		return t
	}
	t := rt.NewTable()
	tblSet(t, "id", rt.StringValue(e.ID))
	tblSet(t, "type", rt.StringValue(e.Type))
	tblSet(t, "x", rt.IntValue(int64(e.X)))
	tblSet(t, "y", rt.IntValue(int64(e.Y)))
	tblSet(t, "hits", rt.IntValue(int64(e.Hits)))
	tblSet(t, "hitsMax", rt.IntValue(int64(e.HitsMax)))
	tblSet(t, "my", rt.BoolValue(e.User == s.user))
	tblSet(t, "spawning", rt.BoolValue(e.Spawning))
	for k, v := range map[string]string{"user": e.User, "name": e.Name, "structureType": e.StructureType} {
		if v != "" {
			tblSet(t, k, rt.StringValue(v))
		}
	}
	if e.Type == engine.StructureController {
		tblSet(t, "level", rt.IntValue(int64(e.Level)))
	}
	if e.AgeTime > 0 {
		tblSet(t, "ticksToLive", rt.IntValue(e.AgeTime-s.v.GameTime()))
	}
	if e.Body != nil {
		body := rt.NewTable()
		for i, p := range e.Body {
			part := rt.NewTable()
			tblSet(part, "type", rt.StringValue(p.Type))
			tblSet(part, "hits", rt.IntValue(int64(p.Hits)))
			tblSetInt(body, i+1, rt.TableValue(part))
		}
		tblSet(t, "body", rt.TableValue(body))
	}
	s.tables[e.ID] = t
	return t
}

func (s *NPCScript) list(t *rt.Thread, c *rt.GoCont, objs []engine.Entity) (rt.Cont, error) {
	t.RequireCPU(uint64(len(objs)) * 200)
	out := rt.NewTable()
	for i, e := range objs {
		tblSetInt(out, i+1, rt.TableValue(s.objTable(e)))
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
}

func (s *NPCScript) luaObjects(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	return s.list(t, c, s.v.Objects())
}

func (s *NPCScript) luaCreeps(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	return s.list(t, c, s.v.Creeps())
}

// idArg is an id, or an object table's id.
func idArg(c *rt.GoCont, n int) (string, error) {
	v := argAt(c, n)
	if tbl, ok := v.TryTable(); ok {
		v = tblGet(tbl, "id")
	}
	if id, ok := v.TryString(); ok {
		return id, nil
	}
	return "", fmt.Errorf("bad argument #%d: id or object expected", n+1)
}

// entityArg is the object an argument names.
func (s *NPCScript) entityArg(c *rt.GoCont, n int) (engine.Entity, bool, error) {
	id, err := idArg(c, n)
	if err != nil {
		return engine.Entity{}, false, err
	}
	e, ok := s.v.Object(id)
	return e, ok, nil
}

func (s *NPCScript) luaObject(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	e, ok, err := s.entityArg(c, 0)
	if err != nil || !ok {
		return c.PushingNext1(t.Runtime, rt.NilValue), err
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(s.objTable(e))), nil
}

func intArgs(c *rt.GoCont, from, n int) ([]int, error) {
	out := make([]int, n)
	for i := range out {
		v, ok := asInt(argAt(c, from+i))
		if !ok {
			return nil, fmt.Errorf("bad argument #%d: number expected", from+i+1)
		}
		out[i] = v
	}
	return out, nil
}

func (s *NPCScript) luaTerrain(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	xy, err := intArgs(c, 0, 2)
	if err != nil {
		return nil, err
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(s.v.Terrain(xy[0], xy[1])))), nil
}

// luaGetMemory is npc.getMemory(creep, key): a string, or nil. "sourceId" is the keepers'
// memory_sourceId.
func (s *NPCScript) luaGetMemory(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, err := idArg(c, 0)
	if err != nil {
		return nil, err
	}
	key, err := c.StringArg(1)
	if err != nil {
		return nil, err
	}
	val := ""
	if mem := s.v.Memory(id); mem == nil {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	} else if key == "sourceId" {
		val = mem.SourceID
	} else {
		val = mem.Data[key]
	}
	if val == "" {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}
	return c.PushingNext1(t.Runtime, rt.StringValue(val)), nil
}

// luaMovePath is npc.movePath(creep): the steps left on moveTo's cached path (memory_move's
// path), as {x, y} tables, or nil when there is none.
func (s *NPCScript) luaMovePath(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, err := idArg(c, 0)
	if err != nil {
		return nil, err
	}
	mem := s.v.Memory(id)
	if mem == nil || mem.Move == nil || len(mem.Move.Path) == 0 {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}
	out := rt.NewTable()
	for i, tile := range mem.Move.Path {
		step := rt.NewTable()
		tblSet(step, "x", rt.IntValue(int64(tile%engine.RoomSize)))
		tblSet(step, "y", rt.IntValue(int64(tile/engine.RoomSize)))
		tblSetInt(out, i+1, rt.TableValue(step))
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
}

// luaSetMemory is npc.setMemory(creep, key, value): value a string, nil to forget. "move" can
// only be forgotten: it drops moveTo's cached path.
func (s *NPCScript) luaSetMemory(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, err := idArg(c, 0)
	if err != nil {
		return nil, err
	}
	key, err := c.StringArg(1)
	if err != nil {
		return nil, err
	}
	val, isStr := argAt(c, 2).TryString()
	if !isStr && !argAt(c, 2).IsNil() {
		return nil, errors.New("bad argument #3: string or nil expected")
	}
	mem := s.v.Memory(id)
	if mem == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrNotOwner))), nil
	}
	switch {
	case key == "sourceId":
		mem.SourceID = val
	case key == "move" && !isStr:
		mem.Move = nil
	case key == "move":
		return nil, errors.New("setMemory: move can only be cleared")
	case !isStr:
		delete(mem.Data, key)
	default:
		if mem.Data == nil {
			mem.Data = map[string]string{}
		}
		t.RequireSize(uintptr(len(key) + len(val)))
		mem.Data[key] = val
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(engine.OK)), nil
}

func (s *NPCScript) luaHasActiveBodyparts(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	e, ok, err := s.entityArg(c, 0)
	if err != nil {
		return nil, err
	}
	part, err := c.StringArg(1)
	if err != nil {
		return nil, err
	}
	return c.PushingNext1(t.Runtime, rt.BoolValue(ok && engine.HasActiveBodyparts(e, part))), nil
}

func (s *NPCScript) luaMove(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, err := idArg(c, 0)
	if err != nil {
		return nil, err
	}
	dir, ok := asInt(argAt(c, 1))
	if !ok {
		return nil, errors.New("bad argument #2: direction expected")
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(s.v.Move(id, dir)))), nil
}

// intent is a creep action's function: npc.attack(creep, target) and the like.
func (s *NPCScript) intent(mk func(actor, target string) engine.CreepAction, targeted bool) rt.GoFunctionFunc {
	return func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		actor, err := idArg(c, 0)
		if err != nil {
			return nil, err
		}
		target := ""
		if targeted {
			if target, err = idArg(c, 1); err != nil {
				return nil, err
			}
		}
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(s.v.Do(mk(actor, target))))), nil
	}
}
