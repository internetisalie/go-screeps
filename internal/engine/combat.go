package engine

const (
	AttackPower       = 30
	RangedAttackPower = 10
	HealPower         = 12
	RangedHealPower   = 4
)

// RangedMassAttackPower maps Chebyshev distance (0..3) to AoE damage per PartRangedAttack part
// (rangedMassAttack.js distanceRate 1, 1, 0.4, 0.1 of RANGED_ATTACK_POWER, rounded).
var RangedMassAttackPower = map[int]int{
	0: 10,
	1: 10,
	2: 4,
	3: 1,
}

// combatDeltas buffers the tick's damage and healing of creeps, which land after movement
// (creeps/tick.js). Structures take damage and tower repair at once, as _damage.js and
// towers/repair.js change their hits inside the intent: one destroyed mid-tick is removed
// there and then, so later attacks hit what it covered and later intents on it fail.
type combatDeltas struct {
	w      *World
	damage map[*Entity]int
	heal   map[*Entity]int
	halves map[*Entity]int // half-hits of damage: a power bank's hit-back is half the damage
	order  []*Entity
	seen   map[*Entity]bool
}

func newCombatDeltas(w *World) *combatDeltas {
	return &combatDeltas{
		w:      w,
		damage: make(map[*Entity]int),
		heal:   make(map[*Entity]int),
		halves: make(map[*Entity]int),
		seen:   make(map[*Entity]bool),
	}
}

func (d *combatDeltas) addDamage(e *Entity, amt int) {
	if e == nil || amt <= 0 {
		return
	}
	if !e.IsCreepLike() {
		d.damageStructure(e, amt)
		return
	}
	if !d.seen[e] {
		d.seen[e] = true
		d.order = append(d.order, e)
	}
	d.damage[e] += amt
}

// addHalfDamage buffers half of amt for a creep, keeping an odd half to land with the next.
func (d *combatDeltas) addHalfDamage(e *Entity, amt int) {
	if e == nil || amt <= 0 || e.Type != TypeCreep {
		return
	}
	if !d.seen[e] {
		d.seen[e] = true
		d.order = append(d.order, e)
	}
	d.halves[e] += amt
}

func (d *combatDeltas) addHeal(e *Entity, amt int) {
	if e == nil || amt <= 0 {
		return
	}
	if !e.IsCreepLike() {
		if e.Hits > 0 {
			e.HealDamage(amt)
		}
		return
	}
	if !d.seen[e] {
		d.seen[e] = true
		d.order = append(d.order, e)
	}
	d.heal[e] += amt
}

// damageStructure takes amt off a structure's hits now, and removes it if that destroys it.
func (d *combatDeltas) damageStructure(e *Entity, amt int) {
	if e.Hits <= 0 || !e.HasHits() {
		return
	}
	// _damage.js: an invulnerable wall or rampart takes no damage.
	if (e.Type == StructureWall || e.Type == StructureRampart) && e.invulnerableAt(d.w.GameTime-1, false) {
		return
	}
	e.TakeDamage(amt)
	if e.Hits <= 0 {
		if room := d.w.Rooms[e.Room]; room != nil && room.Entities[e.ID] == e {
			destroyStructure(d.w, room, e)
		}
	}
}

// apply lands the tick's buffered creep damage and healing. A creep's damage and healing net
// out before it can die, as in creeps/tick.js, so healing can save a creep from a lethal hit;
// its body is then rebuilt from its hits and any cargo past its remaining CARRY capacity drops.
func (d *combatDeltas) apply(w *World) {
	for _, e := range d.order {
		dmg, heal := d.damage[e], d.heal[e]
		if halves := d.halves[e]; halves > 0 {
			// The reference keeps the half as fractional hits; a creep at 0.5 still lives, as one
			// at 1 owing half a hit does here.
			if e.HalfHit {
				halves++
			}
			dmg += halves / 2
			e.HalfHit = halves%2 == 1
		}
		if dmg > 0 {
			dmg = applyToughDamage(e.Body, dmg)
		}
		old := e.Hits
		e.Hits = max(min(e.Hits-dmg+heal, e.HitsMax), 0)
		// power-creeps/tick.js: a power creep has no body, and dies in the global phase.
		if e.Hits == old || e.Type == TypePowerCreep {
			continue
		}
		e.recalcBody()
		if e.Hits < old && e.Hits > 0 {
			if room := w.Rooms[e.Room]; room != nil {
				dropCargoWithoutSpace(w, room, e)
			}
		}
	}
}

// recalcBody follows creeps/_recalc-body.js: parts fill with hits from the back, so damage
// is borne by the front parts, and carry capacity counts only the CARRY parts still alive.
func (e *Entity) recalcBody() {
	hits := e.Hits
	for i := len(e.Body) - 1; i >= 0; i-- {
		e.Body[i].Hits = min(max(hits, 0), 100)
		hits -= 100
	}
	e.StoreCapacity = bodyPower(e.Body, PartCarry, "capacity", CarryCapacity)
}

// dropCargoWithoutSpace follows creeps/_drop-resources-without-space.js: energy first, then
// the other resources, until the cargo fits the capacity left.
func dropCargoWithoutSpace(w *World, room *Room, e *Entity) {
	for _, res := range sortedStoreKeys(e.Store) {
		over := e.UsedCapacity("") - e.StoreCapacity
		if over <= 0 {
			return
		}
		if amt := min(e.Store[res], over); amt > 0 {
			dropResource(w, room, e.X, e.Y, res, e.SubStore(res, amt))
		}
	}
}

// safeModeBlocks reports whether the room's safe mode stops user's creeps from attacking or
// healing here: it does for everyone but the controller's owner.
func safeModeBlocks(w *World, room *Room, user string) bool {
	ctrl := room.FindController()
	return ctrl != nil && ctrl.SafeMode > w.GameTime && ctrl.User != user
}

// rampartAt returns a rampart with hits on the tile, if any.
func rampartAt(room *Room, x, y int) *Entity {
	for _, e := range room.Entities {
		if e.Type == StructureRampart && e.X == x && e.Y == y && e.Hits > 0 {
			return e
		}
	}
	return nil
}

// combatTarget redirects an attack to a rampart on the target's tile, whoever owns either,
// as attack.js, rangedAttack.js, dismantle.js and towers/attack.js do.
func combatTarget(room *Room, target *Entity) *Entity {
	if target.Type != StructureRampart {
		if r := rampartAt(room, target.X, target.Y); r != nil {
			return r
		}
	}
	return target
}

// TakeDamage applies damage to the entity, damaging creep body parts front-to-back.
func (e *Entity) TakeDamage(amount int) {
	if amount <= 0 || !e.HasHits() {
		return
	}
	e.Hits -= amount
	if e.Hits < 0 {
		e.Hits = 0
	}
	if e.Type == TypeCreep && len(e.Body) > 0 {
		rem := amount
		for i := range e.Body {
			if rem <= 0 {
				break
			}
			if e.Body[i].Hits > 0 {
				dmg := min(rem, e.Body[i].Hits)
				e.Body[i].Hits -= dmg
				rem -= dmg
			}
		}
	}
}

// HealDamage restores hits to the entity, healing creep body parts back-to-front.
func (e *Entity) HealDamage(amount int) {
	if amount <= 0 || e.HitsMax <= 0 {
		return
	}
	e.Hits += amount
	if e.Hits > e.HitsMax {
		e.Hits = e.HitsMax
	}
	if e.Type == TypeCreep && len(e.Body) > 0 {
		rem := amount
		for i := len(e.Body) - 1; i >= 0 && rem > 0; i-- {
			missing := 100 - e.Body[i].Hits
			if missing > 0 {
				heal := min(rem, missing)
				e.Body[i].Hits += heal
				rem -= heal
			}
		}
	}
}
