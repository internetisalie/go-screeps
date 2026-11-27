package engine

// Body part constants.
const (
	MOVE          = "move"
	WORK          = "work"
	CARRY         = "carry"
	ATTACK        = "attack"
	RANGED_ATTACK = "ranged_attack"
	TOUGH         = "tough"
	HEAL          = "heal"
	CLAIM         = "claim"
)

// BODYPART_COST maps each body part type to its energy cost.
var BODYPART_COST = map[string]int{
	MOVE:          50,
	WORK:          100,
	CARRY:         50,
	ATTACK:        80,
	RANGED_ATTACK: 150,
	TOUGH:         10,
	HEAL:          250,
	CLAIM:         600,
}

const (
	MAX_CREEP_SIZE = 50
	CARRY_CAPACITY = 50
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
	if len(body) == 0 || len(body) > MAX_CREEP_SIZE {
		return -1
	}
	total := 0
	for _, p := range body {
		c, ok := BODYPART_COST[p]
		if !ok {
			return -1
		}
		total += c
	}
	return total
}
