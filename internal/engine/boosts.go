package engine

import (
	"math"
	"sort"
)

// Boosts maps body part type -> boost resource -> action name -> multiplier,
// matching @screeps/common/lib/constants.js BOOSTS.
var Boosts = map[string]map[string]map[string]float64{
	PartWork: {
		"UO":    {"harvest": 3},
		"UHO2":  {"harvest": 5},
		"XUHO2": {"harvest": 7},
		"LH":    {"build": 1.5, "repair": 1.5},
		"LH2O":  {"build": 1.8, "repair": 1.8},
		"XLH2O": {"build": 2, "repair": 2},
		"ZH":    {"dismantle": 2},
		"ZH2O":  {"dismantle": 3},
		"XZH2O": {"dismantle": 4},
		"GH":    {"upgradeController": 1.5},
		"GH2O":  {"upgradeController": 1.8},
		"XGH2O": {"upgradeController": 2},
	},
	PartAttack: {
		"UH":    {"attack": 2},
		"UH2O":  {"attack": 3},
		"XUH2O": {"attack": 4},
	},
	PartRangedAttack: {
		"KO":    {"rangedAttack": 2, "rangedMassAttack": 2},
		"KHO2":  {"rangedAttack": 3, "rangedMassAttack": 3},
		"XKHO2": {"rangedAttack": 4, "rangedMassAttack": 4},
	},
	PartHeal: {
		"LO":    {"heal": 2, "rangedHeal": 2},
		"LHO2":  {"heal": 3, "rangedHeal": 3},
		"XLHO2": {"heal": 4, "rangedHeal": 4},
	},
	PartCarry: {
		"KH":    {"capacity": 2},
		"KH2O":  {"capacity": 3},
		"XKH2O": {"capacity": 4},
	},
	PartMove: {
		"ZO":    {"fatigue": 2},
		"ZHO2":  {"fatigue": 3},
		"XZHO2": {"fatigue": 4},
	},
	PartTough: {
		"GO":    {"damage": 0.7},
		"GHO2":  {"damage": 0.5},
		"XGHO2": {"damage": 0.3},
	},
}

// ValidBoost reports whether boost is a valid boost compound for partType.
func ValidBoost(partType, boost string) bool {
	if boost == "" {
		return false
	}
	_, ok := Boosts[partType][boost]
	return ok
}

// CalcBodyEffectiveness mirrors utils.calcBodyEffectiveness: sums basePower (multiplied by
// any matching boost on the part) across all active body parts of partType.
func CalcBodyEffectiveness(body []BodyPart, partType, method string, basePower float64) float64 {
	power := 0.0
	for _, p := range body {
		if p.Hits <= 0 || p.Type != partType {
			continue
		}
		pPower := basePower
		if p.Boost != "" {
			if mult, ok := Boosts[partType][p.Boost][method]; ok && mult > 0 {
				pPower *= mult
			}
		}
		power += pPower
	}
	return power
}

func bodyPower(body []BodyPart, partType, method string, basePower int) int {
	return int(math.Floor(CalcBodyEffectiveness(body, partType, method, float64(basePower))))
}

// workBoostBonus computes the extra effect (above base) granted by active WORK boosts,
// matching repair.js / build.js / upgradeController.js: sorted descending, capped to limit.
func workBoostBonus(body []BodyPart, method string, basePower, limit int) float64 {
	if limit <= 0 {
		return 0
	}
	var bonuses []float64
	for _, p := range body {
		if p.Hits <= 0 || p.Type != PartWork || p.Boost == "" {
			continue
		}
		if mult := Boosts[PartWork][p.Boost][method]; mult > 1 {
			bonuses = append(bonuses, (mult-1)*float64(basePower))
		}
	}
	if len(bonuses) == 0 {
		return 0
	}
	sort.Slice(bonuses, func(i, j int) bool { return bonuses[i] > bonuses[j] })
	if len(bonuses) > limit {
		bonuses = bonuses[:limit]
	}
	sum := 0.0
	for _, b := range bonuses {
		sum += b
	}
	return sum
}

// applyToughDamage mirrors creeps/tick.js _applyDamage: boosted TOUGH parts absorb damage at
// their reduced damage ratio (0.7 / 0.5 / 0.3) front-to-back before the remaining damage hits.
func applyToughDamage(body []BodyPart, damage int) int {
	if damage <= 0 {
		return 0
	}
	hasBoost := false
	for _, p := range body {
		if p.Boost != "" {
			hasBoost = true
			break
		}
	}
	if !hasBoost {
		return damage
	}
	damageReduce := 0.0
	damageEffective := float64(damage)
	for _, p := range body {
		if damageEffective <= 0 {
			break
		}
		if p.Hits <= 0 {
			continue
		}
		ratio := 1.0
		if p.Boost != "" {
			if r, ok := Boosts[p.Type][p.Boost]["damage"]; ok && r > 0 {
				ratio = r
			}
		}
		partHitsEff := float64(p.Hits) / ratio
		absorbed := min(partHitsEff, damageEffective)
		damageReduce += absorbed * (1.0 - ratio)
		damageEffective -= absorbed
	}
	return damage - int(math.Round(damageReduce))
}
