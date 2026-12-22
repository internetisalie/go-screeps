package lua

import (
	"maps"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// Structures other than spawns, and construction sites (game/structures.js).

// initStructureMTs registers the methods of every other structure and of construction sites.
func (vm *BotVM) initStructureMTs() {
	vm.structMT = vm.structureTable(nil)
	vm.towerMT = vm.structureTable(map[string]methodSpec{
		"attack": {targetAction(vm, queueTowerTarget[engine.TowerAttackRequest]), 2},
		"heal":   {targetAction(vm, queueTowerTarget[engine.TowerHealRequest]), 2},
		"repair": {targetAction(vm, queueTowerTarget[engine.TowerRepairRequest]), 2},
	})
	vm.linkMT = vm.structureTable(map[string]methodSpec{
		"transferEnergy": {vm.linkTransferEnergy, 3},
	})
	vm.terminalMT = vm.structureTable(map[string]methodSpec{
		"send": {vm.terminalSend, 5},
	})
	vm.labMT = vm.structureTable(map[string]methodSpec{
		"runReaction":     {vm.labReaction(engine.LabRunReaction), 3},
		"reverseReaction": {vm.labReaction(engine.LabReverseReaction), 3},
		"boostCreep":      {vm.labBoost(engine.LabBoostCreep), 3},
		"unboostCreep":    {vm.labBoost(engine.LabUnboostCreep), 2},
	})
	vm.observerMT = vm.structureTable(map[string]methodSpec{
		"observeRoom": {vm.observerObserveRoom, 2},
	})
	vm.powerSpawnMT = vm.structureTable(map[string]methodSpec{
		"processPower": {vm.powerSpawnProcess, 1},
	})
	vm.factoryMT = vm.structureTable(map[string]methodSpec{
		"produce": {vm.factoryProduce, 2},
	})
	vm.rampartMT = vm.structureTable(map[string]methodSpec{
		"setPublic": {vm.rampartSetPublic, 2},
	})
	vm.siteMT = vm.methodTable(map[string]methodSpec{
		"remove": {vm.siteRemove, 1},
	})
}

// structureTable is methodTable for a structure: methods and the ones every structure has.
func (vm *BotVM) structureTable(methods map[string]methodSpec) *rt.Table {
	all := map[string]methodSpec{
		"isActive": {vm.structureIsActive, 1},
		"destroy":  {vm.structureDestroy, 1},
	}
	maps.Copy(all, methods)
	return vm.methodTable(all)
}

func queueTowerTarget[R engine.TowerAction](w *engine.World, user string, r R) int {
	return w.QueueTowerAction(user, r)
}

// structureIsActive is Structure.isActive (game/structures.js): false for an
// owned structure beyond its controller's allowance, counted from the controller.
func (vm *BotVM) structureIsActive(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := vm.selfID(c)
	if !ok {
		return c.PushingNext1(t.Runtime, rt.BoolValue(false)), nil
	}
	vm.charge(chargeFindCall)
	return c.PushingNext1(t.Runtime, rt.BoolValue(vm.world.StructureActive(id))), nil
}

// structureDestroy is Structure.destroy.
func (vm *BotVM) structureDestroy(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := vm.selfID(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	vm.charge(chargeIntent)
	return pushCode(t, c, vm.world.QueueDestroyStructure(vm.UserID, id))
}

// rampartSetPublic is StructureRampart.setPublic; any truthy value makes the rampart public.
func (vm *BotVM) rampartSetPublic(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := vm.selfID(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	vm.charge(chargeIntent)
	code := vm.world.QueueSetPublic(vm.UserID, engine.SetPublicRequest{ID: id, IsPublic: rt.Truth(argAt(c, 1))})
	return pushCode(t, c, code)
}

// siteRemove is ConstructionSite.remove.
func (vm *BotVM) siteRemove(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := vm.selfID(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	vm.charge(chargeIntent)
	return pushCode(t, c, vm.world.QueueRemoveConstructionSite(vm.UserID, id))
}

func (vm *BotVM) linkTransferEnergy(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	actorID, ok := vm.selfID(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	targetID, ok := extractTargetID(argAt(c, 1))
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	amount := optInt(c, 2)
	vm.charge(chargeIntent)
	code := vm.world.QueueLinkTransfer(vm.UserID, engine.LinkTransferRequest{
		ActorID:  actorID,
		TargetID: targetID,
		Amount:   amount,
	})
	return pushCode(t, c, code)
}

// terminalSend is StructureTerminal.send(resourceType, amount, destination, description).
// A description that is given but not a string is ERR_INVALID_ARGS.
func (vm *BotVM) terminalSend(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	actorID, ok := vm.selfID(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	desc := argAt(c, 4)
	if _, isStr := desc.TryString(); !desc.IsNil() && !isStr {
		return pushCode(t, c, engine.ErrInvalidArgs)
	}
	vm.charge(chargeIntent)
	code := vm.world.QueueTerminalSend(vm.UserID, engine.TerminalSendRequest{
		ActorID:      actorID,
		ResourceType: optString(c, 1),
		Amount:       optInt(c, 2),
		TargetRoom:   optString(c, 3),
		Description:  optString(c, 4),
	})
	return pushCode(t, c, code)
}

// factoryProduce is StructureFactory.produce(resourceType).
func (vm *BotVM) factoryProduce(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := vm.selfID(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	res, _ := argAt(c, 1).TryString()
	vm.charge(chargeIntent)
	code := vm.world.QueueProduce(vm.UserID, engine.ProduceRequest{FactoryID: id, ResourceType: res})
	return pushCode(t, c, code)
}

// observerObserveRoom is StructureObserver.observeRoom(roomName). A name that is not a string
// is ERR_INVALID_ARGS, as in the reference.
func (vm *BotVM) observerObserveRoom(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := vm.selfID(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	name, _ := argAt(c, 1).TryString()
	vm.charge(chargeIntent)
	code := vm.world.QueueObserveRoom(vm.UserID, engine.ObserveRoomRequest{ObserverID: id, RoomName: name})
	return pushCode(t, c, code)
}

// powerSpawnProcess is StructurePowerSpawn.processPower().
func (vm *BotVM) powerSpawnProcess(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := vm.selfID(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	vm.charge(chargeIntent)
	code := vm.world.QueueProcessPower(vm.UserID, engine.ProcessPowerRequest{SpawnID: id})
	return pushCode(t, c, code)
}

// labCall queues a lab method built from its arguments. A reagent lab or creep that is no
// object leaves its id empty, so the engine answers it in the reference's check order.
func (vm *BotVM) labCall(t *rt.Thread, c *rt.GoCont, build func(labID string) engine.LabAction) (rt.Cont, error) {
	labID, ok := vm.selfID(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	vm.charge(chargeIntent)
	code := vm.world.QueueLabAction(vm.UserID, build(labID))
	return pushCode(t, c, code)
}

// labReaction is StructureLab.runReaction(lab1, lab2) or reverseReaction(lab1, lab2).
func (vm *BotVM) labReaction(kind string) func(*rt.Thread, *rt.GoCont) (rt.Cont, error) {
	return func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		lab1, _ := extractTargetID(argAt(c, 1))
		lab2, _ := extractTargetID(argAt(c, 2))
		return vm.labCall(t, c, func(id string) engine.LabAction {
			return engine.LabAction{Kind: kind, LabID: id, Lab1: lab1, Lab2: lab2}
		})
	}
}

// labBoost is StructureLab.boostCreep(creep, bodyPartsCount) or unboostCreep(creep).
func (vm *BotVM) labBoost(kind string) func(*rt.Thread, *rt.GoCont) (rt.Cont, error) {
	return func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		creep, _ := extractTargetID(argAt(c, 1))
		parts := 0
		if kind == engine.LabBoostCreep {
			parts = optInt(c, 2)
		}
		return vm.labCall(t, c, func(id string) engine.LabAction {
			return engine.LabAction{Kind: kind, LabID: id, CreepID: creep, BodyParts: parts}
		})
	}
}
