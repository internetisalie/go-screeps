package engine

import "fmt"

const (
	HarvestPower        = 2
	HarvestMineralPower = 1
)

// Source and mineral constants.
const (
	SourceEnergyCapacity        = 3000
	SourceEnergyNeutralCapacity = 1500
	SourceEnergyKeeperCapacity  = 4000
	SourceEnergyRegen           = 300
)

func harvest(w *World, room *Room, actor, target *Entity) {
	if target == nil || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
		return
	}
	if actor.CountActiveParts(PartWork) == 0 {
		return
	}
	switch {
	case target.Type == TypeSource && target.Energy > 0:
		harvestSource(w, room, actor, target)
	case target.Type == TypeDeposit:
		harvestDeposit(w, room, actor, target)
	case target.Type == TypeMineral && target.MineralAmount > 0:
		harvestMineral(w, room, actor, target)
	}
}

func harvestSource(w *World, room *Room, actor, target *Entity) {
	power := bodyPower(actor.Body, PartWork, "harvest", HarvestPower)
	amt := min(power, target.Energy)
	target.Energy -= amt
	target.InvaderHarvested += amt
	w.noteHarvested(actor.User, amt)
	stored := actor.AddStore(ResourceEnergy, amt)
	if stored > 0 {
		actor.energyFrom = endOf(target)
		w.noteFlow(room.Name, FlowHarvest, ResourceEnergy, endOf(target), endOf(actor), stored)
	}
	if overflow := amt - stored; overflow > 0 {
		w.noteFlow(room.Name, FlowHarvest, ResourceEnergy, endOf(target), groundEnd(room, actor.X, actor.Y), overflow)
		dropResource(w, room, actor.X, actor.Y, ResourceEnergy, overflow)
	}
	actor.SetAction("harvest", target.X, target.Y)
	room.logEvent(EventHarvest, actor.ID, map[string]any{"targetId": target.ID, "amount": amt})
}

func harvestMineral(w *World, room *Room, actor, target *Entity) {
	ext := mineralExtractor(room, target)
	if mineralHarvestCode(room, target, actor.User) != OK {
		return
	}
	ext.extracted = true
	power := bodyPower(actor.Body, PartWork, "harvest", HarvestMineralPower)
	amt := min(power, target.MineralAmount)
	target.MineralAmount -= amt
	if o := w.output[actor.User]; o != nil {
		o.MineralsExtracted += int64(amt)
	}
	if target.MineralAmount == 0 {
		w.recordEventLocked(room.Name, "extract", fmt.Sprintf("%s extracted the last of %s's %s", w.userNameLocked(actor.User), room.Name, target.MineralType), target)
	}
	stored := actor.AddStore(target.MineralType, amt)
	if stored > 0 {
		actor.mineralFrom = endOf(target)
		w.noteFlow(room.Name, FlowHarvest, target.MineralType, endOf(target), endOf(actor), stored)
	}
	if overflow := amt - stored; overflow > 0 {
		w.noteFlow(room.Name, FlowHarvest, target.MineralType, endOf(target), groundEnd(room, actor.X, actor.Y), overflow)
		dropResource(w, room, actor.X, actor.Y, target.MineralType, overflow)
	}
	actor.SetAction("harvest", target.X, target.Y)
	// harvest.js logs the creep's harvest power here, not the amount taken.
	room.logEvent(EventHarvest, actor.ID, map[string]any{"targetId": target.ID, "amount": power})
}
