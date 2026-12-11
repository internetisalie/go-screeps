package ui

import (
	"fmt"
	"slices"
	"strings"

	"go-screeps/internal/engine"
	"go-screeps/internal/screeps"
)

// labPipeline is one product the room's labs are making: its reagents, how fast, and what
// of each is in the labs and in stock, and the boosts its compound is in.
type labPipeline struct {
	product, a, b   string
	outputs         int     // output labs that reacted it lately
	rate            float64 // units a tick, from the outputs' REACTION_TIME
	cooldown, cycle int     // the soonest output's ticks of cooldown left, of REACTION_TIME
	inA, inB, made  int     // in the input labs, and in the output labs
	stockA, stockB  int     // in the room's storage, terminal and labs
	stock           int
	boosts          []labBoostUse
}

// labBoostUse is a compound on the body parts of creeps of one role in the room.
type labBoostUse struct {
	compound, role, part string
	creeps, parts        int
	stock                int
}

// used is the compound the parts took, LAB_BOOST_MINERAL each.
func (u labBoostUse) used() int { return u.parts * engine.LabBoostMineral }

// effect is what the compound does to the part, e.g. "+100% capacity".
func (u labBoostUse) effect() string {
	for action, m := range engine.Boosts[u.part][u.compound] {
		pct := int(m*100+0.5) - 100
		if pct < 0 {
			return fmt.Sprintf("−%d%% %s", -pct, boostWord(action))
		}
		return fmt.Sprintf("+%d%% %s", pct, boostWord(action))
	}
	return ""
}

// boostWord names what a BOOSTS action changes: capacity for carry, else the action.
func boostWord(action string) string {
	switch action {
	case "capacity":
		return "capacity"
	case "fatigue":
		return "fatigue"
	case "damage":
		return "damage taken"
	}
	return boostActionName(action)
}

// labPipelines are the room's running reactions, product by product, with the boosts each
// product is in, and the boosts of compounds the room is not making.
type labPipelines struct {
	rows      []labPipeline
	boostOnly []labBoostUse
	labs      int
}

// labRecent is how long, in REACTION_TIMEs, after a lab's last reaction it counts as running:
// a lab waits a cycle or two while the hub empties or refills it.
const labRecent = 3

// pipelinesOf reads the room's lab pipelines from its objects at tick now: each lab's last
// reaction, from its actionLog or, on a tick the viewer did not see, its recentActions.
func pipelinesOf(objects []screeps.RoomObject, now int64) labPipelines {
	var out labPipelines
	labs, stock := roomLabs(objects)
	out.labs = len(labs)
	byProduct := map[string]*labPipeline{}
	inputs := map[[2]int]bool{}
	for _, o := range objects {
		if o.Type == "lab" {
			addReaction(byProduct, inputs, labs, o, now)
		}
	}
	for _, p := range byProduct {
		p.rate = float64(p.outputs*engine.LabReactionAmount) / float64(p.cycle)
		p.stockA, p.stockB, p.stock = stock[p.a], stock[p.b], stock[p.product]
		out.rows = append(out.rows, *p)
	}
	slices.SortFunc(out.rows, func(x, y labPipeline) int { return strings.Compare(x.product, y.product) })
	for _, u := range boostUses(objects) {
		u.stock = stock[u.compound]
		if i := slices.IndexFunc(out.rows, func(p labPipeline) bool { return p.product == u.compound }); i >= 0 {
			out.rows[i].boosts = append(out.rows[i].boosts, u)
			continue
		}
		out.boostOnly = append(out.boostOnly, u)
	}
	return out
}

// roomLabs are the room's labs by tile, and what its storage, terminal and labs hold of each
// resource but energy.
func roomLabs(objects []screeps.RoomObject) (map[[2]int]screeps.RoomObject, map[string]int) {
	labs := map[[2]int]screeps.RoomObject{}
	stock := map[string]int{}
	for _, o := range objects {
		switch o.Type {
		case "lab":
			labs[[2]int{o.X, o.Y}] = o
		case "storage", "terminal":
		default:
			continue
		}
		for res := range o.Store {
			if n, _ := intField(o.Store, res); n > 0 && res != engine.ResourceEnergy {
				stock[res] += n
			}
		}
	}
	return labs, stock
}

// addReaction adds lab's last reaction, if it ran one lately, to its product's pipeline: one
// more output, what it holds, its cooldown, and the reagents in input labs not yet counted.
func addReaction(byProduct map[string]*labPipeline, inputs map[[2]int]bool, labs map[[2]int]screeps.RoomObject, lab screeps.RoomObject, now int64) {
	at, from, ok := lastReaction(lab, now)
	if !ok {
		return
	}
	product, a, b := reactionOf(lab, labs[from[0]], labs[from[1]])
	if product == "" || now-at > int64(labRecent*engine.ReactionTime[product]) {
		return
	}
	p := byProduct[product]
	if p == nil {
		p = &labPipeline{product: product, a: a, b: b, cycle: engine.ReactionTime[product], cooldown: -1}
		byProduct[product] = p
	}
	p.outputs++
	p.made += labAmount(lab, product)
	cd := 0
	if t, ok := intField(lab.Raw, "cooldownTime"); ok && int64(t) > now {
		cd = int(int64(t) - now)
	}
	if p.cooldown < 0 || cd < p.cooldown {
		p.cooldown = cd
	}
	for _, f := range from {
		if !inputs[f] {
			inputs[f] = true
			p.inA += labAmount(labs[f], p.a)
			p.inB += labAmount(labs[f], p.b)
		}
	}
}

// reactionOf is the product of the reaction between the input labs' minerals and the
// reagents, or, when an input lab has run dry, the lab's product and its first recipe.
func reactionOf(lab, in1, in2 screeps.RoomObject) (product, a, b string) {
	a, b = labMineral(in1), labMineral(in2)
	if r := engine.Reactions[a][b]; r != "" {
		a, b = reagentOrder(r, a, b)
		return r, a, b
	}
	product = labMineral(lab)
	if v := engine.ReactionVariants(product); len(v) > 0 {
		a, b = reagentOrder(product, v[0][0], v[0][1])
		return product, a, b
	}
	return "", "", ""
}

// reagentOrder puts a reaction's reagents in the order its product's name spells them, K + H
// for KH and X + GH2O for XGH2O, else in alphabetical order, so a reaction reads the same
// whichever input lab holds which.
func reagentOrder(product, a, b string) (string, string) {
	ia, ib := strings.Index(product, a), strings.Index(product, b)
	switch {
	case ia >= 0 && ib >= 0:
		if ib < ia {
			return b, a
		}
	case ia >= 0 || ib >= 0:
		if ia < 0 {
			return b, a
		}
	case b < a:
		return b, a
	}
	return a, b
}

// lastReaction is the tick of lab's last reaction and the two labs it took its reagents from.
func lastReaction(lab screeps.RoomObject, now int64) (int64, [2][2]int, bool) {
	at := now
	al, _ := lab.Raw["actionLog"].(map[string]any)
	if len(al) == 0 {
		ra, _ := lab.Raw["recentActions"].(map[string]any)
		al, _ = ra["log"].(map[string]any)
		t, _ := ra["tick"].(float64)
		at = int64(t)
	}
	for _, key := range []string{"runReaction", "reverseReaction"} {
		t, ok := al[key].(map[string]any)
		if !ok {
			continue
		}
		x1, _ := intField(t, "x1")
		y1, _ := intField(t, "y1")
		x2, _ := intField(t, "x2")
		y2, _ := intField(t, "y2")
		return at, [2][2]int{{x1, y1}, {x2, y2}}, true
	}
	return 0, [2][2]int{}, false
}

// labMineral is the mineral a lab holds, or "".
func labMineral(lab screeps.RoomObject) string {
	for res := range lab.Store {
		if n, _ := intField(lab.Store, res); n > 0 && res != engine.ResourceEnergy {
			return res
		}
	}
	return ""
}

func labAmount(lab screeps.RoomObject, res string) int {
	n, _ := intField(lab.Store, res)
	return n
}

// boostUses counts the boosted parts of the room's creeps by compound and role.
func boostUses(objects []screeps.RoomObject) []labBoostUse {
	type key struct{ compound, role, part string }
	uses := map[key]*labBoostUse{}
	var order []key
	for _, o := range objects {
		if o.Type != "creep" {
			continue
		}
		body, _ := o.Raw["body"].([]any)
		seen := map[key]bool{}
		for _, bp := range body {
			m, _ := bp.(map[string]any)
			boost, _ := m["boost"].(string)
			if boost == "" {
				continue
			}
			part, _ := m["type"].(string)
			k := key{boost, entityIconKey(o), part}
			u := uses[k]
			if u == nil {
				u = &labBoostUse{compound: k.compound, role: k.role, part: k.part}
				uses[k] = u
				order = append(order, k)
			}
			u.parts++
			if !seen[k] {
				seen[k] = true
				u.creeps++
			}
		}
	}
	out := make([]labBoostUse, 0, len(order))
	for _, k := range order {
		out = append(out, *uses[k])
	}
	slices.SortFunc(out, func(x, y labBoostUse) int {
		return strings.Compare(x.compound+x.role+x.part, y.compound+y.role+y.part)
	})
	return out
}

// labSummary sums the pipelines up for the folded card: the product and its rate, or how
// many products and their total rate.
func labSummary(p labPipelines) string {
	switch len(p.rows) {
	case 0:
		if p.labs == 0 {
			return "no labs"
		}
		return "idle"
	case 1:
		r := p.rows[0]
		return fmt.Sprintf("%s + %s → %s · %.1f/t", r.a, r.b, r.product, r.rate)
	}
	var rate float64
	for _, r := range p.rows {
		rate += r.rate
	}
	return fmt.Sprintf("%d reactions · %.1f/t", len(p.rows), rate)
}
