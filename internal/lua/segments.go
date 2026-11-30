package lua

import (
	"errors"
	"fmt"
	"strconv"

	rt "github.com/arnodel/golua/runtime"

	"go-screeps/internal/engine"
)

// RawMemory segments (driver runtime.js): screeps.RawMemory.segments holds the segments made
// active on an earlier turn, keyed by id; setActiveSegments picks the ones loaded from the
// next turn; every segment left in the table when a turn ends is saved.

type segmentState struct {
	tbl       *rt.Table // screeps.RawMemory
	active    []int     // this turn's setActiveSegments call
	setActive bool
}

var errTooManyActiveSegments = errors.New("only 10 memory segments can be active at the same time")

// initRawMemory adds screeps.RawMemory to the module, before any bot code loads.
func (vm *BotVM) initRawMemory() {
	vm.segs.tbl = rt.NewTable()
	tblSet(vm.segs.tbl, "setActiveSegments", rt.FunctionValue(vm.newGoFunc("RawMemory.setActiveSegments", vm.setActiveSegments, 1, false)))
	tblSet(vm.segs.tbl, "segments", rt.TableValue(rt.NewTable()))
	tblSet(vm.screepsMod, "RawMemory", rt.TableValue(vm.segs.tbl))
}

// beginSegments refreshes RawMemory.segments for a turn.
func (vm *BotVM) beginSegments(world *engine.World) {
	vm.segs.active, vm.segs.setActive = nil, false
	segs := rt.NewTable()
	for id, s := range world.ActiveMemorySegments(vm.UserID) {
		segs.Set(rt.IntValue(int64(id)), rt.StringValue(s))
	}
	tblSet(vm.segs.tbl, "segments", rt.TableValue(segs))
}

// setActiveSegments is RawMemory.setActiveSegments(ids).
func (vm *BotVM) setActiveSegments(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	ids, ok := argAt(c, 0).TryTable()
	if !ok {
		return nil, fmt.Errorf("%q is not an array", argAt(c, 0).TypeName())
	}
	n := int(ids.Len())
	if n > engine.MaxActiveSegments {
		return nil, errTooManyActiveSegments
	}
	active := make([]int, 0, n)
	for i := 1; i <= n; i++ {
		v := ids.Get(rt.IntValue(int64(i)))
		id, ok := segmentID(v)
		if !ok {
			return nil, fmt.Errorf("%q is not a valid segment ID", luaText(v))
		}
		active = append(active, id)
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
