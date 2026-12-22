package lua

import (
	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// Store (game/store.js).

// initStoreMT registers Store's methods.
func (vm *BotVM) initStoreMT() {
	vm.storeMT = vm.methodTable(map[string]methodSpec{
		"getUsedCapacity": {vm.storeGetUsedCapacity, 2},
		"getFreeCapacity": {vm.storeGetFreeCapacity, 2},
		"getCapacity":     {vm.storeGetCapacity, 2},
	})
	// A store gives 0 for a known resource it holds none of, as Screeps'
	// Store proxy does (game/store.js); pairs still sees only what it holds.
	storeIdx := vm.storeMT.Get(rt.StringValue("__index")).AsTable()
	for _, res := range engine.ResourceConstants {
		tblSet(storeIdx, res, rt.IntValue(0))
	}
}

func entityHasStore(e *engine.Entity, typ string) bool {
	switch typ {
	case engine.TypeCreep, engine.TypePowerCreep, engine.TypeTombstone, engine.TypeRuin:
		return true
	}
	return engine.StructureKinds[typ].HasStore() || e.StoreCapacity > 0 || len(e.StoreCapacityResource) > 0 || len(e.Store) > 0
}

func (vm *BotVM) storeEntityRef(c *rt.GoCont) (storeRef, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return storeRef{}, err
	}
	if ref, ok := vm.storeMeta[self]; ok {
		return ref, nil
	}
	return storeRef{}, nil
}

func (vm *BotVM) findStoreEntityLocked(ref storeRef) *engine.Entity {
	if ref.id == "" {
		return nil
	}
	if ref.room != "" {
		if r := vm.world.Rooms[ref.room]; r != nil {
			if e, ok := r.Entities[ref.id]; ok {
				return e
			}
		}
	}
	for _, r := range vm.world.Rooms {
		if e, ok := r.Entities[ref.id]; ok {
			return e
		}
	}
	return nil
}

// storeMethod is a store method's value for e, as game/store.js gives it: ok false where it
// gives null.
type storeMethod func(e *engine.Entity, res string) (val int, ok bool)

// storeUsed is getUsedCapacity: a resource's amount, or every resource's with none; null for a
// resource a per-resource store cannot hold, and with no resource for one with no room beyond
// its per-resource capacities (a spawn, or a lab holding a mineral).
func storeUsed(e *engine.Entity, res string) (int, bool) {
	perRes := e.StoreCapacityResource != nil
	if res == "" {
		return e.UsedCapacity(""), !perRes || e.CapacityFor("") != 0
	}
	if n := e.Store[res]; n != 0 {
		return n, true
	}
	return 0, !perRes || e.CapacityFor(res) != 0
}

// storeCapacity is getCapacity: a resource's capacity, or with none the store's total; null
// where that is 0, and with no resource for a per-resource store.
func storeCapacity(e *engine.Entity, res string) (int, bool) {
	if res == "" {
		return e.StoreCapacity, e.StoreCapacityResource == nil && e.StoreCapacity != 0
	}
	c := e.CapacityFor(res)
	return c, c != 0
}

// storeFree is getFreeCapacity: capacity less what is used, not clamped at 0; null for a
// resource the store cannot hold, and where getCapacity is null.
func storeFree(e *engine.Entity, res string) (int, bool) {
	if e.CapacityFor(res) == 0 {
		return 0, false
	}
	capacity, ok := storeCapacity(e, res)
	if e.StoreCapacity == 0 {
		used, _ := storeUsed(e, res)
		return capacity - used, true
	}
	if !ok {
		return 0, false
	}
	if e.StoreCapacityResource != nil {
		used, _ := storeUsed(e, res)
		return capacity - used, true
	}
	return capacity - e.UsedCapacity(""), true
}

// storeCall answers a store method from c's store, 0 for a store that is gone.
func (vm *BotVM) storeCall(t *rt.Thread, c *rt.GoCont, method storeMethod) (rt.Cont, error) {
	ref, err := vm.storeEntityRef(c)
	if err != nil {
		return nil, err
	}
	res := optString(c, 1)
	if ref.id == "" || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(0)), nil
	}
	vm.rlockWorld()
	val, ok := 0, true
	if e := vm.findStoreEntityLocked(ref); e != nil {
		val, ok = method(e, res)
	}
	vm.runlockWorld()
	if !ok {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(val))), nil
}

func (vm *BotVM) storeGetUsedCapacity(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	return vm.storeCall(t, c, storeUsed)
}

func (vm *BotVM) storeGetFreeCapacity(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	return vm.storeCall(t, c, storeFree)
}

func (vm *BotVM) storeGetCapacity(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	return vm.storeCall(t, c, storeCapacity)
}
