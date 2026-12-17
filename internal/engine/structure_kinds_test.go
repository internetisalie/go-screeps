package engine

import (
	"slices"
	"testing"
)

// The table agrees with the reference's constants where it restates them: OBSTACLE_OBJECT_TYPES
// (less the nuker, which go-screeps has not), what a player builds and with what, and which
// stores hold energy alone.
func TestStructureKinds(t *testing.T) {
	refObstacles := []string{
		"spawn", "creep", "powerCreep", "source", "mineral", "deposit", "controller",
		"constructedWall", "extension", "link", "storage", "tower", "observer", "powerSpawn", "powerBank",
		"lab", "terminal", "factory", "invaderCore",
	}
	for _, typ := range refObstacles {
		if !IsObstacleType(typ) {
			t.Errorf("%s is not an obstacle", typ)
		}
	}
	var energyOnly []string
	for typ, k := range StructureKinds {
		if IsObstacleType(typ) != slices.Contains(refObstacles, typ) {
			t.Errorf("%s: obstacle %v, OBSTACLE_OBJECT_TYPES says %v", typ, IsObstacleType(typ), !IsObstacleType(typ))
		}
		if k.Buildable() && (k.Limits == nil || k.Hits <= 0 || k.HitsMax < k.Hits) {
			t.Errorf("%s is built with %d of %d hits, limits %v", typ, k.Hits, k.HitsMax, k.Limits)
		}
		if !k.Buildable() && (k.Limits != nil || k.Hits != 0) {
			t.Errorf("%s, which no player builds, has hits %d or limits %v", typ, k.Hits, k.Limits)
		}
		if k.HoldsEnergyOnly() {
			energyOnly = append(energyOnly, typ)
		}
	}
	slices.Sort(energyOnly)
	if want := []string{StructureExtension, StructureLink, StructureSpawn, StructureTower}; !slices.Equal(energyOnly, want) {
		t.Errorf("energy-only stores %v, want %v", energyOnly, want)
	}
}

// A structure built, and one imported with no capacity of its own, get the same store as the
// table gives its type; a lab's follows its mineral, and an extension's its room's level.
func TestStructureStoresAsBuiltAndImported(t *testing.T) {
	w := NewWorld()
	room := &Room{Name: "W1N1", Entities: map[string]*Entity{}}
	for typ, k := range StructureKinds {
		if !k.Buildable() {
			continue
		}
		e := &Entity{Type: typ}
		initializeBuiltStructure(w, room, e)
		total, each := defaultStoreCapacity(&dbObject{Type: typ})
		if e.StoreCapacity != k.StoreTotal || total != k.StoreTotal || !mapsEqual(e.StoreCapacityResource, k.StoreEach) || !mapsEqual(each, k.StoreEach) {
			t.Errorf("%s: built %d %v, imported %d %v, want %d %v", typ, e.StoreCapacity, e.StoreCapacityResource, total, each, k.StoreTotal, k.StoreEach)
		}
		if (e.Store != nil) != k.HasStore() {
			t.Errorf("%s: store %v, has a store %v", typ, e.Store, k.HasStore())
		}
		if k.Decay > 0 && e.NextDecayTime != w.GameTime+k.Decay {
			t.Errorf("%s: first decay at %d, want %d", typ, e.NextDecayTime, w.GameTime+k.Decay)
		}
	}
	if _, each := defaultStoreCapacity(&dbObject{Type: StructureExtension, EnergyCapacity: 200}); each[ResourceEnergy] != 200 {
		t.Errorf("an extension imported with 200 energy capacity has %v", each)
	}
}

func mapsEqual(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// Building a notable structure is logged, and so is losing one or an extension; a road is
// neither.
func TestBuiltAndDestroyedEvents(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	cases := []struct {
		typ          string
		built, ended bool
	}{
		{StructureStorage, true, true},
		{StructureLab, true, true},
		{StructureObserver, true, true},
		{StructureExtension, false, true},
		{StructureRoad, false, false},
	}
	count := func(kind string) int {
		n := 0
		for _, ev := range w.events {
			if ev.Kind == kind {
				n++
			}
		}
		return n
	}
	for i, c := range cases {
		w.mu.Lock()
		site := &Entity{ID: "site" + c.typ, Type: TypeConstructionSite, StructureType: c.typ, User: user, Room: room.Name, X: 10 + i, Y: 40}
		room.Entities[site.ID] = site
		builds, losses := count("build"), count("danger")
		completeConstructionSite(w, room, site)
		var e *Entity
		for _, o := range room.Entities {
			if o.Type == c.typ && o.X == 10+i && o.Y == 40 {
				e = o
			}
		}
		e.Hits = 0
		removeDestroyedStructure(w, room, e, e.ID)
		w.mu.Unlock()
		if got := count("build") > builds; got != c.built {
			t.Errorf("%s built: logged %v, want %v", c.typ, got, c.built)
		}
		if got := count("danger") > losses; got != c.ended {
			t.Errorf("%s destroyed: logged %v, want %v", c.typ, got, c.ended)
		}
	}
}
