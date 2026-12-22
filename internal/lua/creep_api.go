package lua

import (
	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// Creep actions (game/creeps.js).

// initCreepMT registers Creep's methods.
func (vm *BotVM) initCreepMT() {
	vm.creepMT = vm.methodTable(map[string]methodSpec{
		"move":               {vm.creepMove, 2},
		"moveTo":             {vm.creepMoveTo, 4},
		"harvest":            {targetAction(vm, queueCreepTarget[engine.HarvestRequest]), 2},
		"transfer":           {vm.creepTransfer, 4},
		"withdraw":           {vm.creepWithdraw, 4},
		"pickup":             {targetAction(vm, queueCreepTarget[engine.PickupRequest]), 2},
		"drop":               {vm.creepDrop, 3},
		"build":              {targetAction(vm, queueCreepTarget[engine.BuildRequest]), 2},
		"repair":             {targetAction(vm, queueCreepTarget[engine.RepairRequest]), 2},
		"upgradeController":  {targetAction(vm, queueCreepTarget[engine.UpgradeControllerRequest]), 2},
		"claimController":    {targetAction(vm, queueCreepTarget[engine.ClaimControllerRequest]), 2},
		"reserveController":  {targetAction(vm, queueCreepTarget[engine.ReserveControllerRequest]), 2},
		"attackController":   {targetAction(vm, queueCreepTarget[engine.AttackControllerRequest]), 2},
		"attack":             {targetAction(vm, queueCreepTarget[engine.AttackRequest]), 2},
		"rangedAttack":       {targetAction(vm, queueCreepTarget[engine.RangedAttackRequest]), 2},
		"rangedMassAttack":   {vm.creepRangedMassAttack, 1},
		"heal":               {targetAction(vm, queueCreepTarget[engine.HealRequest]), 2},
		"rangedHeal":         {targetAction(vm, queueCreepTarget[engine.RangedHealRequest]), 2},
		"dismantle":          {targetAction(vm, queueCreepTarget[engine.DismantleRequest]), 2},
		"say":                {vm.creepSay, 2},
		"suicide":            {vm.creepSuicide, 1},
		"pull":               {targetAction(vm, queueCreepTarget[engine.PullRequest]), 2},
		"cancelOrder":        {vm.creepCancelOrder, 2},
		"moveByPath":         {vm.creepMoveByPath, 2},
		"getActiveBodyparts": {vm.creepGetActiveBodyparts, 2},
	})
}

func queueCreepTarget[R engine.CreepAction](w *engine.World, user string, r R) int {
	return w.QueueCreepAction(user, r)
}

func targetAction[R ~struct{ ActorID, TargetID string }](vm *BotVM, queue func(*engine.World, string, R) int) rt.GoFunctionFunc {
	return func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		actorID, ok := vm.selfID(c)
		if !ok {
			return pushCode(t, c, engine.ErrInvalidTarget)
		}
		targetID, ok := extractTargetID(argAt(c, 1))
		if !ok {
			return pushCode(t, c, engine.ErrInvalidTarget)
		}
		request := R{
			ActorID:  actorID,
			TargetID: targetID,
		}
		vm.charge(chargeIntent)
		code := queue(vm.world, vm.UserID, request)
		return pushCode(t, c, code)
	}
}

// resourceArgs reads a resource type at argument n and an amount after it, as
// transfer, withdraw and drop take them. game/creeps.js refuses a type that is
// missing or unknown, and a negative amount, with ERR_INVALID_ARGS; drop alone
// accepts a negative amount (and drops nothing). A nil amount is 0, all.
func resourceArgs(c *rt.GoCont, n int) (res string, amount, code int) {
	res = optString(c, n)
	amount = optInt(c, n+1)
	if !engine.IsResource(res) || amount < 0 {
		return res, amount, engine.ErrInvalidArgs
	}
	return res, amount, engine.OK
}

func (vm *BotVM) creepTransfer(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	actorID, ok := vm.selfID(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	targetID, ok := extractTargetID(argAt(c, 1))
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	resType, amount, code := resourceArgs(c, 2)
	if code != engine.OK {
		return pushCode(t, c, code)
	}
	vm.charge(chargeIntent)
	// game/creeps.js: energy transferred to a controller is upgradeController.
	if resType == engine.ResourceEnergy {
		if tgt := vm.world.GetEntity(targetID); tgt != nil && tgt.Type == engine.StructureController {
			code = vm.world.QueueCreepAction(vm.UserID, engine.UpgradeControllerRequest{ActorID: actorID, TargetID: targetID})
			return pushCode(t, c, code)
		}
	}
	code = vm.world.QueueCreepAction(vm.UserID, engine.TransferRequest{
		ActorID:      actorID,
		TargetID:     targetID,
		ResourceType: resType,
		Amount:       amount,
	})
	return pushCode(t, c, code)
}

func (vm *BotVM) creepWithdraw(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	actorID, ok := vm.selfID(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	targetID, ok := extractTargetID(argAt(c, 1))
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	resType, amount, code := resourceArgs(c, 2)
	if code != engine.OK {
		return pushCode(t, c, code)
	}
	vm.charge(chargeIntent)
	code = vm.world.QueueCreepAction(vm.UserID, engine.WithdrawRequest{
		ActorID:      actorID,
		TargetID:     targetID,
		ResourceType: resType,
		Amount:       amount,
	})
	return pushCode(t, c, code)
}

func (vm *BotVM) creepDrop(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	actorID, ok := vm.selfID(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	resType, amount, _ := resourceArgs(c, 1)
	if !engine.IsResource(resType) { // a negative amount is let through: drop.js drops nothing
		return pushCode(t, c, engine.ErrInvalidArgs)
	}
	vm.charge(chargeIntent)
	code := vm.world.QueueCreepAction(vm.UserID, engine.DropRequest{
		ActorID:      actorID,
		ResourceType: resType,
		Amount:       amount,
	})
	return pushCode(t, c, code)
}

func (vm *BotVM) creepRangedMassAttack(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	actorID, ok := vm.selfID(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	vm.charge(chargeIntent)
	code := vm.world.QueueCreepAction(vm.UserID, engine.RangedMassAttackRequest{ActorID: actorID})
	return pushCode(t, c, code)
}

func (vm *BotVM) creepSay(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	actorID, ok := vm.selfID(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	msg := optString(c, 1)
	vm.charge(chargeIntent)
	code := vm.world.QueueCreepAction(vm.UserID, engine.SayRequest{
		ActorID: actorID,
		Message: msg,
	})
	return pushCode(t, c, code)
}

// creepGetActiveBodyparts is Creep.getActiveBodyparts: parts of the type that still have
// hits, counted from the back of the body (damage strips parts from the front).
func (vm *BotVM) creepGetActiveBodyparts(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	typ, err := checkString(c, 1)
	if err != nil {
		return nil, err
	}
	body, ok := tblGet(self, "body").TryTable()
	if !ok {
		return c.PushingNext1(t.Runtime, rt.IntValue(0)), nil
	}
	count := 0
	for i := int(body.Len()); i >= 1; i-- {
		part, ok := tblGetInt(body, i).TryTable()
		if !ok {
			continue
		}
		if hits, _ := asInt(tblGet(part, "hits")); hits <= 0 {
			break
		}
		if s, _ := tblGet(part, "type").TryString(); s == typ {
			count++
		}
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(count))), nil
}

// creepSuicide is Creep.suicide.
func (vm *BotVM) creepSuicide(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := vm.selfID(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	vm.charge(chargeIntent)
	code := vm.world.QueueCreepAction(vm.UserID, engine.SuicideRequest{ActorID: id})
	return pushCode(t, c, code)
}

// creepCancelOrder is Creep.cancelOrder(methodName).
func (vm *BotVM) creepCancelOrder(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := extractTargetID(argAt(c, 0))
	name, okN := argAt(c, 1).TryString()
	if !ok || !okN || vm.world == nil || !vm.world.CancelCreepOrder(vm.UserID, id, name) {
		return pushCode(t, c, engine.ErrNotFound)
	}
	return pushCode(t, c, engine.OK)
}
