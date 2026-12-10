package lua

import (
	"testing"

	"go-screeps/internal/engine"
)

// The store methods give what game/store.js gives, null included (-1 here), for each kind of
// store: a spawn (energy only), a container, a creep with no CARRY part, an empty lab (energy
// and any one mineral) and one holding H, and an overfull terminal.
func TestStoreMethodsMatchReference(t *testing.T) {
	const null = -1
	lab := func(store map[string]int, perRes map[string]int) *engine.Entity {
		return &engine.Entity{StoreCapacity: 5000, StoreCapacityResource: perRes, Store: store}
	}
	stores := map[string]*engine.Entity{
		"spawn":     {StoreCapacityResource: map[string]int{"energy": 300}, Store: map[string]int{"energy": 100}},
		"container": {StoreCapacity: 2000, Store: map[string]int{"energy": 30}},
		"no carry":  {Store: map[string]int{}},
		"lab":       lab(map[string]int{"energy": 500}, map[string]int{"energy": 2000}),
		"lab H":     lab(map[string]int{"energy": 500, "H": 1000}, map[string]int{"energy": 2000, "H": 3000}),
		"overfull":  {StoreCapacity: 300000, Store: map[string]int{"energy": 300100}},
	}
	type want struct{ capacity, used, free int }
	cases := []struct {
		store, res string
		want
	}{
		{"spawn", "", want{null, null, null}},
		{"spawn", "energy", want{300, 100, 200}},
		{"spawn", "H", want{null, null, null}},
		{"container", "", want{2000, 30, 1970}},
		{"container", "H", want{2000, 0, 1970}},
		{"no carry", "", want{null, 0, null}},
		{"no carry", "energy", want{null, 0, null}},
		{"lab", "", want{null, 500, null}},
		{"lab", "energy", want{2000, 500, 1500}},
		{"lab", "H", want{3000, 0, 3000}},
		{"lab H", "", want{null, null, null}},
		{"lab H", "H", want{3000, 1000, 2000}},
		{"lab H", "O", want{null, null, null}},
		{"overfull", "", want{300000, 300100, -100}},
	}
	get := func(m storeMethod, e *engine.Entity, res string) int {
		v, ok := m(e, res)
		if !ok {
			return null
		}
		return v
	}
	for _, c := range cases {
		e := stores[c.store]
		got := want{get(storeCapacity, e, c.res), get(storeUsed, e, c.res), get(storeFree, e, c.res)}
		if got != c.want {
			t.Errorf("%s %q: capacity, used, free = %v, want %v (-1 is null)", c.store, c.res, got, c.want)
		}
	}
}
