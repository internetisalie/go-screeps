package lua

import (
	"errors"
	"fmt"
	"strconv"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// RawMemory segments (driver runtime.js): screeps.RawMemory.segments holds the segments made
// active on an earlier turn, keyed by id; setActiveSegments picks the ones loaded from the
// next turn; every segment left in the table when a turn ends is saved.

type segmentState struct {
	tbl       *rt.Table // screeps.RawMemory
	active    []int     // this turn's setActiveSegments call
	setActive bool
	settings  engine.SegmentSettings // this turn's public and foreign segment calls
}

var errTooManyActiveSegments = errors.New("only 10 memory segments can be active at the same time")

// initRawMemory adds screeps.RawMemory to the module, before any bot code loads.
func (vm *BotVM) initRawMemory() {
	vm.segs.tbl = rt.NewTable()
	tblSet(vm.segs.tbl, "setActiveSegments", rt.FunctionValue(vm.newGoFunc("RawMemory.setActiveSegments", vm.setActiveSegments, 1, false)))
	tblSet(vm.segs.tbl, "setPublicSegments", rt.FunctionValue(vm.newGoFunc("RawMemory.setPublicSegments", vm.setPublicSegments, 1, false)))
	tblSet(vm.segs.tbl, "setDefaultPublicSegment", rt.FunctionValue(vm.newGoFunc("RawMemory.setDefaultPublicSegment", vm.setDefaultPublicSegment, 1, false)))
	tblSet(vm.segs.tbl, "setActiveForeignSegment", rt.FunctionValue(vm.newGoFunc("RawMemory.setActiveForeignSegment", vm.setActiveForeignSegment, 2, false)))
	tblSet(vm.segs.tbl, "get", rt.FunctionValue(vm.newGoFunc("RawMemory.get", vm.rawMemoryGet, 0, false)))
	tblSet(vm.segs.tbl, "set", rt.FunctionValue(vm.newGoFunc("RawMemory.set", vm.rawMemorySet, 1, false)))
	tblSet(vm.segs.tbl, "segments", rt.TableValue(rt.NewTable()))
	tblSet(vm.screepsMod, "RawMemory", rt.TableValue(vm.segs.tbl))
}

// beginSegments refreshes RawMemory.segments for a turn.
func (vm *BotVM) beginSegments(world *engine.World) {
	vm.segs.active, vm.segs.setActive = nil, false
	vm.segs.settings = engine.SegmentSettings{}
	segs := rt.NewTable()
	for id, s := range world.ActiveMemorySegments(vm.UserID) {
		segs.Set(rt.IntValue(int64(id)), rt.StringValue(s))
	}
	tblSet(vm.segs.tbl, "segments", rt.TableValue(segs))
	foreign := rt.NilValue
	if f, ok := world.ForeignMemorySegment(vm.UserID); ok {
		ft := rt.NewTableWithCapacity(0, 3)
		tblSet(ft, "username", rt.StringValue(f.Username))
		tblSet(ft, "id", rt.IntValue(int64(f.ID)))
		if f.Written {
			tblSet(ft, "data", rt.StringValue(f.Data))
		}
		foreign = rt.TableValue(ft)
	}
	tblSet(vm.segs.tbl, "foreignSegment", foreign)
}

// segmentIDs reads a list of segment ids for setActiveSegments and setPublicSegments.
func segmentIDs(v rt.Value) ([]int, error) {
	ids, ok := v.TryTable()
	if !ok {
		return nil, fmt.Errorf("%q is not an array", v.TypeName())
	}
	n := int(ids.Len())
	out := make([]int, 0, n)
	for i := 1; i <= n; i++ {
		e := ids.Get(rt.IntValue(int64(i)))
		id, ok := segmentID(e)
		if !ok {
			return nil, fmt.Errorf("%q is not a valid segment ID", luaText(e))
		}
		out = append(out, id)
	}
	return out, nil
}

// setPublicSegments is RawMemory.setPublicSegments(ids): the segments other players may read.
func (vm *BotVM) setPublicSegments(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	ids, err := segmentIDs(argAt(c, 0))
	if err != nil {
		return nil, err
	}
	vm.segs.settings.Public = &ids
	return c.Next(), nil
}

// setDefaultPublicSegment is RawMemory.setDefaultPublicSegment(id), nil clearing it.
func (vm *BotVM) setDefaultPublicSegment(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	v := argAt(c, 0)
	id := -1
	if !v.IsNil() {
		var ok bool
		if id, ok = segmentID(v); !ok {
			return nil, fmt.Errorf("%q is not a valid segment ID", luaText(v))
		}
	}
	vm.segs.settings.DefaultPublic = &id
	return c.Next(), nil
}

// setActiveForeignSegment is RawMemory.setActiveForeignSegment(username, id): the other
// player's segment to load from the next turn, their default public one when id is nil, and
// none when username is nil.
func (vm *BotVM) setActiveForeignSegment(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	name := argAt(c, 0)
	if name.IsNil() {
		vm.segs.settings.Foreign, vm.segs.settings.ClearForeign = nil, true
		return c.Next(), nil
	}
	ref := &engine.ForeignSegmentRef{Username: luaText(name)}
	if v := argAt(c, 1); !v.IsNil() {
		id, ok := segmentID(v)
		if !ok {
			return nil, fmt.Errorf("%q is not a valid segment ID", luaText(v))
		}
		ref.ID = id
	}
	vm.segs.settings.Foreign, vm.segs.settings.ClearForeign = ref, false
	return c.Next(), nil
}

// setActiveSegments is RawMemory.setActiveSegments(ids).
func (vm *BotVM) setActiveSegments(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if ids, ok := argAt(c, 0).TryTable(); ok && int(ids.Len()) > engine.MaxActiveSegments {
		return nil, errTooManyActiveSegments
	}
	active, err := segmentIDs(argAt(c, 0))
	if err != nil {
		return nil, err
	}
	vm.segs.active, vm.segs.setActive = active, true
	return c.Next(), nil
}

// saveSegments writes back the segments in RawMemory.segments at the end of a turn, with the
// reference's checks: at most 10, ids 0-99, strings of at most 100 KB.
func (vm *BotVM) saveSegments() error {
	if vm.segs.tbl == nil || vm.world == nil {
		return nil
	}
	writes := map[int]string{}
	if segs, ok := tblGet(vm.segs.tbl, "segments").TryTable(); ok {
		for k, v, ok := segs.Next(rt.NilValue); ok && !k.IsNil(); k, v, ok = segs.Next(k) {
			if len(writes) == engine.MaxActiveSegments {
				return errors.New("cannot save more than 10 memory segments on the same tick")
			}
			id, okID := segmentID(k)
			if !okID {
				return fmt.Errorf("%q is not a valid memory segment ID", luaText(k))
			}
			s, okS := v.TryString()
			if !okS {
				return fmt.Errorf("memory segment #%d is not a string", id)
			}
			if len(s) > engine.MemorySegmentMaxLength {
				return fmt.Errorf("memory segment #%d has exceeded 100 KB length limit", id)
			}
			writes[id] = s
		}
	}
	vm.world.SaveMemorySegments(vm.UserID, writes, vm.segs.active, vm.segs.setActive)
	vm.world.SaveSegmentSettings(vm.UserID, vm.segs.settings)
	return nil
}

// segmentID reads a segment id: an integer, or a string of one, in 0..99.
func segmentID(v rt.Value) (int, bool) {
	id, ok := asInt(v)
	if s, isStr := v.TryString(); isStr {
		n, err := strconv.Atoi(s)
		id, ok = n, err == nil
	}
	return id, ok && id >= 0 && id < engine.MemorySegmentCount
}

func luaText(v rt.Value) string {
	if s, ok := v.ToString(); ok {
		return s
	}
	return v.TypeName()
}
