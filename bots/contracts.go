package bots

import (
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	"go-screeps/bots/shared"
)

// Contract is what a strategy module declares of itself (bots/shared/compose.lua, docs/strategy.md):
// the facts it provides, the facts and roles it needs, and the roles it owns.
type Contract struct {
	Provides, Needs, Roles []string
}

// Slot is a fact more than one module provides: a bot runs at most one of them.
type Slot struct {
	Fact    string
	Modules []string // in ModuleOrder
}

var (
	contractList  = regexp.MustCompile(`(?m)^    (provides|needs) = \{([^}]*)\}`)
	contractQuote = regexp.MustCompile(`"(\w+)"`)
	contractRoles = regexp.MustCompile(`(?ms)^    roles = \{(.*?)^    \}`)
	contractRole  = regexp.MustCompile(`(?m)^        (\w+) = \{`)
)

// Contracts are the modules' contracts, by name, read from their sources.
var Contracts = sync.OnceValue(func() map[string]Contract {
	out := map[string]Contract{}
	for _, mod := range ModuleOrder {
		src, err := fs.ReadFile(shared.Lib, "mod/"+mod+".lua")
		if err != nil {
			panic(err) // ModuleOrder names a module the library lacks: the tests catch it
		}
		out[mod] = parseContract(string(src))
	}
	return out
})

func parseContract(src string) Contract {
	var c Contract
	for _, m := range contractList.FindAllStringSubmatch(src, -1) {
		for _, q := range contractQuote.FindAllStringSubmatch(m[2], -1) {
			if m[1] == "provides" {
				c.Provides = append(c.Provides, q[1])
			} else {
				c.Needs = append(c.Needs, q[1])
			}
		}
	}
	if m := contractRoles.FindStringSubmatch(src); m != nil {
		for _, r := range contractRole.FindAllStringSubmatch(m[1], -1) {
			c.Roles = append(c.Roles, r[1])
		}
	}
	return c
}

// Slots are the facts more than one module provides, in ModuleOrder of their first provider.
func Slots() []Slot {
	var out []Slot
	at := map[string]int{}
	for _, mod := range ModuleOrder {
		for _, f := range Contracts()[mod].Provides {
			if i, ok := at[f]; ok {
				out[i].Modules = append(out[i].Modules, mod)
				continue
			}
			at[f] = len(out)
			out = append(out, Slot{Fact: f, Modules: []string{mod}})
		}
	}
	return slices.DeleteFunc(out, func(s Slot) bool { return len(s.Modules) < 2 })
}

// SlotOf is the slot module is one of the choices of, and whether it is in one.
func SlotOf(module string) (Slot, bool) {
	for _, s := range Slots() {
		if slices.Contains(s.Modules, module) {
			return s, true
		}
	}
	return Slot{}, false
}

// meets is whether module provides the fact or owns the role need names.
func meets(module, need string) bool {
	c := Contracts()[module]
	return slices.Contains(c.Provides, need) || slices.Contains(c.Roles, need)
}

// WithNeeds is mods with what they need added, again for what that needs: a need no module of
// mods meets brings in the first module in ModuleOrder that meets it.
func WithNeeds(mods []string) []string {
	on := map[string]bool{}
	for _, m := range mods {
		on[m] = true
	}
	for changed := true; changed; {
		changed = false
		for _, m := range slices.Sorted(maps.Keys(on)) {
			for _, need := range Contracts()[m].Needs {
				if slices.ContainsFunc(slices.Collect(maps.Keys(on)), func(o string) bool { return meets(o, need) }) {
					continue
				}
				if i := slices.IndexFunc(ModuleOrder, func(o string) bool { return meets(o, need) }); i >= 0 {
					on[ModuleOrder[i]], changed = true, true
				}
			}
		}
	}
	return Ordered(on)
}

// NeededBy are the modules of mods that need something module meets, in ModuleOrder: while any
// is there, mods without module would not load, since a mix has one provider of each fact and one
// owner of each role.
func NeededBy(mods []string, module string) []string {
	var out []string
	for _, m := range Ordered(setOf(mods)) {
		if m == module {
			continue
		}
		for _, need := range Contracts()[m].Needs {
			if meets(module, need) {
				out = append(out, m)
				break
			}
		}
	}
	return out
}

// Ordered are the modules set in on, in ModuleOrder.
func Ordered(on map[string]bool) []string {
	var out []string
	for _, m := range ModuleOrder {
		if on[m] {
			out = append(out, m)
		}
	}
	return out
}

func setOf(names []string) map[string]bool {
	out := map[string]bool{}
	for _, n := range names {
		out[strings.TrimSpace(n)] = true
	}
	return out
}
