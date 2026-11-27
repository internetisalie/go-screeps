package engine

const (
	ATTACK_POWER        = 30
	RANGED_ATTACK_POWER = 10
	HEAL_POWER          = 12
	RANGED_HEAL_POWER   = 4
)

// RangedMassAttackPower maps Chebyshev distance (1..3) to AoE damage per RANGED_ATTACK part.
var RangedMassAttackPower = map[int]int{
	1: 10,
	2: 4,
	3: 1,
}

type combatDeltas struct {
	damage map[*Entity]int
	heal   map[*Entity]int
	order  []*Entity
	seen   map[*Entity]bool
}

func newCombatDeltas() *combatDeltas {
	return &combatDeltas{
		damage: make(map[*Entity]int),
		heal:   make(map[*Entity]int),
		seen:   make(map[*Entity]bool),
	}
}

func (d *combatDeltas) addDamage(e *Entity, amt int) {
	if e == nil || amt <= 0 {
		return
	}
	if !d.seen[e] {
		d.seen[e] = true
		d.order = append(d.order, e)
	}
	d.damage[e] += amt
}

func (d *combatDeltas) addHeal(e *Entity, amt int) {
	if e == nil || amt <= 0 {
		return
	}
	if !d.seen[e] {
		d.seen[e] = true
		d.order = append(d.order, e)
	}
	d.heal[e] += amt
}

func (d *combatDeltas) apply() {
	for _, e := range d.order {
		if dmg := d.damage[e]; dmg > 0 {
			e.TakeDamage(dmg)
		}
		if heal := d.heal[e]; heal > 0 && e.Hits > 0 {
			e.HealDamage(heal)
		}
	}
}

// resolveCombatTarget enforces Safe Mode and redirects hostile damage to a covering
// friendly rampart on target's tile if present. Returns nil when blocked by Safe Mode.
func resolveCombatTarget(w *World, room *Room, attackerUser string, target *Entity) *Entity {
	if ctrl := room.FindController(); ctrl != nil && ctrl.SafeMode > w.GameTime && ctrl.User != "" && attackerUser != ctrl.User && target.User == ctrl.User {
		return nil
	}
	if target.Type != STRUCTURE_RAMPART && target.User != "" && target.User != attackerUser {
		for _, e := range room.Entities {
			if e.Type == STRUCTURE_RAMPART && e.X == target.X && e.Y == target.Y && e.User == target.User && e.Hits > 0 {
				return e
			}
		}
	}
	return target
}

// TakeDamage applies damage to the entity, damaging creep body parts front-to-back.
func (e *Entity) TakeDamage(amount int) {
	if amount <= 0 || e.HitsMax <= 0 {
		return
	}
	e.Hits -= amount
	if e.Hits < 0 {
		e.Hits = 0
	}
	if e.Type == TYPE_CREEP && len(e.Body) > 0 {
		rem := amount
		for i := range e.Body {
			if rem <= 0 {
				break
			}
			if e.Body[i].Hits > 0 {
				dmg := rem
				if dmg > e.Body[i].Hits {
					dmg = e.Body[i].Hits
				}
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
	if e.Type == TYPE_CREEP && len(e.Body) > 0 {
		rem := amount
		for i := len(e.Body) - 1; i >= 0 && rem > 0; i-- {
			missing := 100 - e.Body[i].Hits
			if missing > 0 {
				heal := rem
				if heal > missing {
					heal = missing
				}
				e.Body[i].Hits += heal
				rem -= heal
			}
		}
	}
}
