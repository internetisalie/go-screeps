package engine

import (
	"fmt"
	"math"
	"sort"
)

// coreBodySpec is a stronghold creep body paired with per-part boosts (stronghold/creeps.js).
type coreBodySpec struct {
	parts  []string
	boosts []string
}

func makeCoreBody(segments ...bodySegment) coreBodySpec {
	var spec coreBodySpec
	for _, s := range segments {
		for range s.count {
			spec.parts = append(spec.parts, s.part)
			spec.boosts = append(spec.boosts, s.boost)
		}
	}
	return spec
}

type bodySegment struct {
	part  string
	count int
	boost string
}

var strongholdBodies = map[string]coreBodySpec{
	"fortifier": makeCoreBody(
		bodySegment{PartWork, 15, "XLH2O"},
		bodySegment{PartCarry, 15, ""},
		bodySegment{PartMove, 15, ""},
	),
	"weakDefender": makeCoreBody(
		bodySegment{PartAttack, 15, ""},
		bodySegment{PartMove, 15, ""},
	),
	"fullDefender": makeCoreBody(
		bodySegment{PartAttack, 25, ""},
		bodySegment{PartMove, 25, ""},
	),
	"boostedDefender": makeCoreBody(
		bodySegment{PartAttack, 25, "UH2O"},
		bodySegment{PartMove, 25, ""},
	),
	"boostedRanger": makeCoreBody(
		bodySegment{PartRangedAttack, 25, "KHO2"},
		bodySegment{PartMove, 25, ""},
	),
	"fullBoostedMelee": makeCoreBody(
		bodySegment{PartAttack, 44, "XUH2O"},
		bodySegment{PartMove, 6, "XZHO2"},
	),
	"fullBoostedRanger": makeCoreBody(
		bodySegment{PartRangedAttack, 44, "XKHO2"},
		bodySegment{PartMove, 6, "XZHO2"},
	),
}

var strongholdCreepBehaviors = map[string]func(ctx *strongholdContext, creep Entity){
	"simple-melee": simpleMelee,
	"fortifier":    fortifierCreep,
	"coordinated":  coordinatedDefender,
}

func runBunker4(ctx *strongholdContext) {
	ctx.handleController()
	_ = ctx.refillTowers() || ctx.refillCreeps()

	if ctx.core.Core != nil && len(ctx.core.Core.Population) == 0 {
		deck := []CorePopulationEntry{{Body: "fortifier", Behavior: "fortifier"}}
		for range 4 {
			deck = append(deck, CorePopulationEntry{Body: "boostedDefender", Behavior: "coordinated"})
		}
		for range 3 {
			deck = append(deck, CorePopulationEntry{Body: "boostedRanger", Behavior: "coordinated"})
		}
		ctx.core.Core.Population = shufflePopulation(ctx.rnd, deck)[:4]
	}

	ctx.spots = ctx.assignDefenders()
	if ctx.core.Core != nil {
		ctx.maintainNamedPopulation(ctx.core.Core.Population)
	}
	ctx.towersMaintenance()
	ctx.focusMax()
}

func runBunker5(ctx *strongholdContext) {
	ctx.handleController()
	_ = ctx.refillTowers() || ctx.refillCreeps()

	if ctx.core.Core != nil && len(ctx.core.Core.Population) == 0 {
		deck := []CorePopulationEntry{{Body: "fortifier", Behavior: "fortifier"}}
		for range 7 {
			deck = append(deck, CorePopulationEntry{Body: "fullBoostedMelee", Behavior: "coordinated"})
		}
		for range 9 {
			deck = append(deck, CorePopulationEntry{Body: "fullBoostedRanger", Behavior: "coordinated"})
		}
		shuffled := shufflePopulation(ctx.rnd, deck)
		pop := make([]CorePopulationEntry, 0, 9)
		pop = append(pop, CorePopulationEntry{Body: "fortifier", Behavior: "fortifier"})
		pop = append(pop, shuffled[:8]...)
		ctx.core.Core.Population = pop
	}

	ctx.spots = ctx.assignDefenders()
	if ctx.core.Core != nil {
		ctx.maintainNamedPopulation(ctx.core.Core.Population)
	}
	ctx.towersMaintenance()
	ctx.focusMax()
}

func shufflePopulation(rnd *strongholdRandom, in []CorePopulationEntry) []CorePopulationEntry {
	out := make([]CorePopulationEntry, len(in))
	for i, item := range in {
		r := int(rnd.next() * float64(i+1))
		if r != i {
			out[i] = out[r]
		}
		out[r] = item
	}
	return out
}

// maintainNamedPopulation runs each persistent population slot's behaviour and orders the first
// missing defender (with boosts).
func (ctx *strongholdContext) maintainNamedPopulation(pop []CorePopulationEntry) {
	for i, p := range pop {
		name := fmt.Sprintf("defender%d", i)
		found := false
		for _, d := range ctx.defenders {
			if d.Name == name {
				if fn := strongholdCreepBehaviors[p.Behavior]; fn != nil {
					fn(ctx, d)
				}
				found = true
				break
			}
		}
		if !found && ctx.core.SpawningInfo == nil && !ctx.spawning {
			spec := strongholdBodies[p.Body]
			ctx.coreDo("createCreep", CoreCreateCreepRequest{
				CoreID: ctx.core.ID,
				Name:   name,
				Body:   spec.parts,
				Boosts: spec.boosts,
			})
			ctx.spawning = true
		}
	}
}

func (ctx *strongholdContext) hasRampartAt(x, y int) bool {
	for _, r := range ctx.ramparts {
		if r.X == x && r.Y == y {
			return true
		}
	}
	return false
}

// towersMaintenance is stronghold.js towersMaintenance: spends one tower to heal a damaged
// defender under a rampart, or else to repair a damaged road under a rampart.
func (ctx *strongholdContext) towersMaintenance() {
	if len(ctx.towers) == 0 || (len(ctx.damagedDefenders) == 0 && len(ctx.damagedRoads) == 0) {
		return
	}
	for _, d := range ctx.damagedDefenders {
		if ctx.hasRampartAt(d.X, d.Y) {
			t := ctx.towers[0]
			ctx.towerDo(t.ID, "heal", TowerHealRequest{ActorID: t.ID, TargetID: d.ID})
			ctx.towers = ctx.towers[1:]
			return
		}
	}
	for _, r := range ctx.damagedRoads {
		if ctx.hasRampartAt(r.X, r.Y) {
			t := ctx.towers[0]
			ctx.towerDo(t.ID, "repair", TowerRepairRequest{ActorID: t.ID, TargetID: r.ID})
			ctx.towers = ctx.towers[1:]
			return
		}
	}
}

// focusMax is stronghold.js focusMax: turns every active tower and every defender in reach on
// the hostile that takes the highest combined damage this tick.
func (ctx *strongholdContext) focusMax() {
	if len(ctx.hostiles) == 0 {
		return
	}
	var activeTowers []Entity
	for _, t := range ctx.towers {
		if t.UsedCapacity(ResourceEnergy) >= TowerEnergyCost {
			activeTowers = append(activeTowers, t)
		}
	}
	target := ctx.hostiles[0]
	bestDmg := ctx.potentialDamage(target, activeTowers)
	for _, h := range ctx.hostiles[1:] {
		if dmg := ctx.potentialDamage(h, activeTowers); dmg > bestDmg {
			bestDmg = dmg
			target = h
		}
	}
	for _, d := range ctx.defenders {
		if ChebyshevDist(d.X, d.Y, target.X, target.Y) == 1 && hasPart(&d, PartAttack) {
			ctx.creepDo(d.ID, "attack", AttackRequest{ActorID: d.ID, TargetID: target.ID})
		}
	}
	for _, d := range ctx.defenders {
		r := ChebyshevDist(d.X, d.Y, target.X, target.Y)
		if r > 3 || !hasPart(&d, PartRangedAttack) {
			continue
		}
		if r == 1 {
			ctx.creepDo(d.ID, "rangedMassAttack", RangedMassAttackRequest{ActorID: d.ID})
		} else {
			ctx.creepDo(d.ID, "rangedAttack", RangedAttackRequest{ActorID: d.ID, TargetID: target.ID})
		}
	}
	for _, t := range activeTowers {
		ctx.towerDo(t.ID, "attack", TowerAttackRequest{ActorID: t.ID, TargetID: target.ID})
	}
}

func (ctx *strongholdContext) potentialDamage(h Entity, activeTowers []Entity) float64 {
	dmg := 0.0
	for _, t := range activeTowers {
		dmg += math.Floor(towerFalloffPower(TowerPowerAttack, ChebyshevDist(h.X, h.Y, t.X, t.Y)))
	}
	for _, d := range ctx.defenders {
		dist := ChebyshevDist(d.X, d.Y, h.X, h.Y)
		if dist <= 3 && hasPart(&d, PartRangedAttack) {
			dmg += CalcBodyEffectiveness(d.Body, PartRangedAttack, "rangedAttack", RangedAttackPower)
		}
		if dist <= 1 && hasPart(&d, PartAttack) {
			dmg += CalcBodyEffectiveness(d.Body, PartAttack, "attack", AttackPower)
		}
	}
	return dmg
}

func towerFalloffPower(basePower, dist int) float64 {
	if dist <= TowerOptimalRange {
		return float64(basePower)
	}
	if dist > TowerFalloffRange {
		dist = TowerFalloffRange
	}
	return float64(basePower) * (1.0 - TowerFalloff*float64(dist-TowerOptimalRange)/float64(TowerFalloffRange-TowerOptimalRange))
}

func (ctx *strongholdContext) rampartsInRange(maxDist int, exclude map[int]bool) ([]Entity, map[int]bool) {
	seen := map[int]bool{}
	var out []Entity
	for _, h := range ctx.hostiles {
		for _, r := range ctx.ramparts {
			k := 50*r.X + r.Y
			if ChebyshevDist(h.X, h.Y, r.X, r.Y) <= maxDist && !exclude[k] && !seen[k] {
				seen[k] = true
				out = append(out, r)
			}
		}
	}
	return out, seen
}

// assignDefenders is stronghold.js assignDefenders: distributes melee defenders across
// ramparts within range 1 of hostiles, and ranged defenders across remaining ramparts within 3.
func (ctx *strongholdContext) assignDefenders() map[int]string {
	meleeSpots, meleeSet := ctx.rampartsInRange(1, nil)
	rangerSpots, _ := ctx.rampartsInRange(3, meleeSet)
	var melees, rangers []string
	for _, d := range ctx.defenders {
		if hasPart(&d, PartAttack) {
			melees = append(melees, d.ID)
		}
		if hasPart(&d, PartRangedAttack) {
			rangers = append(rangers, d.ID)
		}
	}
	spots := map[int]string{}
	for k, id := range distributeSpots(meleeSpots, melees) {
		spots[k] = id
	}
	for k, id := range distributeSpots(rangerSpots, rangers) {
		spots[k] = id
	}
	return spots
}

// distributeSpots is defence.js distribute: spreads agents evenly across candidate rampart tiles.
func distributeSpots(positions []Entity, agents []string) map[int]string {
	if len(agents) == 0 || len(positions) == 0 {
		return nil
	}
	if len(agents) > len(positions) {
		agents = agents[:len(positions)]
	}
	type weightedPos struct {
		pos    Entity
		weight int
	}
	weights := make([]weightedPos, len(positions))
	for i, p := range positions {
		weights[i] = weightedPos{pos: p, weight: 100}
	}
	result := make(map[int]string, len(agents))
	for _, agent := range agents {
		bestIdx := 0
		for i := 1; i < len(weights); i++ {
			if weights[i].weight > weights[bestIdx].weight {
				bestIdx = i
			}
		}
		place := weights[bestIdx].pos
		weights = append(weights[:bestIdx], weights[bestIdx+1:]...)
		result[50*place.X+place.Y] = agent
		rem := len(weights)
		for i := range weights {
			d := ChebyshevDist(weights[i].pos.X, weights[i].pos.Y, place.X, place.Y)
			if pen := rem - d; pen > 0 {
				weights[i].weight -= pen
			}
		}
	}
	return result
}

// coordinatedDefender is stronghold/creeps.js coordinated: moves assigned defenders to their
// rampart spots, and moves unassigned idle defenders out of range 1 of a spawning core.
func coordinatedDefender(ctx *strongholdContext, _ Entity) {
	assigned := map[string]bool{}
	keys := make([]int, 0, len(ctx.spots))
	for k := range ctx.spots {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	opts := NPCPathOpts{CostCallback: ctx.safeMatrix}
	for _, k := range keys {
		id := ctx.spots[k]
		assigned[id] = true
		creep, ok := ctx.v.Object(id)
		if !ok || 50*creep.X+creep.Y == k {
			continue
		}
		ctx.walkToRange(creep, k/50, k%50, 0, opts)
	}
	if ctx.core.SpawningInfo == nil {
		return
	}
	for _, d := range ctx.defenders {
		if assigned[d.ID] || ChebyshevDist(d.X, d.Y, ctx.core.X, ctx.core.Y) != 1 {
			continue
		}
		res := ctx.v.FindPath(d.X, d.Y, []Goal{{X: ctx.core.X, Y: ctx.core.Y, Range: 2}}, NPCPathOpts{
			Flee:         true,
			CostCallback: ctx.safeMatrix,
		})
		if len(res.Path) > 0 {
			ctx.creepMove(d.ID, DirectionTo(d.X, d.Y, res.Path[0].X, res.Path[0].Y))
			return
		}
	}
}

// fortifierCreep is stronghold/creeps.js fortifier: repairs stronghold ramparts below HitsTarget.
func fortifierCreep(ctx *strongholdContext, creep Entity) {
	if creep.UsedCapacity(ResourceEnergy) <= 0 || len(ctx.ramparts) == 0 {
		return
	}
	var repairRamparts []Entity
	for _, r := range ctx.ramparts {
		if r.HitsTarget > 0 && r.Hits < r.HitsTarget {
			repairRamparts = append(repairRamparts, r)
		}
	}
	if len(repairRamparts) == 0 {
		return
	}
	target := repairRamparts[0]
	if ChebyshevDist(creep.X, creep.Y, target.X, target.Y) <= 3 {
		ctx.creepDo(creep.ID, "repair", RepairRequest{ActorID: creep.ID, TargetID: target.ID})
		return
	}
	ctx.walkToRange(creep, target.X, target.Y, 3, NPCPathOpts{CostCallback: ctx.safeMatrix})
	for _, r := range repairRamparts {
		if ChebyshevDist(creep.X, creep.Y, r.X, r.Y) <= 3 {
			ctx.creepDo(creep.ID, "repair", RepairRequest{ActorID: creep.ID, TargetID: r.ID})
			return
		}
	}
}
