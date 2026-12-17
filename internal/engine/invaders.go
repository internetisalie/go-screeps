package engine

import (
	"math"
	"slices"
	"sort"
	"strconv"
)

// Invaders: the AI from processor/intents/creeps/invaders/*.js, run as the NPCController for
// user 2, and the raids backend/lib/cronjobs.js genInvaders sends.

// invaderAI is creeps/invaders/pretick.js and the files it calls.
type invaderAI struct{}

func (invaderAI) User() string { return InvaderUserID }

// invaderContext is pretick.js's context: the room's creeps sorted into the lists the AI uses.
type invaderContext struct {
	v              *NPCView
	invaders       []Entity // this user's creeps
	healers        []Entity // invaders with an active HEAL part
	hostiles       []Entity // everyone else's but the keepers'
	fortifications []Entity // ramparts and walls
	controller     *Entity
	spawns         []Entity
	intents        map[actionKind]CreepAction
	move           int
}

func (invaderAI) Tick(v *NPCView) {
	ctx := invaderContext{v: v}
	for _, o := range v.Objects() {
		switch o.Type {
		case TypeCreep, TypePowerCreep: // invaders/pretick.js counts power creeps among the hostiles
			if o.Spawning {
				continue
			}
			if o.User == v.User() {
				ctx.invaders = append(ctx.invaders, o)
				if HasActiveBodyparts(o, PartHeal) {
					ctx.healers = append(ctx.healers, o)
				}
			} else if o.User != KeeperUserID {
				ctx.hostiles = append(ctx.hostiles, o)
			}
		case StructureRampart, StructureWall:
			ctx.fortifications = append(ctx.fortifications, o)
		case StructureController:
			c := o
			ctx.controller = &c
		case StructureSpawn:
			ctx.spawns = append(ctx.spawns, o)
		}
	}
	for _, c := range v.Creeps() {
		ctx.intents, ctx.move = map[actionKind]CreepAction{}, 0
		if slices.ContainsFunc(c.Body, func(p BodyPart) bool { return p.Type == PartHeal }) {
			ctx.heal(c)
		} else {
			ctx.attack(c)
		}
		ctx.shootAtWill(c)
		ctx.issue(c)
	}
}

// set is intents.set: a later intent of a kind replaces the earlier one.
func (ctx *invaderContext) set(a CreepAction) { ctx.intents[a.key().kind] = a }

// issue queues the creep's intents. Those the processor would refuse are refused here, as
// there, without bringing back an intent they replaced.
func (ctx *invaderContext) issue(c Entity) {
	kinds := make([]actionKind, 0, len(ctx.intents))
	for k := range ctx.intents {
		kinds = append(kinds, k)
	}
	slices.Sort(kinds)
	for _, k := range kinds {
		ctx.v.Do(ctx.intents[k])
	}
	if ctx.move != 0 {
		ctx.v.Move(c.ID, ctx.move)
	}
}

func dist(a, b Entity) int { return ChebyshevDist(a.X, a.Y, b.X, b.Y) }

// flee is invaders/flee.js: step away from hostiles closer than rng, if there is a way.
func (ctx *invaderContext) flee(c Entity, rng int) bool {
	var near []Entity
	for _, h := range ctx.hostiles {
		if dist(c, h) < rng {
			near = append(near, h)
		}
	}
	if len(near) == 0 {
		return false
	}
	if dir := ctx.v.Flee(c, near, rng); dir != 0 {
		ctx.move = dir
		return true
	}
	return false
}

// moveTo sets a move toward target and reports whether there was a step to take.
func (ctx *invaderContext) moveTo(c, target Entity, opts NPCMoveOpts) bool {
	dir := ctx.v.MoveTo(c.ID, target.X, target.Y, opts)
	if dir != 0 {
		ctx.move = dir
	}
	return dir != 0
}

// attack is invaders/findAttack.js.
func (ctx *invaderContext) attack(c Entity) {
	v := ctx.v
	haveAttack := HasActiveBodyparts(c, PartAttack)
	if !haveAttack && HasActiveBodyparts(c, PartRangedAttack) && ctx.flee(c, 3) {
		return
	}

	var target *Entity
	if 2*c.Hits < c.HitsMax && len(ctx.healers) > 0 && !haveAttack {
		opts := NPCPathOpts{IgnoreRoads: true}
		if t, ok := v.FindClosestByPath(c.X, c.Y, ctx.healers, opts); ok && ctx.moveTo(c, t, NPCMoveOpts{NPCPathOpts: opts}) {
			target = &t
		}
	}
	if haveAttack {
		ctx.hitAdjacent(c)
	}
	if target == nil {
		target = ctx.findHostile(c, haveAttack)
	}
	if target == nil {
		ctx.headForSpawn(c)
		return
	}

	ctx.set(AttackRequest{ActorID: c.ID, TargetID: target.ID})
	ctx.breakThrough(c, haveAttack)
}

// hitAdjacent attacks the first hostile next to c.
func (ctx *invaderContext) hitAdjacent(c Entity) {
	for _, h := range ctx.hostiles {
		if dist(c, h) <= 1 {
			ctx.set(AttackRequest{ActorID: c.ID, TargetID: h.ID})
			return
		}
	}
}

// findHostile is findAttack.js's search for a hostile: by path ignoring creeps, then through
// fortifications, then through any destructible structure; it closes in on the one found
// unless, without ATTACK, it is already in range 3.
func (ctx *invaderContext) findHostile(c Entity, haveAttack bool) *Entity {
	ignoreFortifications := func(cm *CostMatrix) {
		for _, f := range ctx.fortifications {
			cm.Set(f.X, f.Y, 0)
		}
	}
	for _, opts := range []NPCPathOpts{
		{IgnoreRoads: true, IgnoreCreeps: true},
		{IgnoreRoads: true, CostCallback: ignoreFortifications},
		{IgnoreRoads: true, IgnoreDestructibleStructures: true},
	} {
		if t, ok := ctx.v.FindClosestByPath(c.X, c.Y, ctx.hostiles, opts); ok {
			if haveAttack || dist(c, t) > 3 {
				ctx.moveTo(c, t, NPCMoveOpts{NPCPathOpts: opts})
			}
			return &t
		}
	}
	return nil
}

// headForSpawn is findAttack.js with no hostile to go for: walk at a spawn no path reaches,
// or, when every spawn is reachable and someone owns the room, suicide.
func (ctx *invaderContext) headForSpawn(c Entity) {
	var unreachable []Entity
	for _, s := range ctx.spawns {
		if !ctx.reaches(c, s) {
			unreachable = append(unreachable, s)
		}
	}
	if len(unreachable) == 0 && ctx.controller != nil && ctx.controller.User != "" {
		ctx.set(SuicideRequest{ActorID: c.ID})
		return
	}
	if len(unreachable) > 0 {
		ctx.moveTo(c, unreachable[0], NPCMoveOpts{NPCPathOpts: NPCPathOpts{IgnoreRoads: true, IgnoreDestructibleStructures: true}})
	}
}

// reaches is findAttack.js checkPath: whether a path to target's tile gets there. fake-runtime
// findPath, given a bare position, counts a path that ends beside it as arriving.
func (ctx *invaderContext) reaches(c, target Entity) bool {
	res := ctx.v.FindPath(c.X, c.Y, []Goal{{X: target.X, Y: target.Y}}, NPCPathOpts{})
	if n := len(res.Path); n > 0 {
		last := res.Path[n-1]
		return ChebyshevDist(last.X, last.Y, target.X, target.Y) <= 1
	}
	return dist(c, target) == 1
}

// breakThrough is the end of findAttack.js: a creep that can hit structures goes for the
// owned structure, other than a spawn, on the next tile of its path.
func (ctx *invaderContext) breakThrough(c Entity, haveAttack bool) {
	haveWork := HasActiveBodyparts(c, PartWork)
	if !haveAttack && !haveWork {
		return
	}
	mem := ctx.v.Memory(c.ID)
	if mem.Move == nil || len(mem.Move.Path) == 0 {
		return
	}
	x, y := mem.Move.Path[0]%RoomSize, mem.Move.Path[0]/RoomSize
	for _, o := range ctx.v.Objects() {
		if _, ok := ControllerStructures[o.Type]; !ok || o.Type == StructureSpawn || o.X != x || o.Y != y {
			continue
		}
		if HasActiveBodyparts(c, PartRangedAttack) {
			ctx.set(RangedAttackRequest{ActorID: c.ID, TargetID: o.ID})
		}
		if haveWork {
			ctx.set(DismantleRequest{ActorID: c.ID, TargetID: o.ID})
		} else {
			ctx.set(AttackRequest{ActorID: c.ID, TargetID: o.ID})
		}
		return
	}
}

// heal is invaders/healer.js.
func (ctx *invaderContext) heal(c Entity) {
	v := ctx.v
	ctx.healNearby(c)
	others := func(keep func(Entity) bool) []Entity {
		var out []Entity
		for _, i := range ctx.invaders {
			if keep(i) {
				out = append(out, i)
			}
		}
		return out
	}

	if 2*c.Hits < c.HitsMax {
		if !ctx.flee(c, 4) {
			mates := others(func(i Entity) bool { return i.ID != c.ID && HasActiveBodyparts(i, PartHeal) })
			if t, ok := v.FindClosestByPath(c.X, c.Y, mates, NPCPathOpts{}); ok {
				ctx.moveTo(c, t, NPCMoveOpts{Range: 1})
			}
		}
		return
	}

	t, ok := v.FindClosestByPath(c.X, c.Y, others(func(i Entity) bool { return i.Hits < i.HitsMax }), NPCPathOpts{})
	if !ok {
		if ctx.flee(c, 4) {
			return
		}
		t, ok = v.FindClosestByPath(c.X, c.Y, others(func(i Entity) bool { return i.ID != c.ID && !HasActiveBodyparts(i, PartHeal) }), NPCPathOpts{})
	}
	if !ok {
		ctx.set(SuicideRequest{ActorID: c.ID})
		return
	}
	if dist(c, t) <= 1 {
		ctx.move = DirectionTo(c.X, c.Y, t.X, t.Y)
	} else {
		ctx.moveTo(c, t, NPCMoveOpts{Range: 1})
	}
}

// healNearby heals the most damaged invader within range 3, the first of them on a tie.
func (ctx *invaderContext) healNearby(c Entity) {
	var targets []Entity
	for _, i := range ctx.invaders {
		if dist(i, c) <= 3 {
			targets = append(targets, i)
		}
	}
	if len(targets) == 0 {
		return
	}
	sort.SliceStable(targets, func(a, b int) bool {
		return targets[a].HitsMax-targets[a].Hits > targets[b].HitsMax-targets[b].Hits
	})
	if t := targets[0]; dist(c, t) <= 1 {
		ctx.set(HealRequest{ActorID: c.ID, TargetID: t.ID})
	} else {
		ctx.set(RangedHealRequest{ActorID: c.ID, TargetID: t.ID})
	}
}

// shootAtWill is invaders/shootAtWill.js: a ranged attack on the weakest hostile in range.
func (ctx *invaderContext) shootAtWill(c Entity) {
	if !HasActiveBodyparts(c, PartRangedAttack) {
		return
	}
	var target *Entity
	for i, h := range ctx.hostiles {
		if dist(c, h) <= 3 && (target == nil || h.Hits < target.Hits) {
			target = &ctx.hostiles[i]
		}
	}
	if target != nil {
		ctx.set(RangedAttackRequest{ActorID: c.ID, TargetID: target.ID})
	}
}

// Raids (cronjobs.js genInvaders).
const (
	// InvadersEnergyGoal is INVADERS_ENERGY_GOAL: energy harvested in a room between raids.
	InvadersEnergyGoal = 100000
	// InvaderRaidInterval is how often, in ticks, rooms are checked for a raid. The reference
	// checks every 5 minutes of wall time, 300 ticks at the private server's default 1s tick.
	InvaderRaidInterval = 300
	invaderLifeTime     = 1500
)

var invaderBodies = map[string][]string{
	"bigHealer":   repeatParts(PartMove, 24, PartHeal, 25, PartMove, 1),
	"bigRanged":   repeatParts(PartTough, 6, PartMove, 24, PartRangedAttack, 18, PartWork, 1, PartMove, 1),
	"bigMelee":    repeatParts(PartTough, 16, PartMove, 24, PartRangedAttack, 3, PartWork, 4, PartAttack, 2, PartMove, 1),
	"smallHealer": repeatParts(PartMove, 4, PartHeal, 5, PartMove, 1),
	"smallRanged": repeatParts(PartTough, 2, PartMove, 4, PartRangedAttack, 3, PartMove, 1),
	"smallMelee":  repeatParts(PartTough, 2, PartMove, 4, PartRangedAttack, 1, PartWork, 1, PartAttack, 1, PartMove, 1),
}

// invaderBoosts are the compounds a boosted raid's parts carry, outside and inside a sector's
// centre.
var invaderBoosts = map[string][2]string{
	PartHeal:         {"LO", "XLHO2"},
	PartRangedAttack: {"KO", "XKHO2"},
	PartWork:         {"ZH", "XZH2O"},
	PartAttack:       {"UH", "XUH2O"},
	PartTough:        {"GO", "XGHO2"},
}

// repeatParts expands (part, count) pairs into a body.
func repeatParts(pairs ...any) []string {
	var out []string
	for i := 0; i < len(pairs); i += 2 {
		for range pairs[i+1].(int) {
			out = append(out, pairs[i].(string))
		}
	}
	return out
}

// SetInvaders turns invader raids on or off for this world.
func (w *World) SetInvaders(on bool) {
	w.mu.Lock()
	w.Invaders = on
	w.mu.Unlock()
}

// isSectorCenter is utils.isCenter: the 3x3 rooms around a sector's centre.
func isSectorCenter(wx, wy int) bool {
	in := func(c int) bool {
		if c < 0 {
			c = -c - 1
		}
		return c%10 >= 4 && c%10 <= 6
	}
	return in(wx) && in(wy)
}

// invaderRandom is the raid's Math.random: the nth draw for this room's raid at this tick.
type invaderRandom struct {
	room string
	tick int64
	n    int
}

func (r *invaderRandom) next() float64 {
	r.n++
	return mineralRandom("invaders:"+r.room, r.tick, r.n)
}

// genInvadersLocked is genInvaders: every InvaderRaidInterval ticks, a room with no invaders
// whose sources have given up its goal of energy since the last raid gets one. When
// Strongholds are enabled, a raid also requires a deployed invader core of level > 0 in the
// room's sector (matching backend/lib/cronjobs.js genInvaders). w.mu is held for writing.
func (w *World) genInvadersLocked(roomNames []string) {
	if !w.Invaders || w.GameTime%InvaderRaidInterval != 0 {
		return
	}
	for _, name := range roomNames {
		if w.Strongholds && !w.sectorHasActiveCore(name) {
			continue
		}
		w.maybeRaid(w.Rooms[name])
	}
}

// raidState is what genInvaders reads of a room: whether invaders are already there, the
// energy its sources have given since the last raid, and its controller.
func raidState(room *Room) (invaded bool, harvested int, ctrl *Entity) {
	for _, e := range room.Entities {
		switch {
		case e.Type == TypeCreep && e.User == InvaderUserID:
			invaded = true
		case e.Type == TypeSource:
			harvested += e.InvaderHarvested
		case e.Type == StructureController:
			ctrl = e
		}
	}
	return invaded, harvested, ctrl
}

func (w *World) maybeRaid(room *Room) {
	invaded, harvested, ctrl := raidState(room)
	if invaded {
		return
	}
	goal := room.InvaderGoal
	if goal == 0 {
		goal = InvadersEnergyGoal
	}
	if goal != 1 && harvested < goal {
		return
	}
	exits, squares := w.raidExits(room)
	if len(exits) == 0 {
		return
	}
	rnd := &invaderRandom{room: room.Name, tick: w.GameTime}
	exit := exits[int(rnd.next()*float64(len(exits)))]
	level := 0
	if ctrl != nil && ctrl.User != "" {
		level = ctrl.Level
	}
	w.createRaid(room, level, squares[exit], rnd)

	room.InvaderGoal = nextInvaderGoal(rnd)
	for _, e := range room.Entities {
		if e.Type == TypeSource {
			e.InvaderHarvested = 0
		}
	}
}

// nextInvaderGoal is the energy to harvest before the next raid: 70% to 130% of the default,
// and one time in ten doubled, or 0 (Math.floor(0.5)), which falls back to the default.
func nextInvaderGoal(rnd *invaderRandom) int {
	goal := int(math.Floor(InvadersEnergyGoal * (rnd.next()*0.6 + 0.7)))
	if rnd.next() < 0.1 {
		if rnd.next() > 0.5 {
			return goal * 2
		}
		return 0
	}
	return goal
}

// raidExits are the room's open edges, in the order genInvaders finds them, less those
// toward a neighbour someone owns or reserves; and each edge's open tiles.
func (w *World) raidExits(room *Room) ([]int, map[int][][2]int) {
	order, squares := edgeSquares(room)
	wx, wy, ok := ParseRoomCoords(room.Name)
	if !ok {
		return nil, nil
	}
	exits := order[:0]
	for _, exit := range order {
		if !w.neighbourClaimed(FormatRoomCoords(wx+DirDX[exit], wy+DirDY[exit])) {
			exits = append(exits, exit)
		}
	}
	return exits, squares
}

// edgeSquares are the room's open edges, in the order genInvaders finds them,
// and each edge's open tiles.
func edgeSquares(room *Room) ([]int, map[int][][2]int) {
	squares := map[int][][2]int{}
	var order []int
	add := func(exit, x, y int) {
		if room.TerrainAt(x, y) == TerrainMaskWall {
			return
		}
		if _, ok := squares[exit]; !ok {
			order = append(order, exit)
		}
		squares[exit] = append(squares[exit], [2]int{x, y})
	}
	for i := range RoomSize - 1 {
		add(Top, i, 0)
		add(Bottom, i, RoomSize-1)
		add(Left, 0, i)
		add(Right, RoomSize-1, i)
	}
	return order, squares
}

func (w *World) neighbourClaimed(name string) bool {
	if r := w.Rooms[name]; r != nil {
		for _, e := range r.Entities {
			if e.Type == StructureController && (e.User != "" || e.ReservationUser != "") {
				return true
			}
		}
	}
	return false
}

// createRaid is genInvaders createRaid: one invader, or a squad, entering on the exit's tiles.
func (w *World) createRaid(room *Room, level int, squares [][2]int, rnd *invaderRandom) {
	wx, wy, _ := ParseRoomCoords(room.Name)
	center := isSectorCenter(wx, wy)
	size := "small"
	if level >= 4 {
		size = "big"
	}
	count, boostChance := raidSize(size == "big", level, center, len(squares), rnd)
	squares = slices.Clone(squares)
	var last *[2]int
	for i := range count {
		subtype := raidSubtype(i, count, center, rnd)
		if len(squares) == 0 {
			break
		}
		at := int(rnd.next() * float64(len(squares)))
		if last != nil {
			at = closestSquare(*last, squares)
		}
		sq := squares[at]
		squares = slices.Delete(squares, at, at+1)
		w.createInvader(room, size+subtype, sq, rnd.next() < boostChance, center, rnd)
		last = &sq
	}
}

// raidSize is createRaid's squad size and boost chance: one invader, or one time in ten (and
// always at a sector's centre) two or more, up to the tiles there are to enter on.
func raidSize(big bool, level int, center bool, tiles int, rnd *invaderRandom) (int, float64) {
	count, boostChance := 1, 0.5
	if rnd.next() > 0.9 || center {
		maxCount := 2
		if big {
			boostChance = 0
		}
		if rnd.next() > 0.8 || center {
			maxCount = 5
			if big {
				maxCount, boostChance = bigRaidSize(level, boostChance)
			}
		}
		count = min(int(rnd.next()*float64(maxCount-1))+2, tiles)
	}
	return count, boostChance
}

// raidSubtype is the ith invader's role: the first is melee outside a sector's centre, and
// ranged inside one; the second (and the third of five) is ranged half the time; the rest heal.
func raidSubtype(i, count int, center bool, rnd *invaderRandom) string {
	switch {
	case i == 0 && !center:
		return "Melee"
	case i == 0 || (i == 1 || i == 2 && count == 5) && rnd.next() > 0.5:
		return "Ranged"
	}
	return "Healer"
}

// bigRaidSize is createRaid's cap on a big squad by controller level, and its boost chance.
func bigRaidSize(level int, boostChance float64) (int, float64) {
	switch {
	case level < 6:
		return 2, boostChance
	case level < 7:
		return 3, boostChance
	case level < 8:
		return 3, 0.4
	}
	return 5, 0.4
}

func closestSquare(from [2]int, squares [][2]int) int {
	best := 0
	for i, s := range squares {
		if ChebyshevDist(from[0], from[1], s[0], s[1]) < ChebyshevDist(from[0], from[1], squares[best][0], squares[best][1]) {
			best = i
		}
	}
	return best
}

func (w *World) createInvader(room *Room, kind string, at [2]int, boosted, center bool, rnd *invaderRandom) *Entity {
	parts := invaderBodies[kind]
	body := make([]BodyPart, len(parts))
	for i, p := range parts {
		body[i] = BodyPart{Type: p, Hits: bodyPartHits}
		if b, ok := invaderBoosts[p]; ok && boosted {
			body[i].Boost = b[0]
			if center {
				body[i].Boost = b[1]
			}
		}
	}
	id := w.nextEntityID("creep")
	e := &Entity{
		ID: id, Type: TypeCreep, Room: room.Name, X: at[0], Y: at[1], User: InvaderUserID,
		Name: "invader_" + room.Name + "_" + strconv.Itoa(int(rnd.next()*1000)),
		Hits: len(body) * bodyPartHits, HitsMax: len(body) * bodyPartHits,
		Body: body, Store: map[string]int{}, AgeTime: w.GameTime + invaderLifeTime,
	}
	room.Entities[id] = e
	return e
}
