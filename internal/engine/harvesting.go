package engine

const (
	HarvestPower        = 2
	HarvestMineralPower = 1
)

// Source and mineral constants.
const (
	SourceEnergyCapacity        = 3000
	SourceEnergyNeutralCapacity = 1500
	SourceEnergyRegen           = 300
	MineralDensityAmount        = 70000
)

func harvest(w *World, room *Room, actor, target *Entity) {
	if target == nil || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
		return
	}
	work := actor.CountActiveParts(PartWork)
	if work == 0 {
		return
	}
	if target.Type == TypeSource && target.Energy > 0 {
		amt := work * HarvestPower
		if amt > target.Energy {
			amt = target.Energy
		}
		target.Energy -= amt
		if target.NextRegenerationTime == 0 {
			target.NextRegenerationTime = w.GameTime + SourceEnergyRegen
		}
		stored := actor.AddStore(ResourceEnergy, amt)
		if overflow := amt - stored; overflow > 0 {
			dropResource(w, room, actor.X, actor.Y, ResourceEnergy, overflow)
		}
		actor.SetAction("harvest", target.X, target.Y)
	} else if target.Type == TypeMineral && target.MineralAmount > 0 {
		amt := work * HarvestMineralPower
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
	capVal := SourceEnergyNeutralCapacity
	if claimedOrReserved {
		capVal = SourceEnergyCapacity
	}
	for _, e := range room.Entities {
		if e.Type == TypeSource {
			e.EnergyCapacity = capVal
			if e.Energy > capVal {
				e.Energy = capVal
			}
		}
	}
}
