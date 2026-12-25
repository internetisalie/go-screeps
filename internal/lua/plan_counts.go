package lua

import (
	"slices"
	"strings"

	rt "github.com/internetisalie/golua/runtime"
)

// PlanCounts is what a role of a bot has planned, as the bot counts it in Memory.plans
// (bots/shared/haul_plan.lua): the plans made, by first step, and those ended, by reason.
type PlanCounts struct {
	Role        string
	Made, Ended map[string]int
}

// PlanCounts reads the bot's counts, by role in name order; none when it keeps none. It is
// called between turns.
func (vm *BotVM) PlanCounts() []PlanCounts {
	mem, ok := tblGet(vm.screepsMod, "Memory").TryTable()
	if !ok {
		return nil
	}
	plans, ok := tblGet(mem, "plans").TryTable()
	if !ok {
		return nil
	}
	var out []PlanCounts
	eachNamedField(plans, func(role string, v rt.Value) {
		if t, ok := v.TryTable(); ok {
			out = append(out, PlanCounts{Role: role, Made: intFields(tblGet(t, "made")), Ended: intFields(tblGet(t, "ended"))})
		}
	})
	slices.SortFunc(out, func(a, b PlanCounts) int { return strings.Compare(a.Role, b.Role) })
	return out
}

// eachNamedField calls fn with each string key of t, up to maxTelemetryScan of them.
func eachNamedField(t *rt.Table, fn func(string, rt.Value)) {
	scanned := 0
	for k, v, ok := t.Next(rt.NilValue); ok && !k.IsNil() && scanned < maxTelemetryScan; k, v, ok = t.Next(k) {
		scanned++
		if name, isStr := k.TryString(); isStr {
			fn(name, v)
		}
	}
}

// intFields is the integer fields of a table value; empty for any other value.
func intFields(v rt.Value) map[string]int {
	out := map[string]int{}
	if t, ok := v.TryTable(); ok {
		eachNamedField(t, func(name string, v rt.Value) {
			if n, isInt := asInt(v); isInt {
				out[name] = n
			}
		})
	}
	return out
}
