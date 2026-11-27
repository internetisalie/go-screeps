package engine

// Resource constants.
const (
	RESOURCE_ENERGY    = "energy"
	RESOURCE_HYDROGEN  = "H"
	RESOURCE_OXYGEN    = "O"
	RESOURCE_UTRIUM    = "U"
	RESOURCE_LEMERGIUM = "L"
	RESOURCE_KEANIUM   = "K"
	RESOURCE_ZYNTHIUM  = "Z"
	RESOURCE_CATALYST  = "X"
)

const (
	STORAGE_CAPACITY   = 1000000
	CONTAINER_CAPACITY = 2000
	ENERGY_DECAY       = 1000
)

// UsedCapacity returns the stored amount of resource, or total stored across all resources if resource == "".
func (e *Entity) UsedCapacity(resource string) int {
	if e.Store == nil {
		return 0
	}
	if resource != "" {
		return e.Store[resource]
	}
	total := 0
	for _, v := range e.Store {
		total += v
	}
	return total
}

// Capacity returns the store capacity for the given resource (or general capacity if resource == "").
func (e *Entity) Capacity(resource string) int {
	if e.StoreCapacityResource != nil {
		if resource == "" {
			total := 0
			for _, v := range e.StoreCapacityResource {
				total += v
			}
			return total
		}
		return e.StoreCapacityResource[resource]
	}
	return e.StoreCapacity
}

// FreeCapacity returns remaining capacity for resource (or general remaining capacity if resource == "").
func (e *Entity) FreeCapacity(resource string) int {
	if e.StoreCapacityResource != nil {
		if resource == "" {
			rem := e.Capacity("") - e.UsedCapacity("")
			if rem < 0 {
				return 0
			}
			return rem
		}
		capRes, ok := e.StoreCapacityResource[resource]
		if !ok {
			return 0
		}
		rem := capRes - e.UsedCapacity(resource)
		if rem < 0 {
			return 0
		}
		return rem
	}
	rem := e.StoreCapacity - e.UsedCapacity("")
	if rem < 0 {
		return 0
	}
	return rem
}

// AddStore adds up to amount of resource to the entity's store and returns the actual amount added.
func (e *Entity) AddStore(resource string, amount int) int {
	if amount <= 0 {
		return 0
	}
	free := e.FreeCapacity(resource)
	if free <= 0 {
		return 0
	}
	add := amount
	if add > free {
		add = free
	}
	if e.Store == nil {
		e.Store = make(map[string]int)
	}
	e.Store[resource] += add
	e.syncEnergyField()
	return add
}

// SubStore removes up to amount of resource from the entity's store and returns the actual amount removed.
func (e *Entity) SubStore(resource string, amount int) int {
	if amount <= 0 || e.Store == nil {
		return 0
	}
	cur := e.Store[resource]
	if cur <= 0 {
		return 0
	}
	sub := amount
	if sub > cur {
		sub = cur
	}
	e.Store[resource] -= sub
	if e.Store[resource] == 0 && resource != RESOURCE_ENERGY {
		delete(e.Store, resource)
	}
	e.syncEnergyField()
	return sub
}

func (e *Entity) syncEnergyField() {
	switch e.Type {
	case STRUCTURE_SPAWN, STRUCTURE_EXTENSION, STRUCTURE_TOWER, STRUCTURE_LINK:
		e.Energy = e.Store[RESOURCE_ENERGY]
	}
}

func dropResource(w *World, room *Room, x, y int, resType string, amount int) {
	if amount <= 0 {
		return
	}
	// Merge with existing dropped resource of the same type on this tile.
	for _, e := range room.Entities {
		if e.Type == TYPE_RESOURCE && e.X == x && e.Y == y && e.ResourceType == resType {
			e.Amount += amount
			return
		}
	}
	id := w.nextEntityID("res")
	room.Entities[id] = &Entity{
		ID:           id,
		Type:         TYPE_RESOURCE,
		Room:         room.Name,
		X:            x,
		Y:            y,
		ResourceType: resType,
		Amount:       amount,
	}
}
