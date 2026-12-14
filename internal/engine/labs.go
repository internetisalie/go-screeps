package engine

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Lab actions, as StructureLab's methods (game/structures.js) name them.
const (
	LabRunReaction     = "runReaction"
	LabReverseReaction = "reverseReaction"
	LabBoostCreep      = "boostCreep"
	LabUnboostCreep    = "unboostCreep"
)

// LabAction is one of a lab's four methods: a reaction between Lab1 and Lab2, or a boost of
// Creep (BodyParts of its parts, all it can when 0).
type LabAction struct {
	Kind       string
	LabID      string
	Lab1, Lab2 string
	CreepID    string
	BodyParts  int
}

// QueueLabAction validates a lab method as game/structures.js does and queues it. A second
// call of the same method on a lab this tick replaces the first, as intents.set does.
func (w *World) QueueLabAction(user string, a LabAction) int {
	return w.queueActor(user, a.LabID, false, a.validate, func(p *pendingRequests) {
		for i, q := range p.labs {
			if q.LabID == a.LabID && q.Kind == a.Kind {
				p.labs[i] = a
				return
			}
		}
		p.labs = append(p.labs, a)
	})
}

func (a LabAction) validate(v actorContext) int {
	if v.actor.Type != StructureLab {
		return ErrInvalidTarget
	}
	switch a.Kind {
	case LabRunReaction, LabReverseReaction:
		return a.reactionCode(v)
	case LabBoostCreep:
		return a.boostCode(v)
	case LabUnboostCreep:
		return a.unboostCode(v)
	}
	return ErrInvalidArgs
}

// labMineralAmount is mineralAmount: everything a lab holds but energy.
func labMineralAmount(e *Entity) int { return e.UsedCapacity("") - e.Store[ResourceEnergy] }

// reagentLabCode is the check on each of runReaction's and reverseReaction's labs: another
// lab, ERR_INVALID_TARGET if not; within range 2, ERR_NOT_IN_RANGE if not.
func reagentLabCode(v actorContext, id string) (*Entity, int) {
	lab := v.w.getEntityLocked(id)
	if lab == nil || lab.Type != StructureLab || lab.ID == v.actor.ID {
		return nil, ErrInvalidTarget
	}
	return lab, OK
}

// reactionCode is runReaction's and reverseReaction's checks, in their order.
func (a LabAction) reactionCode(v actorContext) int {
	lab := v.actor
	if lab.CooldownTime > v.w.GameTime {
		return ErrTired
	}
	if !structureActive(v.room, lab) {
		return ErrRCLNotEnough
	}
	lab1, code := reagentLabCode(v, a.Lab1)
	if code != OK {
		return code
	}
	lab2, code := reagentLabCode(v, a.Lab2)
	if code != OK {
		return code
	}
	if !labInRange(lab, lab1) || !labInRange(lab, lab2) {
		return ErrNotInRange
	}
	if a.Kind == LabRunReaction {
		return runReactionCode(lab, lab1, lab2)
	}
	return reverseReactionCode(lab, lab1, lab2)
}

func labInRange(lab, other *Entity) bool {
	return lab.Room == other.Room && ChebyshevDist(lab.X, lab.Y, other.X, other.Y) <= 2
}

func runReactionCode(lab, lab1, lab2 *Entity) int {
	if labMineralAmount(lab) > LabMineralCapacity-LabReactionAmount {
		return ErrFull
	}
	if labMineralAmount(lab1) < LabReactionAmount || labMineralAmount(lab2) < LabReactionAmount {
		return ErrNotEnoughResources
	}
	product := Reactions[lab1.LabMineral()][lab2.LabMineral()]
	if product == "" || lab.LabMineral() != "" && lab.LabMineral() != product {
		return ErrInvalidArgs
	}
	return OK
}

func reverseReactionCode(lab, lab1, lab2 *Entity) int {
	if lab1.ID == lab2.ID {
		return ErrInvalidArgs
	}
	if lab.LabMineral() == "" || labMineralAmount(lab) < LabReactionAmount {
		return ErrNotEnoughResources
	}
	if _, ok := reverseVariant(lab.LabMineral(), lab1, lab2); !ok {
		return ErrInvalidArgs
	}
	if labMineralAmount(lab1)+LabReactionAmount > LabMineralCapacity || labMineralAmount(lab2)+LabReactionAmount > LabMineralCapacity {
		return ErrFull
	}
	return OK
}

// reverseVariant is the first pair of reagents of compound that lab1 and lab2 can take, each
// empty or holding its reagent already.
func reverseVariant(compound string, lab1, lab2 *Entity) ([2]string, bool) {
	m1, m2 := lab1.LabMineral(), lab2.LabMineral()
	for _, v := range ReactionVariants(compound) {
		if (m1 == "" || m1 == v[0]) && (m2 == "" || m2 == v[1]) {
			return v, true
		}
	}
	return [2]string{}, false
}

// boostableParts is the creep's parts not yet boosted that mineral boosts.
func boostableParts(creep *Entity, mineral string) []int {
	var parts []int
	for i, p := range creep.Body {
		if p.Boost == "" && ValidBoost(p.Type, mineral) {
			parts = append(parts, i)
		}
	}
	return parts
}

// boostCode is boostCreep's checks, in their order; it has no cooldown check.
func (a LabAction) boostCode(v actorContext) int {
	lab := v.actor
	if !structureActive(v.room, lab) {
		return ErrRCLNotEnough
	}
	creep := v.w.getEntityLocked(a.CreepID)
	if creep == nil || creep.Type != TypeCreep || creep.Spawning {
		return ErrInvalidTarget
	}
	if creep.Room != lab.Room || ChebyshevDist(lab.X, lab.Y, creep.X, creep.Y) > 1 {
		return ErrNotInRange
	}
	if lab.Store[ResourceEnergy] < LabBoostEnergy || labMineralAmount(lab) < LabBoostMineral {
		return ErrNotEnoughResources
	}
	n := len(boostableParts(creep, lab.LabMineral()))
	if n == 0 || a.BodyParts > n {
		return ErrNotFound
	}
	return OK
}

// unboostCode is unboostCreep's checks, in their order.
func (a LabAction) unboostCode(v actorContext) int {
	lab := v.actor
	creep := v.w.getEntityLocked(a.CreepID)
	if creep == nil || creep.Type != TypeCreep {
		return ErrInvalidTarget
	}
	if creep.User != v.userID {
		return ErrNotOwner
	}
	if !structureActive(v.room, lab) {
		return ErrRCLNotEnough
	}
	if lab.CooldownTime > v.w.GameTime {
		return ErrTired
	}
	if !creepBoosted(creep) {
		return ErrNotFound
	}
	if creep.Room != lab.Room || ChebyshevDist(lab.X, lab.Y, creep.X, creep.Y) > 1 {
		return ErrNotInRange
	}
	return OK
}

func creepBoosted(creep *Entity) bool {
	for _, p := range creep.Body {
		if p.Boost != "" {
			return true
		}
	}
	return false
}

// processLabs runs each lab's intents as labs/intents.js does: boostCreep, unboostCreep, then
// runReaction or else reverseReaction. The checks are the processor's, against the tick the
// bots saw.
func processLabs(w *World, actions []LabAction) {
	order := map[string]int{LabBoostCreep: 0, LabUnboostCreep: 1, LabRunReaction: 2, LabReverseReaction: 3}
	first := map[string]int{}
	for i, a := range actions {
		if _, ok := first[a.LabID]; !ok {
			first[a.LabID] = i
		}
	}
	sort.SliceStable(actions, func(i, j int) bool {
		if fi, fj := first[actions[i].LabID], first[actions[j].LabID]; fi != fj {
			return fi < fj
		}
		return order[actions[i].Kind] < order[actions[j].Kind]
	})
	reacted := map[string]bool{}
	botTime := w.GameTime - 1
	for _, a := range actions {
		lab := w.getEntityLocked(a.LabID)
		room := w.Rooms[lab.roomName()]
		if lab == nil || lab.Type != StructureLab || room == nil {
			continue
		}
		switch a.Kind {
		case LabBoostCreep:
			w.runBoost(room, lab, a)
		case LabUnboostCreep:
			unboostCreep(w, room, lab, a, botTime)
		case LabRunReaction, LabReverseReaction:
			if reacted[lab.ID] {
				continue
			}
			reacted[lab.ID] = true
			if a.Kind == LabRunReaction {
				if runReaction(w, room, lab, a, botTime) {
					w.noteLabs(lab.User, LabReactionAmount, 0)
					w.noteNewProduct(room, lab)
				}
			} else {
				reverseReaction(w, room, lab, a, botTime)
			}
		}
	}
}

// runBoost runs a lab's boostCreep, counts the parts and records the boost as an event.
func (w *World) runBoost(room *Room, lab *Entity, a LabAction) {
	mineral := lab.LabMineral()
	n := boostCreep(room, lab, a)
	w.noteLabs(lab.User, 0, n)
	if creep := room.Entities[a.CreepID]; n > 0 && creep != nil {
		w.noteFlow(room.Name, FlowBoost, mineral, endOf(lab), endOf(creep), n*LabBoostMineral)
		w.noteFlow(room.Name, FlowBoost, ResourceEnergy, endOf(lab), endOf(creep), n*LabBoostEnergy)
		w.recordEventLocked(room.Name, EventLab, fmt.Sprintf("%s boosted %s: %s with %s",
			w.userNameLocked(lab.User), creep.Name, boostedParts(mineral, n), mineral), creep)
	}
}

// EventLab is the world event kind of a lab starting a new product and of a creep boosted.
const EventLab = "lab"

// noteNewProduct records an event when lab's reaction made a product other than the last it
// made: a new step of a chain, not each reaction.
func (w *World) noteNewProduct(room *Room, lab *Entity) {
	product := lab.LabMineral()
	if product == "" || product == lab.LabProduct {
		return
	}
	lab.LabProduct = product
	msg := fmt.Sprintf("%s's lab began %s", w.userNameLocked(lab.User), product)
	if v := ReactionVariants(product); len(v) > 0 {
		a, b := v[0][0], v[0][1]
		if ia, ib := strings.Index(product, a), strings.Index(product, b); ib >= 0 && (ia < 0 || ib < ia) {
			a, b = b, a
		}
		msg += fmt.Sprintf(" from %s and %s", a, b)
	}
	w.recordEventLocked(room.Name, EventLab, msg, lab)
}

// boostedParts names the n parts a boost with mineral took, as "12 CARRY": a compound boosts one
// kind of part.
func boostedParts(mineral string, n int) string {
	var names []string
	for part, byRes := range Boosts {
		if byRes[mineral] != nil {
			names = append(names, strings.ToUpper(part))
		}
	}
	slices.Sort(names)
	return fmt.Sprintf("%d %s", n, strings.Join(names, "/"))
}

func (e *Entity) roomName() string {
	if e == nil {
		return ""
	}
	return e.Room
}

// reagentLab is a lab of room holding at least LabReactionAmount of a mineral within range 2
// of lab, as run-reaction.js wants each reagent lab, or nil.
func reagentLab(room *Room, lab *Entity, id string) *Entity {
	r := room.Entities[id]
	if r == nil || r.Type != StructureLab || r.LabMineral() == "" || r.Store[r.LabMineral()] < LabReactionAmount {
		return nil
	}
	if ChebyshevDist(lab.X, lab.Y, r.X, r.Y) > 2 {
		return nil
	}
	return r
}

// runReaction is labs/run-reaction.js: LabReactionAmount of each reagent makes as much of the
// product, and the lab cools down for the product's REACTION_TIME. It reports whether the lab
// reacted.
func runReaction(w *World, room *Room, lab *Entity, a LabAction, botTime int64) bool {
	if lab.CooldownTime > botTime {
		return false
	}
	lab1, lab2 := reagentLab(room, lab, a.Lab1), reagentLab(room, lab, a.Lab2)
	if lab1 == nil || lab2 == nil {
		return false
	}
	if lab.Store[lab.LabMineral()]+LabReactionAmount > LabMineralCapacity {
		return false
	}
	m1, m2 := lab1.LabMineral(), lab2.LabMineral()
	product := Reactions[m1][m2]
	if product == "" || lab.LabMineral() != "" && lab.LabMineral() != product {
		return false
	}
	lab.AddStore(product, LabReactionAmount)
	lab.CooldownTime = botTime + int64(ReactionTime[product])
	lab1.SubStore(m1, LabReactionAmount)
	lab2.SubStore(m2, LabReactionAmount)
	addCount(&lab.Made, product, LabReactionAmount)
	addCount(&lab.Used, m1, LabReactionAmount)
	addCount(&lab.Used, m2, LabReactionAmount)
	lab.SetActionPair(LabRunReaction, lab1.X, lab1.Y, lab2.X, lab2.Y)
	w.noteFlow(room.Name, FlowReact, m1, endOf(lab1), endOf(lab), LabReactionAmount)
	w.noteFlow(room.Name, FlowReact, m2, endOf(lab2), endOf(lab), LabReactionAmount)
	w.noteFlow(room.Name, FlowProduce, product, endOf(lab), endOf(lab), LabReactionAmount)
	return true
}

// productLab is a lab of room that can take LabReactionAmount more of its mineral, as
// reverse-reaction.js wants each lab it fills, or nil.
func productLab(room *Room, id string) *Entity {
	r := room.Entities[id]
	if r == nil || r.Type != StructureLab {
		return nil
	}
	if m := r.LabMineral(); m != "" && r.Store[m]+LabReactionAmount > r.StoreCapacityResource[m] {
		return nil
	}
	return r
}

// reverseReaction is labs/reverse-reaction.js: LabReactionAmount of the lab's compound splits
// into as much of each reagent, into lab1 and lab2, and the lab cools down for the compound's
// REACTION_TIME. Unlike runReaction, the processor does not check the range.
func reverseReaction(w *World, room *Room, lab *Entity, a LabAction, botTime int64) {
	if lab.CooldownTime > botTime || a.Lab1 == a.Lab2 {
		return
	}
	compound := lab.LabMineral()
	if lab.Store[compound] < LabReactionAmount {
		return
	}
	lab1, lab2 := productLab(room, a.Lab1), productLab(room, a.Lab2)
	if lab1 == nil || lab2 == nil {
		return
	}
	v, ok := reverseVariant(compound, lab1, lab2)
	if !ok {
		return
	}
	lab.SubStore(compound, LabReactionAmount)
	lab.CooldownTime = botTime + int64(ReactionTime[compound])
	lab1.AddStore(v[0], LabReactionAmount)
	lab2.AddStore(v[1], LabReactionAmount)
	lab.SetActionPair(LabReverseReaction, lab1.X, lab1.Y, lab2.X, lab2.Y)
	w.noteFlow(room.Name, FlowReact, compound, endOf(lab), endOf(lab), LabReactionAmount)
	w.noteFlow(room.Name, FlowProduce, v[0], endOf(lab), endOf(lab1), LabReactionAmount)
	w.noteFlow(room.Name, FlowProduce, v[1], endOf(lab), endOf(lab2), LabReactionAmount)
}

// boostCreep is labs/boost-creep.js: each part the lab's mineral boosts takes LabBoostMineral
// of it and LabBoostEnergy, TOUGH parts from the front and others from the back, while the lab
// has enough of both, up to BodyParts parts when that is set. It returns the parts boosted.
func boostCreep(room *Room, lab *Entity, a LabAction) int {
	mineral := lab.LabMineral()
	if mineral == "" || lab.Store[mineral] < LabBoostMineral || lab.Store[ResourceEnergy] < LabBoostEnergy {
		return 0
	}
	creep := room.Entities[a.CreepID]
	if creep == nil || creep.Type != TypeCreep || creep.Spawning || ChebyshevDist(lab.X, lab.Y, creep.X, creep.Y) > 1 {
		return 0
	}
	parts := boostOrder(creep, mineral, a.BodyParts)
	if len(parts) == 0 {
		return 0
	}
	n := 0
	for _, i := range parts {
		if lab.Store[mineral] < LabBoostMineral || lab.Store[ResourceEnergy] < LabBoostEnergy {
			break
		}
		creep.Body[i].Boost = mineral
		lab.SubStore(mineral, LabBoostMineral)
		lab.SubStore(ResourceEnergy, LabBoostEnergy)
		n++
	}
	creep.recalcBody()
	creep.SetAction("healed", lab.X, lab.Y)
	return n
}

// boostOrder is the parts boostCreep boosts, in order: those mineral boosts, TOUGH parts from
// the front and others from the back, the first count of them when count is set.
func boostOrder(creep *Entity, mineral string, count int) []int {
	parts := boostableParts(creep, mineral)
	if len(parts) > 0 && creep.Body[parts[0]].Type != PartTough {
		slices.Reverse(parts)
	}
	if count > 0 && count < len(parts) {
		parts = parts[:count]
	}
	return parts
}

// unboostCreep is labs/unboost-creep.js: every boost comes off the creep, LabUnboostMineral of
// each compound per part drops at its feet, and the lab cools down for the reactions those
// compounds took, LabUnboostMineral/LabReactionAmount times over per part.
func unboostCreep(w *World, room *Room, lab *Entity, a LabAction, botTime int64) {
	if lab.CooldownTime > botTime {
		return
	}
	creep := room.Entities[a.CreepID]
	if creep == nil || creep.Type != TypeCreep || creep.User != lab.User || !structureActive(room, lab) ||
		ChebyshevDist(lab.X, lab.Y, creep.X, creep.Y) > 1 {
		return
	}
	boosted := map[string]int{}
	for i, p := range creep.Body {
		if p.Boost != "" {
			boosted[p.Boost]++
			creep.Body[i].Boost = ""
		}
	}
	if len(boosted) == 0 {
		return
	}
	creep.recalcBody()
	compounds := make([]string, 0, len(boosted))
	for c := range boosted {
		compounds = append(compounds, c)
	}
	sort.Strings(compounds)
	cooldown := 0
	for _, c := range compounds {
		n := boosted[c]
		dropResource(w, room, creep.X, creep.Y, ResourceEnergy, n*LabUnboostEnergy)
		dropResource(w, room, creep.X, creep.Y, c, n*LabUnboostMineral)
		cooldown += n * TotalReactionTime(c) * LabUnboostMineral / LabReactionAmount
	}
	if cooldown > 0 {
		lab.CooldownTime = botTime + int64(cooldown)
	}
}
