package lua

import (
	"errors"

	"go-screeps/internal/engine"

	rt "github.com/internetisalie/golua/runtime"
)

// The fake-runtime path helpers of an NPCScript's npc table.

// pathOpts reads findPath options from a table. A costCallback(roomName, costMatrix) runs
// during the search; its error comes back through *cbErr.
func (s *NPCScript) pathOpts(t *rt.Thread, v rt.Value, cbErr *error) engine.NPCPathOpts {
	tbl, ok := v.TryTable()
	if !ok {
		return engine.NPCPathOpts{}
	}
	opts := engine.NPCPathOpts{
		IgnoreRoads:                  rt.Truth(tblGet(tbl, "ignoreRoads")),
		IgnoreCreeps:                 rt.Truth(tblGet(tbl, "ignoreCreeps")),
		IgnoreDestructibleStructures: rt.Truth(tblGet(tbl, "ignoreDestructibleStructures")),
		Flee:                         rt.Truth(tblGet(tbl, "flee")),
	}
	if n, ok := asInt(tblGet(tbl, "maxOps")); ok {
		opts.MaxOps = n
	}
	if cb := tblGet(tbl, "costCallback"); !cb.IsNil() {
		opts.CostCallback = func(cm *engine.CostMatrix) {
			_, err := rt.Call1(t, cb, rt.StringValue(s.v.Room()), rt.TableValue(s.costMatrixTable(cm)))
			if err != nil && *cbErr == nil {
				*cbErr = err
			}
		}
	}
	return opts
}

// costMatrixTable is a CostMatrix for a costCallback, with cm:get(x, y) and cm:set(x, y, cost).
func (s *NPCScript) costMatrixTable(cm *engine.CostMatrix) *rt.Table {
	tbl := rt.NewTable()
	coords := func(c *rt.GoCont, n int) ([]int, error) {
		from := 0
		if _, self := argAt(c, 0).TryTable(); self {
			from = 1
		}
		return intArgs(c, from, n)
	}
	tblSet(tbl, "get", rt.FunctionValue(s.fn("get", func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		xy, err := coords(c, 2)
		if err != nil {
			return nil, err
		}
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(cm.Get(xy[0], xy[1])))), nil
	}, 3, false)))
	tblSet(tbl, "set", rt.FunctionValue(s.fn("set", func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		xyc, err := coords(c, 3)
		if err != nil {
			return nil, err
		}
		cm.Set(xyc[0], xyc[1], clampUint8(xyc[2]))
		return c.Next(), nil
	}, 4, false)))
	return tbl
}

// npcPosArgs reads a position at argument n: x, y or an object. It returns the next argument's
// index.
func npcPosArgs(c *rt.GoCont, n int) (x, y, next int, err error) {
	if tbl, ok := argAt(c, n).TryTable(); ok {
		x, okx := asInt(tblGet(tbl, "x"))
		y, oky := asInt(tblGet(tbl, "y"))
		if !okx || !oky {
			return 0, 0, 0, errors.New("position without x and y")
		}
		return x, y, n + 1, nil
	}
	xy, err := intArgs(c, n, 2)
	if err != nil {
		return 0, 0, 0, err
	}
	return xy[0], xy[1], n + 2, nil
}

// entitiesOf is the objects a list of object tables or ids names.
func (s *NPCScript) entitiesOf(v rt.Value) []engine.Entity {
	tbl, ok := v.TryTable()
	if !ok {
		return nil
	}
	var out []engine.Entity
	for i := 1; ; i++ {
		item := tblGetInt(tbl, i)
		if item.IsNil() {
			return out
		}
		if o, ok := item.TryTable(); ok {
			item = tblGet(o, "id")
		}
		if id, ok := item.TryString(); ok {
			if e, ok := s.v.Object(id); ok {
				out = append(out, e)
			}
		}
	}
}

// goalsOf reads goals: tables with x, y and an optional range.
func goalsOf(v rt.Value) []engine.Goal {
	tbl, ok := v.TryTable()
	if !ok {
		return nil
	}
	var out []engine.Goal
	for i := 1; ; i++ {
		g, ok := tblGetInt(tbl, i).TryTable()
		if !ok {
			return out
		}
		x, _ := asInt(tblGet(g, "x"))
		y, _ := asInt(tblGet(g, "y"))
		r, _ := asInt(tblGet(g, "range"))
		out = append(out, engine.Goal{X: x, Y: y, Range: r})
	}
}

// luaFindPath is npc.findPath(x, y | from, goals, opts): a list of {x, y} steps.
func (s *NPCScript) luaFindPath(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	x, y, n, err := npcPosArgs(c, 0)
	if err != nil {
		return nil, err
	}
	var cbErr error
	res := s.v.FindPath(x, y, goalsOf(argAt(c, n)), s.pathOpts(t, argAt(c, n+1), &cbErr))
	if cbErr != nil {
		return nil, cbErr
	}
	t.RequireCPU(npcHelperCPU + uint64(res.Ops)*20)
	out := rt.NewTable()
	for i, st := range res.Path {
		step := rt.NewTable()
		tblSet(step, "x", rt.IntValue(int64(st.X)))
		tblSet(step, "y", rt.IntValue(int64(st.Y)))
		tblSetInt(out, i+1, rt.TableValue(step))
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
}

// luaFindClosestByPath is npc.findClosestByPath(x, y | from, objects, opts): the object, or nil.
func (s *NPCScript) luaFindClosestByPath(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	x, y, n, err := npcPosArgs(c, 0)
	if err != nil {
		return nil, err
	}
	var cbErr error
	e, ok := s.v.FindClosestByPath(x, y, s.entitiesOf(argAt(c, n)), s.pathOpts(t, argAt(c, n+1), &cbErr))
	if cbErr != nil {
		return nil, cbErr
	}
	t.RequireCPU(npcHelperCPU)
	if !ok {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(s.objTable(e))), nil
}

// luaFlee is npc.flee(creep, hostiles, range): a direction away from them, or 0.
func (s *NPCScript) luaFlee(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	e, ok, err := s.entityArg(c, 0)
	if err != nil {
		return nil, err
	}
	rng, _ := asInt(argAt(c, 2))
	dir := 0
	if ok {
		t.RequireCPU(npcHelperCPU)
		dir = s.v.Flee(e, s.entitiesOf(argAt(c, 1)), rng)
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(dir))), nil
}

// luaMoveTo is npc.moveTo(creep, x, y | target, opts): the direction of the next step on the
// creep's cached path, or 0. It queues nothing; pass the direction to npc.move. opts adds
// range and reusePath to findPath's.
func (s *NPCScript) luaMoveTo(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, err := idArg(c, 0)
	if err != nil {
		return nil, err
	}
	x, y, n, err := npcPosArgs(c, 1)
	if err != nil {
		return nil, err
	}
	var cbErr error
	opts := engine.NPCMoveOpts{NPCPathOpts: s.pathOpts(t, argAt(c, n), &cbErr)}
	if tbl, ok := argAt(c, n).TryTable(); ok {
		opts.Range, _ = asInt(tblGet(tbl, "range"))
		opts.ReusePath, _ = asInt(tblGet(tbl, "reusePath"))
	}
	t.RequireCPU(npcHelperCPU)
	dir := s.v.MoveTo(id, x, y, opts)
	if cbErr != nil {
		return nil, cbErr
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(dir))), nil
}
