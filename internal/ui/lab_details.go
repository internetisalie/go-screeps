package ui

import (
	"fmt"
	"slices"
	"strings"

	"go-screeps/internal/engine"
	"go-screeps/internal/screeps"
)

// labDetails is what a lab holds, the reaction it is fed for and what its compound boosts.
type labDetails struct {
	mineral        string // "" when it holds none
	amount, energy int
	reaction       *labReaction
	boosts         []string // the compound's effects, e.g. "carry capacity ×2"
}

// labReaction is the reaction a lab's compound comes from and the labs within range 2 that
// hold its reagents.
type labReaction struct {
	a, b           string
	ax, ay, bx, by int
	product        string
}

func describeLab(obj screeps.RoomObject) *labDetails {
	l := &labDetails{}
	for res := range obj.Store {
		n, _ := intField(obj.Store, res)
		switch {
		case res == engine.ResourceEnergy:
			l.energy = n
		case n > 0:
			l.mineral, l.amount = res, n
		}
	}
	l.boosts = boostEffects(l.mineral)
	return l
}

// boostEffects is what compound does to each body part it boosts, as "part action ×n".
func boostEffects(compound string) []string {
	var out []string
	for part, byRes := range engine.Boosts {
		for action, m := range byRes[compound] {
			out = append(out, fmt.Sprintf("%s %s ×%s", part, boostActionName(action), strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", m), "0"), ".")))
		}
	}
	slices.Sort(out)
	return out
}

// boostActionName spells a BOOSTS action key as words: upgradeController is "upgrade".
func boostActionName(action string) string {
	switch action {
	case "upgradeController":
		return "upgrade"
	case "rangedAttack":
		return "ranged attack"
	case "rangedMassAttack":
		return "mass attack"
	case "rangedHeal":
		return "ranged heal"
	}
	return action
}

// labReactionOf is the reaction lab's compound comes from, when two other labs within range
// 2 of it hold its reagents; nil when the lab holds a base mineral or nothing feeds it.
func labReactionOf(lab screeps.RoomObject, d *labDetails, objects []screeps.RoomObject) *labReaction {
	if d == nil || d.mineral == "" {
		return nil
	}
	near := func(want string) (int, int, bool) {
		for _, o := range objects {
			if o.Type != "lab" || o.ID == lab.ID || max(abs(o.X-lab.X), abs(o.Y-lab.Y)) > 2 {
				continue
			}
			if n, _ := intField(o.Store, want); n > 0 {
				return o.X, o.Y, true
			}
		}
		return 0, 0, false
	}
	for _, v := range engine.ReactionVariants(d.mineral) {
		ax, ay, okA := near(v[0])
		bx, by, okB := near(v[1])
		if okA && okB {
			if first, _ := reagentOrder(d.mineral, v[0], v[1]); first != v[0] {
				return &labReaction{a: v[1], b: v[0], ax: bx, ay: by, bx: ax, by: ay, product: d.mineral}
			}
			return &labReaction{a: v[0], b: v[1], ax: ax, ay: ay, bx: bx, by: by, product: d.mineral}
		}
	}
	return nil
}
