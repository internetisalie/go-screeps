package engine

const (
	HARVEST_POWER         = 2
	HARVEST_MINERAL_POWER = 1
)

// Source and mineral constants.
const (
	SOURCE_ENERGY_CAPACITY         = 3000
	SOURCE_ENERGY_NEUTRAL_CAPACITY = 1500
	SOURCE_ENERGY_REGEN            = 300
	MINERAL_DENSITY_AMOUNT         = 70000
)

func harvest(w *World, room *Room, actor, target *Entity) {
	if target == nil || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
		return
	}
	work := actor.CountActiveParts(WORK)
	if work == 0 {
		return
	}
	if target.Type == TYPE_SOURCE && target.Energy > 0 {
		amt := work * HARVEST_POWER
		if amt > target.Energy {
			amt = target.Energy
		}
		target.Energy -= amt
		if target.NextRegenerationTime == 0 {
			target.NextRegenerationTime = w.GameTime + SOURCE_ENERGY_REGEN
		}
		stored := actor.AddStore(RESOURCE_ENERGY, amt)
		if overflow := amt - stored; overflow > 0 {
			dropResource(w, room, actor.X, actor.Y, RESOURCE_ENERGY, overflow)
		}
		actor.SetAction("harvest", target.X, target.Y)
	} else if target.Type == TYPE_MINERAL && target.MineralAmount > 0 {
		amt := work * HARVEST_MINERAL_POWER
		if amt > target.MineralAmount {
			amt = target.MineralAmount
		}
		target.MineralAmount -= amt
		stored := actor.AddStore(target.MineralType, amt)
		if overflow := amt - stored; overflow > 0 {
			dropResource(w, room, actor.X, actor.Y, target.MineralType, overflow)
		}
		actor.SetAction("harvest", target.X, target.Y)
	}
}

func syncRoomSourceCapacities(room *Room, claimedOrReserved bool) {
	capVal := SOURCE_ENERGY_NEUTRAL_CAPACITY
	if claimedOrReserved {
		capVal = SOURCE_ENERGY_CAPACITY
	}
	for _, e := range room.Entities {
		if e.Type == TYPE_SOURCE {
			e.EnergyCapacity = capVal
			if e.Energy > capVal {
				e.Energy = capVal
			}
		}
	}
}
