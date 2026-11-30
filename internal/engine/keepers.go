package engine

import "slices"

// Source keepers: the AI from processor/intents/creeps/keepers/pretick.js, run as the NPC
// controller for user 3; the lairs that respawn them (keeper-lairs/tick.js); and the rooms
// around each sector's centre that have them.

// StructureKeeperLair is STRUCTURE_KEEPER_LAIR.
const StructureKeeperLair = "keeperLair"

// keeperHits is a keeper's full hits: a lair replaces its keeper once it is below them.
const keeperHits = 5000

// keeperAI is keepers/pretick.js.
type keeperAI struct{}

func (keeperAI) User() string { return KeeperUserID }

func (keeperAI) Tick(v *NPCView) {
	for _, c := range v.Creeps() {
		keeperTick(v, c)
	}
}

// keeperRangedDamage is pretick.js damageByRange: what a ranged mass attack would do at each
// range, against which it weighs one ranged attack's 10.
var keeperRangedDamage = [4]int{10, 10, 4, 1}

// keeperTick guards one keeper's source: it walks to the source or mineral it remembers, or
// the first within 5, and attacks every player's creep that comes in reach.
func keeperTick(v *NPCView, c Entity) {
	var resources, melee, ranged []Entity
	for _, o := range v.Objects() {
		switch {
		case o.Type == TypeSource || o.Type == TypeMineral:
			resources = append(resources, o)
		case o.Type == TypeCreep && !IsNPC(o.User):
			if d := dist(c, o); d <= 1 {
				melee = append(melee, o)
			}
			if dist(c, o) <= 3 {
				ranged = append(ranged, o)
			}
		}
	}

	if source, ok := keeperSource(v, c, resources); ok && dist(source, c) > 1 {
		if dir := v.MoveTo(c.ID, source.X, source.Y, NPCMoveOpts{Range: 1, ReusePath: 50}); dir > 0 {
			v.Move(c.ID, dir)
		} else {
			v.Memory(c.ID).Move = nil
		}
	}

	keeperAttack(v, c, melee, ranged)
}

// keeperAttack hits the weakest creep in melee reach, and in ranged reach either the weakest or,
// when a mass attack would do more than 13, everything.
func keeperAttack(v *NPCView, c Entity, melee, ranged []Entity) {
	if t, ok := weakest(melee); ok {
		v.Do(AttackRequest{ActorID: c.ID, TargetID: t.ID})
	}
	if len(ranged) == 0 {
		return
	}
	mass := 0
	for _, h := range ranged {
		mass += keeperRangedDamage[dist(c, h)]
	}
	if mass > 13 {
		v.Do(RangedMassAttackRequest{ActorID: c.ID})
	} else if t, ok := weakest(ranged); ok {
		v.Do(RangedAttackRequest{ActorID: c.ID, TargetID: t.ID})
	}
}

// keeperSource is the resource the keeper guards: the one in its memory while it exists, else
// the first within range 5, which it then remembers.
func keeperSource(v *NPCView, c Entity, resources []Entity) (Entity, bool) {
	mem := v.Memory(c.ID)
	if mem.SourceID != "" {
		if s, ok := v.Object(mem.SourceID); ok {
			return s, true
		}
	}
	for _, r := range resources {
		if dist(c, r) <= 5 {
			mem.SourceID = r.ID
			return r, true
		}
	}
	return Entity{}, false
}

// weakest is _.min(list, 'hits'): the first with the fewest hits.
func weakest(list []Entity) (Entity, bool) {
	if len(list) == 0 {
		return Entity{}, false
	}
	best := list[0]
	for _, e := range list[1:] {
		if e.Hits < best.Hits {
			best = e
		}
	}
	return best, true
}

// tickKeeperLair is keeper-lairs/tick.js: once its keeper is gone or hurt, the lair counts
// down ENERGY_REGEN_TIME and then replaces it with a fresh one. As in tickController, the
// reference's gameTime is GameTime-1 here.
func tickKeeperLair(e *Entity, w *World, room *Room) {
	now := w.GameTime - 1
	if e.NextSpawnTime == 0 {
		if k := lairKeeper(room, e); k == nil || k.Hits < keeperHits {
			e.NextSpawnTime = now + SourceEnergyRegen
		}
	}
	if e.NextSpawnTime == 0 || now < e.NextSpawnTime-1 {
		return
	}
	if k := lairKeeper(room, e); k != nil {
		delete(room.Entities, k.ID)
	}
	body := make([]BodyPart, 0, 50)
	for _, p := range repeatParts(PartTough, 17, PartMove, 13) {
		body = append(body, BodyPart{Type: p, Hits: bodyPartHits})
	}
	for range 10 {
		body = append(body, BodyPart{Type: PartAttack, Hits: bodyPartHits}, BodyPart{Type: PartRangedAttack, Hits: bodyPartHits})
	}
	id := w.nextEntityID("creep")
	room.Entities[id] = &Entity{
		ID: id, Type: TypeCreep, Room: room.Name, X: e.X, Y: e.Y, User: KeeperUserID,
		Name: keeperName(e), Hits: keeperHits, HitsMax: keeperHits, Body: body,
		Store: map[string]int{ResourceEnergy: 0}, AgeTime: w.GameTime + CreepLifeTime,
	}
	e.NextSpawnTime = 0
}

func keeperName(lair *Entity) string { return "Keeper" + lair.ID }

func lairKeeper(room *Room, lair *Entity) *Entity {
	name := keeperName(lair)
	for _, c := range room.Entities {
		if c.Type == TypeCreep && c.User == KeeperUserID && c.Name == name {
			return c
		}
	}
	return nil
}

// isSectorVeryCenter is utils.isVeryCenter: a sector's centre room.
func isSectorVeryCenter(wx, wy int) bool {
	at := func(c int) bool {
		if c < 0 {
			c = -c - 1
		}
		return c%10 == 5
	}
	return at(wx) && at(wy)
}

// keeperRoomKind says how GenerateRoom lays out a room: 0 an ordinary room, 1 a keeper room
// (the eight around a sector's centre), 2 the centre itself. Only worlds made with
// KeeperRooms on have them.
func (w *World) keeperRoomKind(name string) int {
	wx, wy, ok := ParseRoomCoords(name)
	switch {
	case !w.KeeperRooms || !ok || !isSectorCenter(wx, wy):
		return 0
	case isSectorVeryCenter(wx, wy):
		return 2
	}
	return 1
}

// placeKeeperResources lays out a sector-centre room as the reference map has them: three
// sources of SOURCE_ENERGY_KEEPER_CAPACITY and a mineral, no controller, and in a keeper room a
// lair in the rock near each source (cli/map.js _genTerrain with keeperLairs).
func (g *roomGenerator) placeKeeperResources(w *World, lairs bool) {
	quadBounds := [4][4]int{{5, 22, 5, 22}, {27, 44, 5, 22}, {27, 44, 27, 44}, {5, 22, 27, 44}}
	perm := g.rng.Perm(4)
	var used [][2]int
	for i, qi := range perm {
		b := quadBounds[qi]
		p := g.pickPOIInQuadrant(b[0], b[1], b[2], b[3], used)
		used = append(used, p)
		g.clearArea(p[0], p[1], 1)
		if i == 3 {
			g.placeMineral(w, p)
			break
		}
		id := w.nextEntityID("src")
		g.Entities[id] = &Entity{
			ID: id, Type: TypeSource, Room: g.Name, X: p[0], Y: p[1],
			Energy: SourceEnergyKeeperCapacity, EnergyCapacity: SourceEnergyKeeperCapacity,
		}
	}
	if !lairs {
		return
	}
	for _, src := range used[:3] {
		if at, ok := g.lairSpot(src, used); ok {
			id := w.nextEntityID("lair")
			g.Entities[id] = &Entity{ID: id, Type: StructureKeeperLair, Room: g.Name, X: at[0], Y: at[1]}
			used = append(used, at)
		}
	}
}

// lairSpot is a wall tile 3 to 5 steps from the source over open ground, off the room's edge,
// chosen at random, as cli/map.js picks lairs.
func (g *roomGenerator) lairSpot(src [2]int, taken [][2]int) ([2]int, bool) {
	dist := map[int]int{src[1]*RoomSize + src[0]: 0}
	queue := []int{src[1]*RoomSize + src[0]}
	var spots [][2]int
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		cx, cy := cur%RoomSize, cur/RoomSize
		for dir := Top; dir <= TopLeft; dir++ {
			nx, ny := cx+DirDX[dir], cy+DirDY[dir]
			idx := ny*RoomSize + nx
			if _, seen := dist[idx]; seen || !InBounds(nx, ny) {
				continue
			}
			d := dist[cur] + 1
			dist[idx] = d
			wall := g.Terrain[idx] == TerrainMaskWall
			if wall && d >= 3 && nx > 0 && nx < RoomSize-1 && ny > 0 && ny < RoomSize-1 && !slices.Contains(taken, [2]int{nx, ny}) {
				spots = append(spots, [2]int{nx, ny})
			}
			if !wall && d < 5 {
				queue = append(queue, idx)
			}
		}
	}
	if len(spots) == 0 {
		return [2]int{}, false
	}
	return spots[g.rng.Intn(len(spots))], true
}

// placeMineral puts a random mineral of a random density at p.
func (g *roomGenerator) placeMineral(w *World, p [2]int) {
	minerals := []string{ResourceHydrogen, ResourceOxygen, ResourceUtrium, ResourceLemergium, ResourceKeanium, ResourceZynthium, ResourceCatalyst}
	id := w.nextEntityID("min")
	mt := minerals[g.rng.Intn(len(minerals))]
	density := pickDensity(g.rng.Float64())
	g.Entities[id] = &Entity{
		ID: id, Type: TypeMineral, Room: g.Name, X: p[0], Y: p[1],
		MineralType: mt, Density: density, MineralAmount: MineralDensity[density],
	}
}
