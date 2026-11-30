package engine

// Body part constants.
const (
	PartMove         = "move"
	PartWork         = "work"
	PartCarry        = "carry"
	PartAttack       = "attack"
	PartRangedAttack = "ranged_attack"
	PartTough        = "tough"
	PartHeal         = "heal"
	PartClaim        = "claim"
)

// BodyPartCost maps each body part type to its energy cost.
var BodyPartCost = map[string]int{
	PartMove:         50,
	PartWork:         100,
	PartCarry:        50,
	PartAttack:       80,
	PartRangedAttack: 150,
	PartTough:        10,
	PartHeal:         250,
	PartClaim:        600,
}

const (
	MaxCreepSize = 50
	// MaxCreepNameLength is the longest name spawnCreep accepts.
	MaxCreepNameLength = 100
	CarryCapacity      = 50
)

// BodyPart represents a single body part of a creep.
type BodyPart struct {
	Type  string
	Hits  int
	Boost string
}

// CountActiveParts returns the number of body parts of partType with Hits > 0.
func (e *Entity) CountActiveParts(partType string) int {
	n := 0
	for _, p := range e.Body {
		if p.Type == partType && p.Hits > 0 {
			n++
		}
	}
	return n
}

// BodyCost returns the total energy cost of a creep body, or -1 if invalid.
func BodyCost(body []string) int {
	if len(body) == 0 || len(body) > MaxCreepSize {
		return -1
	}
	total := 0
	for _, p := range body {
		c, ok := BodyPartCost[p]
		if !ok {
			return -1
		}
		total += c
	}
	return total
}
