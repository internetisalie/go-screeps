package engine

// Resource constants.
const (
	ResourceEnergy    = "energy"
	ResourceHydrogen  = "H"
	ResourceOxygen    = "O"
	ResourceUtrium    = "U"
	ResourceLemergium = "L"
	ResourceKeanium   = "K"
	ResourceZynthium  = "Z"
	ResourceCatalyst  = "X"
)

const (
	StorageCapacity = 1000000
	// FACTORY_*: a factory holds 50,000 of anything.
	FactoryCapacity = 50000
	FactoryHits     = 1000
	// TERMINAL_*: a terminal holds 300,000 of anything; a send costs energy,
	// moves at least TerminalMinSend, and leaves the terminal cooling down.
	TerminalCapacity  = 300000
	TerminalHits      = 3000
	TerminalSendCost  = 0.1
	TerminalMinSend   = 100
	TerminalCooldown  = 10
	ContainerCapacity = 2000
	EnergyDecay       = 1000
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
// A store with per-resource capacities holds each of those up to its own, and any other resource up
// to what StoreCapacity leaves beyond them, as the reference's capacityForResource: a spawn holds
// only energy, an empty lab energy and any one mineral. With no resource it is the sum of both.
func (e *Entity) Capacity(resource string) int {
	if e.StoreCapacityResource != nil {
		reserved := 0
		for _, v := range e.StoreCapacityResource {
			reserved += v
		}
		if resource == "" {
			return max(e.StoreCapacity, reserved)
		}
		return e.CapacityFor(resource)
	}
	return e.StoreCapacity
}

// CapacityFor is the reference's utils.capacityForResource: resource's own capacity if it has one,
// else what StoreCapacity leaves beyond the per-resource capacities. With no resource it is that
// remainder alone.
func (e *Entity) CapacityFor(resource string) int {
	if c := e.StoreCapacityResource[resource]; resource != "" && c > 0 {
		return c
	}
	reserved := 0
	for _, v := range e.StoreCapacityResource {
		reserved += v
	}
	return max(0, e.StoreCapacity-reserved)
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
		rem := e.CapacityFor(resource) - e.UsedCapacity(resource)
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
	add := min(amount, free)
	if e.Store == nil {
		e.Store = make(map[string]int)
	}
	e.Store[resource] += add
	e.syncEnergyField()
	if e.Type == StructureLab {
		e.syncLabStore()
	}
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
	sub := min(amount, cur)
	e.Store[resource] -= sub
	if e.Store[resource] == 0 && resource != ResourceEnergy {
		delete(e.Store, resource)
	}
	if e.Type == StructureLab {
		e.syncLabStore()
	}
	e.syncEnergyField()
	return sub
}

func (e *Entity) syncEnergyField() {
	switch e.Type {
	case StructureSpawn, StructureExtension, StructureTower, StructureLink:
		e.Energy = e.Store[ResourceEnergy]
	}
}

func dropResource(w *World, room *Room, x, y int, resType string, amount int) {
	if amount <= 0 {
		return
	}
	// A container on the tile takes what fits; only the rest lands on the ground.
	for _, e := range room.Entities {
		if e.Type == StructureContainer && e.X == x && e.Y == y && e.Hits > 0 {
			amount -= e.AddStore(resType, amount)
			break
		}
	}
	if amount <= 0 {
		return
	}
	// Merge with existing dropped resource of the same type on this tile.
	for _, e := range room.Entities {
		if e.Type == TypeResource && e.X == x && e.Y == y && e.ResourceType == resType {
			e.Amount += amount
			return
		}
	}
	id := w.nextEntityID("res")
	room.Entities[id] = &Entity{
		ID:           id,
		Type:         TypeResource,
		Room:         room.Name,
		X:            x,
		Y:            y,
		ResourceType: resType,
		Amount:       amount,
	}
}

// syncLabStore gives a lab's store the capacities creeps/transfer.js and withdraw.js leave: room
// for LabEnergyCapacity energy and, while it holds none, LabMineralCapacity of any one mineral;
// while it holds one, LabMineralCapacity of that mineral and nothing else.
func (e *Entity) syncLabStore() {
	e.StoreCapacityResource = map[string]int{ResourceEnergy: LabEnergyCapacity}
	if m := e.LabMineral(); m != "" {
		e.StoreCapacityResource[m] = LabMineralCapacity
		e.StoreCapacity = 0
		return
	}
	e.StoreCapacity = LabEnergyCapacity + LabMineralCapacity
}

// LabMineral is the mineral a lab holds (mineralType), or "" for none.
func (e *Entity) LabMineral() string {
	for res, n := range e.Store {
		if res != ResourceEnergy && n > 0 {
			return res
		}
	}
	return ""
}
